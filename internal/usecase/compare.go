package usecase

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// cannotCompare は、ブランチを比べられない理由のうち、利用者に見分けて出すもの。
var cannotCompare = []error{
	domain.ErrNoGit, domain.ErrNotRepository, domain.ErrDetachedHead, domain.ErrBranchNotFound,
	domain.ErrBranchGone, domain.ErrBaseGone, domain.ErrNoDefaultBranch, domain.ErrNoMergeBase,
	domain.ErrShallowClone, domain.ErrPartialClone, domain.ErrWorktreeUnreadable, domain.ErrWorktreeMoved,
}

// ComparisonStore は、登録したプロジェクトとその解析結果を読み、変更の前と後の解析結果を保存する。
type ComparisonStore interface {
	// Projects は、登録したプロジェクトを返す。
	Projects() ([]domain.Project, error)
	// Analysis は、プロジェクトの保存した解析結果を返す。保存していないときと、読めないときは、エラーを返す。
	Analysis(id string) (*domain.Analysis, error)
	// Compared は、変更の end の保存した解析結果を返す。返すエラーは Analysis と同じ。
	Compared(id string, end domain.ChangeEnd) (*domain.Analysis, error)
	// SaveCompared は、変更の end の解析結果を置き換える。
	SaveCompared(id string, end domain.ChangeEnd, analysis *domain.Analysis) error
	// TempDir は、atlas が動いている間だけ使う一時のフォルダを置く場所を返す。まだ作っていないこともある。
	TempDir() string
}

// ComparisonGit は、変更の確認で使う git。どれも、作業中のフォルダ、索引、ブランチ、.git の中を変えない。
type ComparisonGit struct {
	// Current は、dir があるリポジトリの、今いるブランチの名前を返す。
	Current func(ctx context.Context, dir string) (string, error)
	// Default は、dir があるリポジトリの、既定のブランチの名前を返す。
	Default func(ctx context.Context, dir string) (string, error)
	// Head は、今いる branch のコミットを返す。同じ名前の origin のブランチは使わない。
	Head func(ctx context.Context, dir, branch string) (string, error)
	// Tip は、branch のコミットを返す。
	Tip func(ctx context.Context, dir, branch string) (string, error)
	// Branches は、手元と origin のブランチを返す。base は、比べる先のコミットで、空なら数を数えない。
	Branches func(ctx context.Context, dir, base string) ([]domain.Branch, error)
	// Commits は、head にあって base にないコミットの数と、その最後のコミットの日時を返す。
	Commits func(ctx context.Context, dir, base, head string) (int, time.Time, error)
	// Changes は、base と head のコミットが分かれた時点から、head までに変わったファイルを返す。
	Changes func(ctx context.Context, dir, base, head string) (domain.Changes, error)
	// Diff は、Changes が返すファイルのうち、ShownPath が path のものの差分を返す。なければ domain.ErrNotChanged を返す。
	Diff func(ctx context.Context, dir, base, head, path string) (domain.FileDiff, error)
	// Uncommitted は、未コミットの変更か新しいファイルがあるかを返す。
	Uncommitted func(ctx context.Context, dir string) (bool, error)
	Export      ExportFunc
	Worktree    WorktreeGit
}

// WorktreeGit は、作業中のフォルダの中身を、リポジトリの外に写して、今いるコミットと比べる（DIF-02）。
// Take が返した中身がもうなければ、ほかのものは domain.ErrWorktreeMoved を返す。
type WorktreeGit interface {
	// Take は、今の作業中の中身を写す。まだコミットがなければ domain.ErrBranchNotFound を返す。
	Take(ctx context.Context, dir string) (domain.Snapshot, error)
	// ChangesNow は、Take が返した中身を消さずに、今の作業中の中身で変わったファイルを返す。返すエラーは Take と同じ。
	ChangesNow(ctx context.Context, dir string) (domain.Changes, error)
	// Changes は、taken の Head から Tree までに変わったファイルを返す。
	Changes(ctx context.Context, dir string, taken domain.Snapshot) (domain.Changes, error)
	// Diff は、Changes が返すファイルのうち、ShownPath が path のものの差分を返す。なければ domain.ErrNotChanged を返す。
	Diff(ctx context.Context, dir string, taken domain.Snapshot, path string) (domain.FileDiff, error)
	// Export は、Take が返した Tree を、ExportFunc と同じく書き出す。
	Export(ctx context.Context, dir, tree, into string) (string, error)
	// Forget は、dir の写しを消す。
	Forget(dir string)
}

