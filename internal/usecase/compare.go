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
	domain.ErrNoDefaultBranch, domain.ErrNoMergeBase, domain.ErrShallowClone, domain.ErrPartialClone,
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
	// Changes は、base と head のコミットが分かれた時点から、head までに変わったファイルを返す。
	Changes func(ctx context.Context, dir, base, head string) (domain.Changes, error)
	// Uncommitted は、未コミットの変更か新しいファイルがあるかを返す。
	Uncommitted func(ctx context.Context, dir string) (bool, error)
	Export      ExportFunc
}

// Comparison は、今いるブランチを、リポジトリの既定のブランチと比べた様子と結果。
type Comparison struct {
	// State は、結果があれば解析済み、前と後のコードを解析していれば解析中、解析していなければ未解析、比べられないか解析できなければ失敗。
	State domain.ProjectState
	// Branch は、今いるブランチ。Base は、比べる先の既定のブランチ。見つかる前に失敗したら、空にする。
	Branch string
	Base   string
	// Err は、失敗のときの理由。
	Err error
	// Uncommitted は、解析済みのときに、結果に入っていない未コミットの変更か新しいファイルがあること。
	Uncommitted bool
	// Review は、解析済みのときの結果。
	Review domain.ChangeReview
}

// tips は、比べる 2 つのブランチと、そのコミット。
type tips struct {
	branch, base   string
	head, baseHead string
}

// CompareUsecase は、今いるブランチの変更で確かめる場所を返す。変更の前と後のコードの解析は、Work で 1 つずつ進める。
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
// ブランチが動いていれば、前のコミットの解析をやめて始め直す。登録していなければ ErrProjectNotFound を返す。
func (u *CompareUsecase) Start(ctx context.Context, id string) (Comparison, error) {
	project, err := findProject(u.store.Projects, id)
	if err != nil {
		return Comparison{}, err
	}

	found, err := u.findTips(ctx, project.Dir)
	if err != nil {
		return failedComparison(found, err)
	}

	if err := u.request(project, found); err != nil {
		return Comparison{}, err
	}

	return Comparison{State: domain.ProjectAnalyzing, Branch: found.branch, Base: found.base}, nil
}

// Read は、id のプロジェクトの、保存した解析結果から求めた、変更で確かめる場所を返す。解析は始めない。
// limit は、影響をたどる段の上限で、0 ならすべてたどる。登録していなければ ErrProjectNotFound を返す。
func (u *CompareUsecase) Read(ctx context.Context, id string, limit int) (Comparison, error) {
	project, err := findProject(u.store.Projects, id)
	if err != nil {
		return Comparison{}, err
	}

	found, err := u.findTips(ctx, project.Dir)
	if err != nil {
		return failedComparison(found, err)
	}

	// 解析は結果を保存してから終わるので、様子を先に読めば、間に終わっても保存した結果を読める
	if state, failed := u.requested(id, found); state != "" {
		return Comparison{State: state, Branch: found.branch, Base: found.base, Err: failed}, nil
	}

	changes, err := u.git.Changes(ctx, project.Dir, found.baseHead, found.head)
	if err != nil {
		return failedComparison(found, err)
	}

	before, after := &domain.Analysis{}, &domain.Analysis{}

	if changes.HasGo() {
		before, after = u.saved(project, domain.EndBefore, changes.From), u.saved(project, domain.EndAfter, changes.To)
	}

	if before == nil || after == nil {
		return Comparison{State: domain.ProjectNotAnalyzed, Branch: found.branch, Base: found.base}, nil
	}

	uncommitted, err := u.git.Uncommitted(ctx, project.Dir)
	if err != nil {
		return Comparison{}, fmt.Errorf("compare %s: %w", id, err)
	}

	return Comparison{
		State:       domain.ProjectAnalyzed,
		Branch:      found.branch,
		Base:        found.base,
		Uncommitted: uncommitted,
		Review:      domain.ReviewOf(changes, before, after, limit),
	}, nil
}

// findTips は、失敗したときも、それまでに見つけたものを返す。
func (u *CompareUsecase) findTips(ctx context.Context, dir string) (tips, error) {
	var (
		found tips
		err   error
	)

	if found.branch, err = u.git.Current(ctx, dir); err != nil {
		return found, err
	}

	if found.base, err = u.git.Default(ctx, dir); err != nil {
		return found, err
	}

	if found.head, err = u.git.Head(ctx, dir, found.branch); err != nil {
		return found, err
	}

	found.baseHead, err = u.git.Tip(ctx, dir, found.base)

	return found, err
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
	if !slices.ContainsFunc(cannotCompare, func(reason error) bool { return errors.Is(err, reason) }) {
		return Comparison{}, fmt.Errorf("compare branches: %w", err)
	}

	return Comparison{State: domain.ProjectFailed, Branch: found.branch, Base: found.base, Err: err}, nil
}
