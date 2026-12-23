package usecase

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// bothEnds は、変更の前と後の数。
const bothEnds = 2

// ProjectRuns は、プロジェクトの解析の様子を返し、Forget で、変更の前と後の解析も一緒にやめる AnalysisRuns。
type ProjectRuns struct {
	AnalysisRuns

	Comparisons interface{ Forget(id string) }
}

// changeSide は、変更の前か後の側と、そのコミット。作業中の変更の後の側では、中身のツリー。
type changeSide struct {
	end    domain.ChangeEnd
	commit string
}

// nothingReadableError は、domain.ErrNothingReadable に、読めなかったパッケージを付けたもの。
type nothingReadableError struct {
	unreadable []domain.UnreadableEnd
}

func (*nothingReadableError) Error() string { return domain.ErrNothingReadable.Error() }

func (*nothingReadableError) Unwrap() error { return domain.ErrNothingReadable }

// Forget は、どちらの解析もやめ、止まるのを待つ。
func (r ProjectRuns) Forget(id string) error {
	r.Comparisons.Forget(id)

	if err := r.AnalysisRuns.Forget(id); err != nil {
		return fmt.Errorf("forget runs: %w", err)
	}

	return nil
}

// comparisonRun は、変更の前と後の解析。失敗したものは、次に始めるまで理由を持つ。
type comparisonRun struct {
	comparisonPace

	project domain.Project
	commits CommitPair
	// failed は、失敗した理由。解析中なら nil にする。
	failed error
	// cancel は、動いている解析を止める。done は、後片付けを終えると閉じる。どちらも、まだ動いていなければ nil にする。
	cancel context.CancelFunc
	done   chan struct{}
}

// Forget は、id のプロジェクトの解析をやめ、後片付けを終えるまで待ち、作業中の中身の写しを消す。一覧から外すときに呼ぶ。
func (u *CompareUsecase) Forget(id string) {
	u.mu.Lock()
	done := u.drop(id)
	u.mu.Unlock()

	<-done

	if project, err := findProject(u.store.Projects, id); err == nil {
		u.git.Worktree.Forget(project.Dir)
	}
}

// Work は、ctx が切れるまで、Start で頼まれた解析を、頼まれた順に 1 つずつ進める。返り方と failed は、AnalyzeUsecase の Work と同じ。
func (u *CompareUsecase) Work(ctx context.Context, failed func(id string, err error)) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-u.wake:
		}

		for run, running := u.next(ctx); run != nil; run, running = u.next(ctx) {
			err := u.analyzeBoth(running, run)
			if err != nil && running.Err() == nil {
				failed(run.project.ID, err)
			}

			u.finish(run, err)
		}
	}
}

// request は、found の解析を Work に頼み、その進み具合を返す。
func (u *CompareUsecase) request(project domain.Project, found CommitPair) (ComparisonProgress, error) {
	u.mu.Lock()
	defer u.mu.Unlock()

	// ブランチを読んでいる間に一覧から外されていたら、Forget はもう済んでいるので、始めると誰もやめない
	if _, err := findProject(u.store.Projects, project.ID); err != nil {
		return ComparisonProgress{}, err
	}

	if run := u.runs[project.ID]; u.isFor(run, project, found) && run.failed == nil {
		return run.shown(u.now()), nil
	}

	u.drop(project.ID)

	run := &comparisonRun{project: project, commits: found}
	run.next(domain.EndBefore, bothEnds, u.now())

	// 前に解析があるときだけ、待つと出す。ないときに出すと、Work が取り出すまでの一瞬、待つと出てしまう
	if len(u.waiting) > 0 || u.current != nil {
		run.progress.Stage = domain.StageWaiting
	}

	u.runs[project.ID] = run
	u.waiting = append(u.waiting, run)

	select {
	case u.wake <- struct{}{}:
	default:
	}

	return run.shown(u.now()), nil
}

// requested は、found の解析が動いているか待っていれば解析中と進み具合を、失敗していれば失敗と理由を返す。どちらでもなければ空を返す。
func (u *CompareUsecase) requested(
	project domain.Project,
	found CommitPair,
) (domain.ProjectState, ComparisonProgress, error) {
	u.mu.Lock()
	defer u.mu.Unlock()

	run := u.runs[project.ID]

	switch {
	case !u.isFor(run, project, found):
		return "", ComparisonProgress{}, nil
	case run.failed != nil:
		return domain.ProjectFailed, ComparisonProgress{}, run.failed
	}

	return domain.ProjectAnalyzing, run.shown(u.now()), nil
}

// isFor は、run が、found を project の今の条件で解析するものかを返す。条件を変えた後は、前の条件の解析も失敗も使わない（ANA-17）。
func (u *CompareUsecase) isFor(run *comparisonRun, project domain.Project, found CommitPair) bool {
	return run != nil && run.commits == found && u.condition(run.project).Equal(u.condition(project))
}

// drop は、u.mu を持って呼ぶ。id の解析をやめ、動いていた解析が後片付けを終えると閉じるものを返す。
func (u *CompareUsecase) drop(id string) <-chan struct{} {
	delete(u.runs, id)

	u.waiting = slices.DeleteFunc(u.waiting, func(run *comparisonRun) bool { return run.project.ID == id })

	// 前にやめた解析が、まだ後片付けをしていることもある
	if u.current != nil && u.current.project.ID == id {
		u.current.cancel()

		return u.current.done
	}

	return noRun
}

