// Package usecase は、保存、解析、git を interface 越しに使い、利用者の操作を進める。
package usecase

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

const tempMode = 0o700

var (
	// ErrProjectNotFound は、その ID のプロジェクトを登録していないことを表す。
	ErrProjectNotFound = errors.New("project not found")
	// ErrNotAnalyzed は、使える解析結果がないことを表す。まだ解析していないときと、保存した結果が古いか読めないとき。
	ErrNotAnalyzed = errors.New("not analyzed")
	// ErrStopped は、前の起動で、解析の途中で atlas を止めたことを表す。
	ErrStopped = errors.New("analysis stopped")

	errCanceled = errors.New("analysis canceled")

	// noRun は、待つ解析がないことを表す、閉じたもの。
	noRun = func() chan struct{} {
		c := make(chan struct{})
		close(c)

		return c
	}()
)

// runKey は、Work が進める解析の ctx に、その解析の run を持たせるキー。保存を始めたときに、どの解析かを見分ける。
type runKey struct{}

// AnalysisStore は、登録したプロジェクトを読み、プロジェクトごとの解析結果を保存する。
type AnalysisStore interface {
	// Projects は、登録したプロジェクトを返す。
	Projects() ([]domain.Project, error)
	// Analysis は、保存した解析結果を返す。保存していないときと、読めないときは、エラーを返す。
	Analysis(id string) (*domain.Analysis, error)
	SaveAnalysis(id string, analysis *domain.Analysis) error
	// MarkUnfinished は、解析を始めた印を置く。印は、atlas を止めても ClearUnfinished で消すまで残る。
	MarkUnfinished(id string) error
	ClearUnfinished(id string) error
	// Unfinished は、解析を始めた印があるかを返す。
	Unfinished(id string) bool
	// TempDir は、atlas が動いている間だけ使う一時のフォルダを置く場所を返す。まだ作っていないこともある。
	TempDir() string
}

// LoadFunc は、dir のリポジトリを、skip のフォルダを除いて解析し、段階に入るたびに、進み具合を report で知らせる。
type LoadFunc func(
	ctx context.Context, dir string, skip []string, report func(domain.Progress),
) (*domain.Analysis, error)

// CommitFunc は、dir の今のコミットを返す。中身がコミットと同じと言えなければ、空を返す。
type CommitFunc func(ctx context.Context, dir string) string

// BranchFunc は、dir があるリポジトリの branch のコミットを返す。branch が今いるブランチなら、空を返す。
type BranchFunc func(ctx context.Context, dir, branch string) (string, error)

// ExportFunc は、dir があるリポジトリの commit のファイルを、空のフォルダ into に書き出し、into の中で dir に当たるフォルダを返す。
type ExportFunc func(ctx context.Context, dir, commit, into string) (string, error)

// UpdateFunc は、URL から取得した dir のリポジトリに、取得元の新しいコミットを取得し、branch のコミットを解析できるようにする。
type UpdateFunc func(ctx context.Context, dir, branch string) error

// Git は、端末の git でリポジトリを読む。Update のほかは、作業中のフォルダ、索引、ブランチ、HEAD、stash を変えない。
// Update が変えるのは、atlas が URL から取得したリポジトリだけである。
type Git struct {
	Commit CommitFunc
	Branch BranchFunc
	Export ExportFunc
	Update UpdateFunc
}

// AnalysisRun は、この起動で始めたか、前の起動で止められて終わらなかった、プロジェクトの解析の様子。
type AnalysisRun struct {
	// State は、解析中、解析済み、失敗のどれか。止められて終わらなかった解析は失敗にする。
	// どちらの解析もなければ、保存した結果から、解析済みか未解析にする。
	State domain.ProjectState
	// Branch は、プロジェクトの解析するブランチ。空なら作業中のフォルダを解析する。
	Branch string
	// Started は、解析を始めるよう求めた時刻。
	Started time.Time
	// Failed は、解析に失敗した時刻。止められて終わらなかった解析では空にする。
	Failed time.Time
	// Previous は、解析中と失敗のときの、保存した前回の解析結果が終わった時刻。使える結果がなければ空にする。
	Previous time.Time
	// Err は、失敗した理由。止められて終わらなかった解析では ErrStopped にする。
	Err      error
	Progress domain.Progress
	// Estimate は、解析中のときの、終わるまでの見込み。
	Estimate domain.Estimate

	// began は、ファイルを読み始めた時刻、tracing は、つながりを調べ始めた時刻。
	began, tracing time.Time
}