// Selection は、比べるブランチの選び方（DIF-01）。
type Selection struct {
	// Worktree は、ブランチの代わりに、作業中の変更を確かめること（DIF-02）。今いるコミットと比べるので、Branch と Base は使わない。
	Worktree bool
	// Taken は、Worktree のときに、今の中身の代わりに読む、前に比べた中身。空なら、今の中身にする。Read だけが使う。
	Taken domain.Snapshot
	// Branch は、確かめるブランチ。空なら、今いるブランチにする。
	Branch string
	// Base は、比べる先のブランチ。空なら、リポジトリの既定のブランチにする。
	Base string
}

// Comparison は、ブランチを、比べる先のブランチと比べた様子と結果。
type Comparison struct {
	// State は、結果があれば解析済み、前と後のコードを解析していれば解析中、解析していなければ未解析、比べられないか解析できなければ失敗。
	State domain.ProjectState
	// Worktree は、ブランチでなく、作業中の変更を確かめていること。Branch は今いるブランチで、ブランチにいなければ空、Base はいつも空にする。
	Worktree bool
	// Branch は、確かめるブランチ。Base は、比べる先のブランチ。選んでいないものが見つかる前に失敗したら、空にする。
	Branch string
	Base   string
	// Current は、Branch が今いるブランチであること。
	Current bool
	// Commits は、Base にない Branch のコミットの数。Last は、その最後のコミットの日時で、1 つもなければ空にする。失敗のときと、作業中の変更では、どちらも空にする。
	Commits int
	Last    time.Time
	// Compared は、比べた 2 つのコミット。これで読む変更したファイルと差分は、ブランチが動いても、この結果と同じ範囲になる。比べられないときは空にする。
	Compared CommitPair
	// Err は、失敗のときの理由。
	Err error
	// Uncommitted は、解析済みのときに、結果に入っていない、今いるブランチの未コミットの変更か新しいファイルがあること。
	Uncommitted bool
	// Progress は、解析中のときの進み具合。
	Progress ComparisonProgress
	// Review は、解析済みのときの結果。後のコードで 1 つも読めずに失敗したときは、Unreadable だけを入れる。
	Review domain.ChangeReview
	// Dir は、解析済みのときの、プロジェクトのフォルダ。Review のパスは、ここから数える。
	Dir string
}

// BranchList は、比べるブランチの候補（DIF-01）。
type BranchList struct {
	// Current は、今いるブランチ。ブランチにいなければ、空にする。
	Current string
	// Base は、コミットを数えた比べる先。見つからなければ空にし、Branches の Commits は数えない。
	Base string
	// Worktree は、作業中の変更を選べること。GitHub から取得したフォルダは、atlas だけが使い、利用者の変更はない。
	Worktree bool
	Branches []domain.Branch
}

// tips は、比べる 2 つのブランチと、そのコミット。
type tips struct {
	worktree     bool
	branch, base string
	current      bool
	commits      CommitPair
}

// CommitPair は、比べる先と、確かめるブランチのコミット。比べる範囲は、2 つが分かれた時点から Head まで。
// Worktree なら、Base は今いるコミット、Head は作業中の中身のツリーで、範囲は Base から Head まで。
type CommitPair struct {
	Base, Head string
	Worktree   bool
}

