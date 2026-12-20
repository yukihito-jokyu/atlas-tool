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

// ProjectRuns は、プロジェクトの解析の様子を返し、Forget で、変更の前と後の解析も一緒にやめる AnalysisRuns。
type ProjectRuns struct {
	AnalysisRuns

	Comparisons interface{ Forget(id string) }
}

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
	project domain.Project
	tips    tips
	// failed は、失敗した理由。解析中なら nil にする。
	failed error
	// cancel は、動いている解析を止める。done は、後片付けを終えると閉じる。どちらも、まだ動いていなければ nil にする。
	cancel context.CancelFunc
	done   chan struct{}
}

// Forget は、id のプロジェクトの解析をやめ、後片付けを終えるまで待つ。一覧から外すときに呼ぶ。
func (u *CompareUsecase) Forget(id string) {
	u.mu.Lock()
	done := u.drop(id)
	u.mu.Unlock()

	<-done
}

// Work は、ctx が切れるまで、Start で頼まれた解析を、頼まれた順に 1 つずつ進める。返り方と failed は、AnalyzeUsecase の Work と同じ。
func (u *CompareUsecase) Work(ctx context.Context, failed func(id string, err error)) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-u.wake:
		}

		for run, running := u.next(ctx); run != nil && ctx.Err() == nil; run, running = u.next(ctx) {
			err := u.analyzeBoth(running, run)
			if err != nil && running.Err() == nil {
				failed(run.project.ID, err)
			}

			u.finish(run, err)
		}
	}
}

func (u *CompareUsecase) request(project domain.Project, found tips) {
	u.mu.Lock()
	defer u.mu.Unlock()

	if run := u.runs[project.ID]; run != nil && run.isOf(project, found) && run.failed == nil {
		return
	}

	u.drop(project.ID)

	run := &comparisonRun{project: project, tips: found}
	u.runs[project.ID] = run
	u.waiting = append(u.waiting, run)

	select {
	case u.wake <- struct{}{}:
	default:
	}
}

// requested は、found の解析が動いているか待っていれば解析中を、失敗していれば失敗と理由を返す。どちらでもなければ空を返す。
func (u *CompareUsecase) requested(project domain.Project, found tips) (domain.ProjectState, error) {
	u.mu.Lock()
	defer u.mu.Unlock()

	run := u.runs[project.ID]

	switch {
	case run == nil || !run.isOf(project, found):
		return "", nil
	case run.failed != nil:
		return domain.ProjectFailed, run.failed
	}

	return domain.ProjectAnalyzing, nil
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
func (u *CompareUsecase) next(ctx context.Context) (*comparisonRun, context.Context) {
	u.mu.Lock()
	defer u.mu.Unlock()

	if len(u.waiting) == 0 {
		return nil, nil
	}

	run := u.waiting[0]
	u.waiting = u.waiting[1:]
	u.current = run
	run.done = make(chan struct{})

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
	changes, err := u.git.Changes(ctx, run.project.Dir, run.tips.baseHead, run.tips.head)
	if err != nil || !changes.HasGo() {
		return err
	}

	if err := u.analyzeEnd(ctx, run.project, domain.EndBefore, changes.From); err != nil {
		return err
	}

	return u.analyzeEnd(ctx, run.project, domain.EndAfter, changes.To)
}

// analyzeEnd は、commit の解析結果を、変更の end として保存する。同じコミットと条件の結果が保存してあれば、解析せずに使う（ANA-17）。
func (u *CompareUsecase) analyzeEnd(
	ctx context.Context, project domain.Project, end domain.ChangeEnd, commit string,
) error {
	condition := u.condition(project)

	if saved, err := u.store.Compared(project.ID, end); err == nil && saved.Reusable(commit, condition) {
		return nil
	}

	analysis, err := u.store.Analysis(project.ID)
	if err != nil || !analysis.Reusable(commit, condition) {
		if analysis, err = u.loadEnd(ctx, project, end, commit); err != nil {
			return fmt.Errorf("analyze the code %s the changes: %w", end, err)
		}
	}

	if err := ctx.Err(); err != nil {
		return fmt.Errorf("save the code %s the changes: %w", end, err)
	}

	analysis.Commit, analysis.Condition, analysis.Finished = commit, condition, u.now()

	if err := u.store.SaveCompared(project.ID, end, analysis); err != nil {
		return fmt.Errorf("save the code %s the changes: %w", end, err)
	}

	return nil
}

func (u *CompareUsecase) loadEnd(
	ctx context.Context, project domain.Project, end domain.ChangeEnd, commit string,
) (*domain.Analysis, error) {
	load := func(
		ctx context.Context, dir string, skip []string, report func(domain.Progress),
	) (*domain.Analysis, error) {
		// プロジェクトのフォルダを後から作ったコミットや、消したコミットでは、書き出した中にフォルダがない
		if _, err := os.Stat(dir); errors.Is(err, fs.ErrNotExist) {
			return nil, domain.ErrNoGoMod
		}

		return u.load(ctx, dir, skip, report)
	}

	analysis, err := commitLoader{u.store.TempDir(), u.git.Export, load}.
		loadCommit(ctx, project, commit, func(domain.Progress) {})

	switch {
	// Go のコードをこのブランチで足し始めたときも、足した関数を出せるように、前のコードは空とする
	case end == domain.EndBefore && errors.Is(err, domain.ErrNoGoMod):
		return &domain.Analysis{}, nil
	case err != nil:
		return nil, err
	case end == domain.EndAfter && len(analysis.Files) == 0:
		return nil, domain.ErrNothingReadable
	}

	return analysis, nil
}

func (r *comparisonRun) isOf(project domain.Project, found tips) bool {
	return r.tips == found && slices.Equal(r.project.Skip, project.Skip)
}