// AnalyzeUsecase は、プロジェクトの解析結果を用意する。解析は、Work で 1 つずつ進める。
type AnalyzeUsecase struct {
	store    AnalysisStore
	load     LoadFunc
	git      Git
	analyzer string
	now      func() time.Time

	mu      sync.Mutex
	runs    map[string]*AnalysisRun
	waiting []domain.Project
	wake    chan struct{}
	// current は Work が進めている解析で、cancelCurrent でそれだけを止める。
	current       *AnalysisRun
	cancelCurrent context.CancelCauseFunc
	// saving は、current の結果を保存している間だけあり、保存が終わると閉じる。
	saving chan struct{}
	// done は、current の解析が終わり、後片付けを終えると閉じる。currentID は、current のプロジェクトの ID。
	done      chan struct{}
	currentID string
}

// NewAnalyzeUsecase は、AnalyzeUsecase を返す。analyzer は、解析するプログラムを見分ける値で、空なら保存した結果を使わない。
func NewAnalyzeUsecase(
	store AnalysisStore, load LoadFunc, git Git, analyzer string, now func() time.Time,
) *AnalyzeUsecase {
	return &AnalyzeUsecase{
		store: store, load: load, git: git, analyzer: analyzer, now: now,
		runs: map[string]*AnalysisRun{}, wake: make(chan struct{}, 1),
	}
}

// Start は、id のプロジェクトの解析を、Work に頼んで返る。その解析が動いていれば、新しく始めずに、動いているものを返す。
func (u *AnalyzeUsecase) Start(id string) (AnalysisRun, error) {
	project, err := u.project(id)
	if err != nil {
		return AnalysisRun{}, err
	}

	previous := u.previous(id)

	u.mu.Lock()
	defer u.mu.Unlock()

	if run, ok := u.runs[id]; ok && run.State == domain.ProjectAnalyzing {
		return u.estimated(run), nil
	}

	// 前に解析があるときだけ、待つと出す。ないときに出すと、Work が取り出すまでの一瞬、待つと出てしまう
	stage := domain.StageReadFiles
	if slices.ContainsFunc(slices.Collect(maps.Values(u.runs)), func(r *AnalysisRun) bool {
		return r.State == domain.ProjectAnalyzing
	}) {
		stage = domain.StageWaiting
	}

	run := &AnalysisRun{
		State:    domain.ProjectAnalyzing,
		Branch:   project.Branch,
		Started:  u.now(),
		Previous: previous,
		Progress: domain.Progress{Stage: stage},
	}
	u.runs[id] = run
	u.waiting = append(u.waiting, project)

	select {
	case u.wake <- struct{}{}:
	default:
	}

	return *run, nil
}

// RestoreStopped は、前の起動で止められて終わらなかった解析を、失敗とする。Work を動かす前に呼ぶ。
func (u *AnalyzeUsecase) RestoreStopped() error {
	projects, err := u.store.Projects()
	if err != nil {
		return fmt.Errorf("restore stopped analyses: %w", err)
	}

	for _, p := range projects {
		if !u.store.Unfinished(p.ID) {
			continue
		}

		run := &AnalysisRun{State: domain.ProjectFailed, Branch: p.Branch, Previous: u.previous(p.ID), Err: ErrStopped}

		u.mu.Lock()
		if _, ok := u.runs[p.ID]; !ok {
			u.runs[p.ID] = run
		}
		u.mu.Unlock()
	}

	return nil
}

// Progress は、id のプロジェクトの解析の様子を返す。この起動で始めた解析も、止められた解析もなければ、保存した結果があるかを返す。
func (u *AnalyzeUsecase) Progress(id string) (AnalysisRun, error) {
	return u.state(id)
}

// Cancel は、id のプロジェクトの解析をやめ、やめた後の様子を返す。動いている解析は止め、待っているだけの解析は始めない。
// やめた解析は、失敗にも、止められた解析にもせず、保存した結果から、解析済みか未解析に戻す。解析していなければ、何もせずに今の様子を返す。
func (u *AnalyzeUsecase) Cancel(id string) (AnalysisRun, error) {
	if _, err := u.drop(id, false); err != nil {
		return AnalysisRun{}, err
	}

	return u.state(id)
}

// Forget は、id のプロジェクトの解析をやめ、動いていた解析が後片付けを終えるまで待ってから、この起動で覚えた様子を忘れる。
// 一覧から外すときに呼ぶ。待つのは、止まりきらない解析が、外した後に結果や印を書き、取得したフォルダを使い続けないためである。
func (u *AnalyzeUsecase) Forget(id string) error {
	done, err := u.drop(id, true)
	if err != nil {
		return err
	}

	<-done

	return nil
}