// CompareUsecase は、ブランチの変更で確かめる場所を返す。変更の前と後のコードの解析は、Work で 1 つずつ進める。
type CompareUsecase struct {
	store    ComparisonStore
	git      ComparisonGit
	load     LoadFunc
	analyzer string
	now      func() time.Time

	mu sync.Mutex
	// runs は、プロジェクトの ID ごとの、動いているか、待っているか、失敗した解析。
	runs    map[string]*comparisonRun
	waiting []*comparisonRun
	current *comparisonRun
	wake    chan struct{}
}

// NewCompareUsecase は、CompareUsecase を返す。analyzer は、NewAnalyzeUsecase と同じ。
func NewCompareUsecase(
	store ComparisonStore, load LoadFunc, git ComparisonGit, analyzer string, now func() time.Time,
) *CompareUsecase {
	return &CompareUsecase{
		store: store, load: load, git: git, analyzer: analyzer, now: now,
		runs: map[string]*comparisonRun{}, wake: make(chan struct{}, 1),
	}
}

// Start は、id のプロジェクトの変更の前と後のコードの解析を、Work に頼んで返る。同じコミットの解析が動いていれば、新しく始めない。
// 別のコミットの解析が動いていれば、やめて始め直す。登録していなければ ErrProjectNotFound を返す。
func (u *CompareUsecase) Start(ctx context.Context, id string, selected Selection) (Comparison, error) {
	project, err := findProject(u.store.Projects, id)
	if err != nil {
		return Comparison{}, err
	}

	selected.Taken = domain.Snapshot{}

	found, err := u.findTips(ctx, project.Dir, selected)
	if err != nil {
		return failedComparison(found, err)
	}

	progress, err := u.request(project, found.commits)
	if err != nil {
		return Comparison{}, err
	}

	return u.analyzing(ctx, project.Dir, found, progress)
}

// Read は、id のプロジェクトの、保存した解析結果から求めた、変更で確かめる場所を返す。解析は始めない。
// limit は、影響をたどる段の上限で、0 ならすべてたどる。登録していなければ ErrProjectNotFound を返す。
// selected の Taken の結果がもうなければ、domain.ErrWorktreeMoved の失敗にする。Taken がコミットの名前の形でなければ ErrBadCommit を返す。
func (u *CompareUsecase) Read(ctx context.Context, id string, selected Selection, limit int) (Comparison, error) {
	project, err := findProject(u.store.Projects, id)
	if err != nil {
		return Comparison{}, err
	}

	found, err := u.findTips(ctx, project.Dir, selected)
	if err != nil {
		return failedComparison(found, err)
	}

	// 解析は結果を保存してから終わるので、様子を先に読めば、間に終わっても保存した結果を読める
	switch state, progress, failed := u.requested(id, found.commits); state {
	case domain.ProjectFailed:
		return failedAnalysis(found, failed), nil
	case domain.ProjectAnalyzing:
		return u.analyzing(ctx, project.Dir, found, progress)
	case domain.ProjectAnalyzed, domain.ProjectNotAnalyzed:
	}

	changes, err := u.changes(ctx, project.Dir, found.commits)
	if err != nil {
		return failedComparison(found, err)
	}

	before, after := &domain.Analysis{}, &domain.Analysis{}

	if changes.HasGo() {
		before, after = u.saved(project, domain.EndBefore, changes.From), u.saved(project, domain.EndAfter, changes.To)
	}

	switch isSaved := before != nil && after != nil; {
	case !isSaved && found.worktree && selected.Taken != domain.Snapshot{}:
		return failedComparison(found, domain.ErrWorktreeMoved)
	case !isSaved:
		return u.comparison(ctx, project.Dir, found, domain.ProjectNotAnalyzed)
	}

	result, err := u.comparison(ctx, project.Dir, found, domain.ProjectAnalyzed)
	if err != nil {
		return Comparison{}, err
	}

	// 未コミットの変更は作業中のフォルダのもので、ほかのブランチの結果には関わらない
	if found.current && !found.worktree {
		if result.Uncommitted, err = u.git.Uncommitted(ctx, project.Dir); err != nil {
			return Comparison{}, fmt.Errorf("compare %s: %w", id, err)
		}
	}

	result.Review = domain.ReviewOf(changes, before, after, limit)
	result.Dir = project.Dir

	return result, nil
}