// 取り出すのと同じロックの中で、やめられるようにする。
// ctx が切れた後に取り出すと、Work が動かさずに戻り、終わらない解析として残る。
func (u *CompareUsecase) next(ctx context.Context) (*comparisonRun, context.Context) {
	u.mu.Lock()
	defer u.mu.Unlock()

	if len(u.waiting) == 0 || ctx.Err() != nil {
		return nil, nil
	}

	run := u.waiting[0]
	u.waiting = u.waiting[1:]
	u.current = run
	run.done = make(chan struct{})
	// 差分を読んで解析する側を決める間も、待っているとは出さない
	run.next(domain.EndBefore, bothEnds, u.now())

	running, cancel := context.WithCancel(ctx)
	run.cancel = cancel

	return run, running
}

// やめた解析は、drop が runs から外しているので、様子を書き換えない。
func (u *CompareUsecase) finish(run *comparisonRun, err error) {
	u.mu.Lock()
	defer u.mu.Unlock()

	run.cancel()
	close(run.done)

	u.current = nil
	run.failed = err

	if err == nil && u.runs[run.project.ID] == run {
		delete(u.runs, run.project.ID)
	}
}

func (u *CompareUsecase) analyzeBoth(ctx context.Context, run *comparisonRun) error {
	changes, err := u.changes(ctx, run.project.Dir, run.commits)
	if err != nil || !changes.HasGo() {
		return err
	}

	left := []changeSide{{domain.EndBefore, changes.From}, {domain.EndAfter, changes.To}}

	for {
		// 前の側を解析している間に、プロジェクトの解析が、後の側と同じコミットの結果を保存していることがあるので、その度に見る
		if left, err = u.unsaved(run.project, left); err != nil || len(left) == 0 {
			return err
		}

		u.mu.Lock()
		run.next(left[0].end, len(left), u.now())
		u.mu.Unlock()

		if err := u.analyzeEnd(ctx, run, left[0]); err != nil {
			return err
		}

		left = left[1:]
	}
}

// unsaved は、sides のうち、使える解析結果がなく、解析するものを返す。
func (u *CompareUsecase) unsaved(project domain.Project, sides []changeSide) ([]changeSide, error) {
	var left []changeSide

	for _, side := range sides {
		reused, err := u.reuse(project, side)
		if err != nil {
			return nil, err
		}

		if !reused {
			left = append(left, side)
		}
	}

	return left, nil
}

// reuse は、side と同じコミットと条件の解析結果が保存してあれば、side の結果として使えるようにし、true を返す（ANA-17）。
func (u *CompareUsecase) reuse(project domain.Project, side changeSide) (bool, error) {
	condition := u.condition(project)

	if saved, err := u.store.Compared(project.ID, side.end); err == nil && saved.Reusable(side.commit, condition) {
		return true, nil
	}

	analysis, err := u.store.Analysis(project.ID)
	if err != nil || !analysis.Reusable(side.commit, condition) {
		// 読めない結果は、解析し直すので、ないものとする
		return false, nil //nolint:nilerr // 上のとおり
	}

	return true, u.saveEnd(project, side, analysis)
}

// analyzeEnd は、side を解析し、結果を保存する。
func (u *CompareUsecase) analyzeEnd(ctx context.Context, run *comparisonRun, side changeSide) error {
	analysis, err := u.loadEnd(ctx, run, side, func(progress domain.Progress) {
		u.mu.Lock()
		defer u.mu.Unlock()

		run.advance(run.progress.Stage, progress.Stage, u.now())

		run.progress = progress
	})
	if err != nil {
		return fmt.Errorf("analyze the code %s the changes: %w", side.end, err)
	}

	return u.saveEnd(run.project, side, analysis)
}

func (u *CompareUsecase) saveEnd(project domain.Project, side changeSide, analysis *domain.Analysis) error {
	analysis.Commit, analysis.Condition, analysis.Finished = side.commit, u.condition(project), u.now()

	if err := u.store.SaveCompared(project.ID, side.end, analysis); err != nil {
		return fmt.Errorf("save the code %s the changes: %w", side.end, err)
	}

	return nil
}

func (u *CompareUsecase) loadEnd(
	ctx context.Context, run *comparisonRun, side changeSide, report func(domain.Progress),
) (*domain.Analysis, error) {
	load := func(
		ctx context.Context, dir string, scope domain.Scope, report func(domain.Progress),
	) (*domain.Analysis, error) {
		// プロジェクトのフォルダを後から作ったコミットや、消したコミットでは、書き出した中にフォルダがない
		if _, err := os.Stat(dir); errors.Is(err, fs.ErrNotExist) {
			return nil, domain.ErrNoGoMod
		}

		return u.load(ctx, dir, scope, report)
	}

	export := u.git.Export
	if run.commits.Worktree && side.end == domain.EndAfter {
		export = u.git.Worktree.Export
	}

	analysis, err := commitLoader{u.store.TempDir(), export, load}.loadCommit(ctx, run.project, side.commit, report)

	switch {
	// Go のコードをこのブランチで足し始めたときも、足した関数を出せるように、前のコードは空とする
	case side.end == domain.EndBefore && errors.Is(err, domain.ErrNoGoMod):
		return &domain.Analysis{}, nil
	case err != nil:
		return nil, err
	case side.end == domain.EndAfter && len(analysis.Files) == 0:
		return nil, &nothingReadableError{domain.UnreadableAt(side.end, analysis)}
	}

	return analysis, nil
}