// Running は、この起動で始めたか、前の起動で止められた、id のプロジェクトの解析の様子を返す。どちらもなければ、false を返す。
func (u *AnalyzeUsecase) Running(id string) (AnalysisRun, bool) {
	return u.runOf(id)
}

// Work は、ctx が切れるまで、Start で頼まれた解析を、頼まれた順に 1 つずつ進める。
// ctx が切れたら、動いている解析を止め、書き出したファイルを消してから返る。失敗した解析は、failed で知らせる。
// 止めて終わった解析は、失敗として知らせない。
func (u *AnalyzeUsecase) Work(ctx context.Context, failed func(id string, err error)) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-u.wake:
		}

		for project, running, ok := u.next(ctx); ok && ctx.Err() == nil; project, running, ok = u.next(ctx) {
			u.analyze(ctx, running, project, failed)
		}
	}
}

// Open は、project の解析結果を返す。URL から取得したプロジェクトは、先に取得元の新しいコミットを取得する。保存した結果が今のコミットと条件のものなら、解析せずにそれを返す。
// そうでなければ解析し、結果を保存する。解析に失敗したら、保存した結果を残して、エラーを返す。
// project の Branch が今いるブランチと違えば、そのコミットを一時のフォルダに書き出して解析し、解析が終われば消す。
// そうでなければ、未コミットの変更も含めて、作業中のフォルダを解析する。
func (u *AnalyzeUsecase) Open(
	ctx context.Context, project domain.Project, report func(domain.Progress),
) (*domain.Analysis, error) {
	return u.openAnalysis(ctx, project, report)
}

// 動いている解析の印は、Work が止まった後で消す。待っている解析は、前の起動で止められた印が残っていれば、ここで消す。
// ロックの中で消すのは、やめた直後に始め直した解析が置いた印を、消さないためである。
// 保存の途中では止められないので、保存が終わるのを待ってからやめる。待たずに返ると、返った後で前回の結果が置き換わる。
// forget なら、解析中でない様子も忘れる。動いている解析を止めたときは、その解析が後片付けを終えると閉じるものを返し、
// ほかは閉じた noRun を返す。
func (u *AnalyzeUsecase) drop(id string, forget bool) (<-chan struct{}, error) {
	u.mu.Lock()
	defer u.mu.Unlock()

	run, ok := u.runs[id]
	for ok && run == u.current && u.saving != nil {
		saving := u.saving

		u.mu.Unlock()
		<-saving
		u.mu.Lock()

		run, ok = u.runs[id]
	}

	if !ok || (run.State != domain.ProjectAnalyzing && !forget) {
		return u.stopping(id, forget), nil
	}

	delete(u.runs, id)

	if run == u.current {
		u.cancelCurrent(errCanceled)

		return u.done, nil
	}

	if run.State != domain.ProjectAnalyzing {
		return noRun, nil
	}

	u.waiting = slices.DeleteFunc(u.waiting, func(p domain.Project) bool { return p.ID == id })

	if err := u.store.ClearUnfinished(id); err != nil {
		return nil, fmt.Errorf("cancel analysis of %s: %w", id, err)
	}

	return u.stopping(id, forget), nil
}

// stopping は、forget のとき、id の解析が runs から消えていても、まだ後片付けをしていれば、それを終えると閉じるものを返す。
// やめた直後は、Cancel が runs から消しても、やめた解析がまだ動いている。ほかは閉じた noRun を返す。
func (u *AnalyzeUsecase) stopping(id string, forget bool) <-chan struct{} {
	if forget && u.current != nil && u.currentID == id {
		return u.done
	}

	return noRun
}

func (u *AnalyzeUsecase) state(id string) (AnalysisRun, error) {
	if run, ok := u.runOf(id); ok {
		return run, nil
	}

	if _, err := u.project(id); err != nil {
		return AnalysisRun{}, err
	}

	// 読めない結果は、解析し直すので、未解析とする
	state := domain.ProjectAnalyzed
	if _, err := u.store.Analysis(id); err != nil {
		state = domain.ProjectNotAnalyzed
	}

	return AnalysisRun{State: state}, nil
}