// Branches は、id のプロジェクトの、比べるブランチの候補を返す。コミットは、base と比べて数える。base が空なら、既定のブランチと比べる。
// 選び直せるように、今いるブランチか比べる先がなくても、候補を返す。登録していなければ ErrProjectNotFound を返す。
func (u *CompareUsecase) Branches(ctx context.Context, id, base string) (BranchList, error) {
	project, err := findProject(u.store.Projects, id)
	if err != nil {
		return BranchList{}, err
	}

	current, err := u.git.Current(ctx, project.Dir)
	if err != nil && !errors.Is(err, domain.ErrDetachedHead) {
		return BranchList{}, fmt.Errorf("list branches: %w", err)
	}

	var baseHead string

	if base == "" {
		base, err = u.git.Default(ctx, project.Dir)
	}

	if base != "" {
		baseHead, err = u.git.Tip(ctx, project.Dir, base)
	}

	switch {
	case errors.Is(err, domain.ErrNoDefaultBranch), errors.Is(err, domain.ErrBranchNotFound):
		base = ""
	case err != nil:
		return BranchList{}, fmt.Errorf("list branches: %w", err)
	}

	branches, err := u.git.Branches(ctx, project.Dir, baseHead)
	if err != nil {
		return BranchList{}, fmt.Errorf("list branches: %w", err)
	}

	return BranchList{Current: current, Base: base, Worktree: project.URL == "", Branches: branches}, nil
}

// findTips は、失敗したときも、それまでに見つけたものを返す。
func (u *CompareUsecase) findTips(ctx context.Context, dir string, selected Selection) (tips, error) {
	if selected.Worktree {
		selected = Selection{Worktree: true, Taken: selected.Taken}
	}

	found := tips{worktree: selected.Worktree, branch: selected.Branch, base: selected.Base}

	current, err := u.git.Current(ctx, dir)
	// 確かめるブランチか、作業中の変更を選んであれば、ブランチにいなくても比べられる
	if err != nil && (selected.Branch == "" && !selected.Worktree || !errors.Is(err, domain.ErrDetachedHead)) {
		return found, err
	}

	if selected.Worktree {
		found.branch, found.current = current, current != ""

		var taken domain.Snapshot

		taken, err = u.take(ctx, dir, selected.Taken)
		found.commits = CommitPair{Base: taken.Head, Head: taken.Tree, Worktree: true}

		return found, err
	}

	if found.branch == "" {
		found.branch = current
	}

	found.current = found.branch == current

	if found.base == "" {
		if found.base, err = u.git.Default(ctx, dir); err != nil {
			return found, err
		}
	}

	if found.commits.Head, err = u.findHead(ctx, dir, found); err != nil {
		return found, err
	}

	found.commits.Base, err = u.git.Tip(ctx, dir, found.base)
	if errors.Is(err, domain.ErrBranchNotFound) {
		return found, fmt.Errorf("base %s: %w", found.base, domain.ErrBaseGone)
	}

	return found, err
}

// take は、taken が空なら、今の作業中の中身を写す。
func (u *CompareUsecase) take(ctx context.Context, dir string, taken domain.Snapshot) (domain.Snapshot, error) {
	switch {
	case taken == domain.Snapshot{}:
		return u.git.Worktree.Take(ctx, dir)
	case !isCommitName(taken.Head) || !isCommitName(taken.Tree):
		return domain.Snapshot{}, ErrBadCommit
	}

	return taken, nil
}