func (u *AnalyzeUsecase) openAnalysis(
	ctx context.Context, project domain.Project, report func(domain.Progress),
) (*domain.Analysis, error) {
	if err := u.update(ctx, project); err != nil {
		return nil, fmt.Errorf("analyze %s: %w", project.ID, err)
	}

	var commit string

	if project.Branch != "" {
		var err error
		if commit, err = u.git.Branch(ctx, project.Dir, project.Branch); err != nil {
			return nil, fmt.Errorf("analyze %s: %w", project.ID, err)
		}
	}

	exported := commit != ""
	if !exported {
		commit = u.git.Commit(ctx, project.Dir)
		u.analyzingWorkingFolder(project.ID)
	}

	condition := domain.Condition{Skip: project.Skip, Analyzer: u.analyzer}

	if saved, err := u.store.Analysis(project.ID); err == nil && saved.Reusable(commit, condition) {
		return saved, nil
	}

	var (
		analysis *domain.Analysis
		err      error
	)

	if exported {
		analysis, err = u.loadCommit(ctx, project, commit, report)
	} else {
		analysis, err = u.load(ctx, project.Dir, project.Skip, report)
	}

	if err != nil {
		return nil, fmt.Errorf("analyze %s: %w", project.ID, err)
	}

	// 空の結果で前回の結果を置き換えると、直している途中の構文の誤りや、消した Go のファイルで、前回の結果を開けなくなる
	if len(analysis.Files) == 0 {
		return nil, fmt.Errorf("analyze %s: %w", project.ID, domain.ErrNothingReadable)
	}

	// 解析の間にコミットか変更が変わると、どちらの中身を解析したかわからない。
	if !exported && u.git.Commit(ctx, project.Dir) != commit {
		commit = ""
	}

	// Commit は止められても失敗を返さないので、止められた後の commit は信じられない。
	if err := u.beginSave(ctx); err != nil {
		return nil, fmt.Errorf("analyze %s: %w", project.ID, err)
	}
	defer u.endSave(ctx)

	analysis.Commit = commit
	analysis.Condition = condition
	analysis.Finished = u.now()

	if err := u.store.SaveAnalysis(project.ID, analysis); err != nil {
		return nil, fmt.Errorf("save analysis of %s: %w", project.ID, err)
	}

	return analysis, nil
}

// 止められたかを見るのと、保存を始めたと示すのを、drop と同じロックの中でする。
func (u *AnalyzeUsecase) beginSave(ctx context.Context) error {
	u.mu.Lock()
	defer u.mu.Unlock()

	if err := ctx.Err(); err != nil {
		return fmt.Errorf("save: %w", err)
	}

	if run, ok := ctx.Value(runKey{}).(*AnalysisRun); ok && run == u.current {
		u.saving = make(chan struct{})
	}

	return nil
}

func (u *AnalyzeUsecase) endSave(ctx context.Context) {
	u.mu.Lock()
	defer u.mu.Unlock()

	if run, ok := ctx.Value(runKey{}).(*AnalysisRun); ok && run == u.current && u.saving != nil {
		close(u.saving)

		u.saving = nil
	}
}

func (u *AnalyzeUsecase) project(id string) (domain.Project, error) {
	projects, err := u.store.Projects()
	if err != nil {
		return domain.Project{}, fmt.Errorf("find project %s: %w", id, err)
	}

	i := slices.IndexFunc(projects, func(p domain.Project) bool { return p.ID == id })
	if i < 0 {
		return domain.Project{}, fmt.Errorf("find project %s: %w", id, ErrProjectNotFound)
	}

	return projects[i], nil
}

// 読めない結果は、解析し直すので、ないものとする
func (u *AnalyzeUsecase) previous(id string) time.Time {
	saved, err := u.store.Analysis(id)
	if err != nil {
		return time.Time{}
	}

	return saved.Finished
}

func (u *AnalyzeUsecase) runOf(id string) (AnalysisRun, bool) {
	u.mu.Lock()
	defer u.mu.Unlock()

	run, ok := u.runs[id]
	if !ok {
		return AnalysisRun{}, false
	}

	return u.estimated(run), true
}

// estimated は、u.mu を持って呼ぶ。解析中なら、今の時刻での見込みを入れて返す。
func (u *AnalyzeUsecase) estimated(run *AnalysisRun) AnalysisRun {
	if run.State != domain.ProjectAnalyzing {
		return *run
	}

	estimated := *run
	estimated.Estimate = run.Progress.Estimate(run.began, run.tracing, u.now())

	return estimated
}

// 取り出すのと同じロックの中で、やめられるようにする。分けると、その間に Cancel されても止められない。
func (u *AnalyzeUsecase) next(ctx context.Context) (domain.Project, context.Context, bool) {
	u.mu.Lock()
	defer u.mu.Unlock()

	if len(u.waiting) == 0 {
		return domain.Project{}, nil, false
	}

	project := u.waiting[0]
	u.waiting = u.waiting[1:]

	running, cancel := context.WithCancelCause(ctx)
	u.current, u.cancelCurrent, u.done, u.currentID = u.runs[project.ID], cancel, make(chan struct{}), project.ID
	running = context.WithValue(running, runKey{}, u.current)

	return project, running, true
}