func (u *CompareUsecase) findHead(ctx context.Context, dir string, found tips) (string, error) {
	if found.current {
		return u.git.Head(ctx, dir, found.branch)
	}

	head, err := u.git.Tip(ctx, dir, found.branch)
	if errors.Is(err, domain.ErrBranchNotFound) {
		return "", fmt.Errorf("branch %s: %w", found.branch, domain.ErrBranchGone)
	}

	return head, err
}

// comparison は、比べているブランチとコミットの数を入れた、state の Comparison を返す。
func (u *CompareUsecase) comparison(
	ctx context.Context, dir string, found tips, state domain.ProjectState,
) (Comparison, error) {
	result := found.comparison(state)
	result.Compared = found.commits

	if found.worktree {
		return result, nil
	}

	var err error
	if result.Commits, result.Last, err = u.git.Commits(ctx, dir, found.commits.Base, found.commits.Head); err != nil {
		return Comparison{}, fmt.Errorf("compare branches: %w", err)
	}

	return result, nil
}

// comparison は、比べているものだけを入れた、state の Comparison を返す。
func (t tips) comparison(state domain.ProjectState) Comparison {
	return Comparison{State: state, Worktree: t.worktree, Branch: t.branch, Base: t.base, Current: t.current}
}

// changes は、commits の範囲で変わったファイルを返す。
func (u *CompareUsecase) changes(ctx context.Context, dir string, commits CommitPair) (domain.Changes, error) {
	if commits.Worktree {
		return u.git.Worktree.Changes(ctx, dir, commits.snapshot())
	}

	return u.git.Changes(ctx, dir, commits.Base, commits.Head)
}

func (p CommitPair) snapshot() domain.Snapshot {
	return domain.Snapshot{Head: p.Base, Tree: p.Head}
}

// analyzing は、進み具合が progress の、解析中の Comparison を返す。
func (u *CompareUsecase) analyzing(
	ctx context.Context, dir string, found tips, progress ComparisonProgress,
) (Comparison, error) {
	result, err := u.comparison(ctx, dir, found, domain.ProjectAnalyzing)
	result.Progress = progress

	return result, err
}

// failedAnalysis は、比べられたか、比べてから failed で失敗した Comparison を返す。
func failedAnalysis(found tips, failed error) Comparison {
	failure := found.comparison(domain.ProjectFailed)
	failure.Err = failed

	if !isIncomparable(failed) {
		failure.Compared = found.commits
	}

	if nothing := (*nothingReadableError)(nil); errors.As(failed, &nothing) {
		failure.Review.Unreadable = nothing.unreadable
	}

	return failure
}

// saved は、commit を今の条件で解析した、保存した結果を返す。なければ nil を返す。
// 依存を取得できなかった結果も使う。使わないと、解析が終わっても、いつまでも結果が出ない。
func (u *CompareUsecase) saved(project domain.Project, end domain.ChangeEnd, commit string) *domain.Analysis {
	analysis, err := u.store.Compared(project.ID, end)
	if err != nil || !analysis.IsOf(commit, u.condition(project)) {
		return nil
	}

	return analysis
}

func (u *CompareUsecase) condition(project domain.Project) domain.Condition {
	return domain.Condition{Skip: project.Skip, Analyzer: u.analyzer}
}

// failedComparison は、利用者に見分けて出す理由なら失敗した Comparison を、ほかの理由なら err を返す。
func failedComparison(found tips, err error) (Comparison, error) {
	if !isIncomparable(err) {
		return Comparison{}, fmt.Errorf("compare branches: %w", err)
	}

	failure := found.comparison(domain.ProjectFailed)
	failure.Err = err

	return failure, nil
}

func isIncomparable(err error) bool {
	return slices.ContainsFunc(cannotCompare, func(reason error) bool { return errors.Is(err, reason) })
}