// 結果を保存してから解析済みにする。逆だと、一覧が一瞬、未解析になる。
// stopping は atlas を止めると切れ、running はそれに加えて、この解析をやめると切れる。
// やめた解析は、Cancel が runs から外しているので、ここで書き換えるのは、もう誰も読まない run である。
func (u *AnalyzeUsecase) analyze(
	stopping, running context.Context, project domain.Project, failed func(id string, err error),
) {
	u.mu.Lock()
	run := u.current
	run.began = u.now()
	u.mu.Unlock()

	report := func(progress domain.Progress) {
		u.mu.Lock()
		defer u.mu.Unlock()

		run.Progress = progress

		if progress.Stage == domain.StageTraceCalls {
			run.tracing = u.now()
		}
	}

	report(domain.Progress{Stage: domain.StageReadFiles})

	err := u.analyzeMarked(stopping, running, project, report)
	if err != nil && running.Err() == nil {
		failed(project.ID, err)
	}

	// Start が読んだ後に、前の解析が結果を保存していることがある
	var previous time.Time
	if err != nil {
		previous = u.previous(project.ID)
	}

	u.mu.Lock()
	defer u.mu.Unlock()

	u.cancelCurrent(nil)
	close(u.done)

	u.current, u.cancelCurrent, u.done, u.currentID = nil, nil, nil, ""

	run.began, run.tracing = time.Time{}, time.Time{}

	if err == nil {
		run.State = domain.ProjectAnalyzed

		return
	}

	run.State = domain.ProjectFailed
	run.Failed = u.now()
	run.Previous = previous
	run.Err = err
}

// 今いるブランチを指定していても、作業中のフォルダを解析したと出す。
func (u *AnalyzeUsecase) analyzingWorkingFolder(id string) {
	u.mu.Lock()
	defer u.mu.Unlock()

	if run, ok := u.runs[id]; ok && run == u.current {
		run.Branch = ""
	}
}

// 解析を始めた印を置いてから解析する。止めて途中で終わった解析は、印を残し、次の起動で失敗とする。
// やめた解析は、利用者が止めたとわかっているので、印を消す。
func (u *AnalyzeUsecase) analyzeMarked(
	stopping, running context.Context, project domain.Project, report func(domain.Progress),
) error {
	if err := u.store.MarkUnfinished(project.ID); err != nil {
		return fmt.Errorf("analyze %s: %w", project.ID, err)
	}

	// 保存した後に止められても、印を残して失敗とする。止める前にやめていれば、印を消す。
	_, err := u.openAnalysis(running, project, report)
	if stoppingErr := stopping.Err(); stoppingErr != nil && !errors.Is(context.Cause(running), errCanceled) {
		return errors.Join(err, stoppingErr)
	}

	if clearErr := u.store.ClearUnfinished(project.ID); clearErr != nil {
		return errors.Join(err, fmt.Errorf("analyze %s: %w", project.ID, clearErr))
	}

	return err
}

func (u *AnalyzeUsecase) loadCommit(
	ctx context.Context,
	project domain.Project,
	commit string,
	report func(domain.Progress),
) (*domain.Analysis, error) {
	if err := os.MkdirAll(u.store.TempDir(), tempMode); err != nil {
		return nil, fmt.Errorf("write out %s: %w", project.Branch, err)
	}

	into, err := os.MkdirTemp(u.store.TempDir(), "export-*")
	if err != nil {
		return nil, fmt.Errorf("write out %s: %w", project.Branch, err)
	}
	defer os.RemoveAll(into)

	dir, err := u.git.Export(ctx, project.Dir, commit, into)
	if err != nil {
		return nil, fmt.Errorf("write out %s: %w", project.Branch, err)
	}

	return u.load(ctx, dir, project.Skip, report)
}

// フォルダのプロジェクトは利用者の作業中のフォルダなので、取得しない
func (u *AnalyzeUsecase) update(ctx context.Context, project domain.Project) error {
	if project.URL == "" {
		return nil
	}

	fetching, cancel := context.WithTimeout(ctx, fetchLimit)
	defer cancel()

	err := u.git.Update(fetching, project.Dir, project.Branch)
	if errors.Is(err, context.DeadlineExceeded) && ctx.Err() == nil {
		return fmt.Errorf("fetch %s: %w", project.ID, ErrFetchTimeout)
	}

	if err != nil {
		return fmt.Errorf("fetch %s: %w", project.ID, err)
	}

	return nil
}
