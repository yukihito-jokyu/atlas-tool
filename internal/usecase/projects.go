package usecase

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// SavedProjects は、登録したプロジェクトと、その解析結果を読む。
type SavedProjects interface {
	// Projects は、登録したプロジェクトを、登録した順に返す。
	Projects() ([]domain.Project, error)
	// Analysis は、保存した解析結果を返す。保存していないときと、読めないときは、エラーを返す。
	Analysis(id string) (*domain.Analysis, error)
}

// ProjectStore は、登録したプロジェクトを読み、置き換える。
type ProjectStore interface {
	SavedProjects
	SaveProjects(projects []domain.Project) error
	// RemoveAnalysis は、保存した解析結果と、解析を始めた印を消す。なくてもエラーにしない。
	RemoveAnalysis(id string) error
	// Marks は、確認した印を返す。保存していなければ空を返す。SaveMarks は、確認した印を置き換え、RemoveMarks は消す。
	Marks(id string) ([]domain.Mark, error)
	SaveMarks(id string, marks []domain.Mark) error
	RemoveMarks(id string) error
	ReadFileStore
	TourOrderStore
	// ReposDir は、GitHub から取得したリポジトリを置くフォルダを返す。まだ作っていないこともある。
	ReposDir() string
	// TempDir は、atlas が動いている間だけ使う一時のフォルダを置く場所を返す。ReposDir と同じボリュームにある。
	TempDir() string
}

// ReadFileStore は、読む順番で読んだファイルを読み、置き換え、消す（TUR-06）。読むときは、保存していなければ空を返す。
type ReadFileStore interface {
	ReadFiles(id string) ([]string, error)
	SaveReadFiles(id string, files []string) error
	RemoveReadFiles(id string) error
}

// TourOrderStore は、利用者が変えた読む順番を読み、置き換え、消す（TUR-06）。読むときは、保存していなければ空を返す。
type TourOrderStore interface {
	TourOrder(id string) (domain.TourOrder, error)
	SaveTourOrder(id string, order domain.TourOrder) error
	RemoveTourOrder(id string) error
}

// AnalysisRuns は、この起動で始めた解析の様子を返す。
type AnalysisRuns interface {
	// Running は、id のプロジェクトの解析の様子を返す。始めていなければ、false を返す。
	Running(id string) (AnalysisRun, bool)
	// Forget は、解析をやめ、止まるのを待ってから、この起動で覚えた様子を忘れる。
	Forget(id string) error
}

// ProjectSummary は、一覧に出す 1 つのプロジェクト。
type ProjectSummary struct {
	Name string
	// Location は、GitHub の URL か、リポジトリのフォルダ。利用者のホームの下のフォルダは ~ から書く。
	Location string
	State    domain.ProjectState
	// GoVersion、Files、Finished は、保存した解析結果のもの。なければ空と 0 にする。
	GoVersion string
	Files     int
	Finished  time.Time
	// Stale は、保存した解析結果の、解析しないフォルダかテストを解析するかが、今の設定と違うこと（SET-05）。
	Stale bool
}

// GitProblem は、変更の確認と注意するファイルで git を使えない理由。
type GitProblem int

const (
	// GitUsable は、git を使えるか、使えないとわからないこと。わからないときに git init を直し方として出さないため、分けない。
	GitUsable GitProblem = iota
	// GitMissing は、PATH に git がないこと。
	GitMissing
	// GitOutside は、プロジェクトのフォルダを git で管理していないこと。
	GitOutside
)

// ProjectGit は、プロジェクトの登録と一覧で使う git。
type ProjectGit struct {
	Clone           CloneFunc
	CheckRepository CheckRepositoryFunc
	ChangeCounts    ChangeCountsFunc
	OpenCommit      OpenCommitFunc
}

// ProjectsUsecase は、登録したプロジェクトの一覧を作り、プロジェクトを登録する。
type ProjectsUsecase struct {
	saved     ProjectStore
	findGoMod FindGoModFunc
	git       ProjectGit
	repos     string
	temp      string
	home      string
	runs      AnalysisRuns
	adding    sync.Mutex
}

// NewProjectsUsecase は、ProjectsUsecase を返す。home は、利用者のホームのフォルダで、わからなければ空にする。
// runs は、この起動で始めた解析の様子を返す。
func NewProjectsUsecase(
	saved ProjectStore, findGoMod FindGoModFunc, git ProjectGit, home string, runs AnalysisRuns,
) *ProjectsUsecase {
	return &ProjectsUsecase{
		saved:     saved,
		findGoMod: findGoMod,
		git:       git,
		repos:     saved.ReposDir(),
		temp:      saved.TempDir(),
		home:      home,
		runs:      runs,
	}
}

// CheckRepositoryFunc は、dir が git で管理しているフォルダかを確かめる。
// git がなければ domain.ErrNoGit を、git の外なら domain.ErrNotRepository を包んで返す。
type CheckRepositoryFunc func(ctx context.Context, dir string) error

// List は、登録したプロジェクトを、解析の様子とともに、登録した順に返す。
func (u *ProjectsUsecase) List() ([]ProjectSummary, error) {
	projects, err := u.saved.Projects()
	if err != nil {
		return nil, fmt.Errorf("list projects: %w", err)
	}

	summaries := make([]ProjectSummary, 0, len(projects))

	for _, p := range projects {
		summary := ProjectSummary{
			Name:     p.ID,
			Location: cmp.Or(p.URL, u.shorten(p.Dir)),
			State:    domain.ProjectNotAnalyzed,
		}

		// 解析は結果を保存してから終わるので、様子を先に読めば、間に終わっても保存した結果を読める
		run, running := u.runs.Running(p.ID)

		// 読めない解析結果は、開くときに解析し直すので、1 つのために一覧を出せなくしない
		if analysis, err := u.saved.Analysis(p.ID); err == nil {
			summary.State = domain.ProjectAnalyzed
			summary.GoVersion = analysis.GoVersion
			summary.Files = len(analysis.Files)
			summary.Finished = analysis.Finished
			summary.Stale = !analysis.Condition.Scope().Equal(p.Scope())
		}

		// 失敗しても前の解析結果は残るので、Go の版などは保存した結果のものを出す
		if running && run.State != domain.ProjectAnalyzed {
			summary.State = run.State
		}

		summaries = append(summaries, summary)
	}

	return summaries, nil
}

// Remove は、id のプロジェクトを一覧から外す（PRJ-12）。解析していればやめて、止まるのを待ってから、解析結果、解析を始めた印、確認した印、読んだ記録、変えた読む順番を消す。
// フォルダで追加したプロジェクトのフォルダは消さない。URL から取得したリポジトリは、atlas が保存先に置いた写しなので消す。
// 登録は結果の後に外すので、結果を消せなければ一覧に残り、もう一度外せる。登録していなければ ErrProjectNotFound を返す。
func (u *ProjectsUsecase) Remove(id string) error {
	// 外している間に同じフォルダを追加されても、追加した登録を消さないように、追加と 1 つずつにする
	u.adding.Lock()
	defer u.adding.Unlock()

	projects, err := u.saved.Projects()
	if err != nil {
		return fmt.Errorf("remove %s: %w", id, err)
	}

	i := slices.IndexFunc(projects, func(p domain.Project) bool { return p.ID == id })
	if i < 0 {
		return fmt.Errorf("remove %s: %w", id, ErrProjectNotFound)
	}

	project := projects[i]

	if err = u.runs.Forget(id); err != nil {
		return fmt.Errorf("remove %s: %w", id, err)
	}

	if err = u.saved.RemoveAnalysis(id); err != nil {
		return fmt.Errorf("remove %s: %w", id, err)
	}

	if err = u.saved.RemoveMarks(id); err != nil {
		return fmt.Errorf("remove %s: %w", id, err)
	}

	if err = u.saved.RemoveReadFiles(id); err != nil {
		return fmt.Errorf("remove %s: %w", id, err)
	}

	if err = u.saved.RemoveTourOrder(id); err != nil {
		return fmt.Errorf("remove %s: %w", id, err)
	}

	if err = u.saved.SaveProjects(slices.Delete(slices.Clone(projects), i, i+1)); err != nil {
		return fmt.Errorf("remove %s: %w", id, err)
	}

	// 保存した Dir や ID が書き換えられていても保存先の外を消さないよう、addRepo が置く場所と同じで、ID が 1 つのフォルダ名のときだけ消す。
	// 消せずに残っても、次の追加は addRepo が番号を変えて避ける
	if project.URL != "" && project.Dir == filepath.Join(u.repos, project.ID) && isFolderName(project.ID) {
		if err = removeInStore(u.repos, project.ID); err != nil {
			return fmt.Errorf("remove %s: %w", id, err)
		}
	}

	return nil
}

// ProjectSettings は、プロジェクトの設定（SET-03、PRJ-18）。Depth と Period は、空なら初めの値にする。
type ProjectSettings struct {
	// Branch は、解析するブランチ。書き方は domain.Project の Branch と同じ。
	Branch    string
	Skip      []string
	SkipTests bool
	Depth     string
	Period    domain.ChurnPeriod
}

// Settings は、id のプロジェクトの設定を返す。登録していなければ ErrProjectNotFound を返す。
func (u *ProjectsUsecase) Settings(id string) (ProjectSettings, error) {
	project, err := findProject(u.saved.Projects, id)
	if err != nil {
		return ProjectSettings{}, err
	}

	return ProjectSettings{
		Branch: project.Branch, Skip: project.Skip, SkipTests: project.SkipTests,
		Depth: project.Depth, Period: project.Period,
	}, nil
}

// SaveSettings は、id のプロジェクトの設定を置き換える。ブランチ、解析しないフォルダ、テストは、次に解析したときに効く。
// ブランチがあるかは確かめない。なければ、解析が domain.ErrBranchNotFound で失敗する。
// git がブランチの名前として受けない名前なら ErrBadBranchName を、登録していなければ ErrProjectNotFound を返す。
func (u *ProjectsUsecase) SaveSettings(id string, settings ProjectSettings) error {
	branch := strings.TrimSpace(settings.Branch)
	if branch != "" && !domain.IsBranchName(branch) {
		return fmt.Errorf("save settings of %s: %w", id, ErrBadBranchName)
	}

	// 追加や外すのと同時に読んで書き戻すと、その登録が消えるので、1 つずつにする
	u.adding.Lock()
	defer u.adding.Unlock()

	projects, err := u.saved.Projects()
	if err != nil {
		return fmt.Errorf("save settings of %s: %w", id, err)
	}

	i := slices.IndexFunc(projects, func(p domain.Project) bool { return p.ID == id })
	if i < 0 {
		return fmt.Errorf("save settings of %s: %w", id, ErrProjectNotFound)
	}

	projects = slices.Clone(projects)
	projects[i].Branch = branch
	projects[i].Skip = cleanFolders(settings.Skip)
	projects[i].SkipTests = settings.SkipTests
	projects[i].Depth = settings.Depth
	projects[i].Period = settings.Period

	if err = u.saved.SaveProjects(projects); err != nil {
		return fmt.Errorf("save settings of %s: %w", id, err)
	}

	return nil
}

// Git は、id のプロジェクトで git を使えない理由を返す。登録していなければ ErrProjectNotFound を返す。
// 保存せずに、読むたびに確かめる。git init した後や、git を入れて起動し直した後に、古い理由を出さないためである。
func (u *ProjectsUsecase) Git(ctx context.Context, id string) (GitProblem, error) {
	projects, err := u.saved.Projects()
	if err != nil {
		return GitUsable, fmt.Errorf("check git of %s: %w", id, err)
	}

	i := slices.IndexFunc(projects, func(p domain.Project) bool { return p.ID == id })
	if i < 0 {
		return GitUsable, fmt.Errorf("check git of %s: %w", id, ErrProjectNotFound)
	}

	err = u.git.CheckRepository(ctx, projects[i].Dir)

	switch {
	case errors.Is(err, domain.ErrNoGit):
		return GitMissing, nil
	case errors.Is(err, domain.ErrNotRepository):
		return GitOutside, nil
	}

	return GitUsable, nil
}

func (u *ProjectsUsecase) shorten(dir string) string {
	rest, ok := strings.CutPrefix(dir, filepath.Clean(u.home)+string(filepath.Separator))
	if u.home == "" || !ok {
		return dir
	}

	return filepath.Join("~", rest)
}

func isFolderName(name string) bool {
	return name != "." && name != ".." && filepath.Base(name) == name
}

// removeInStore は、repos の name を、repos の親を根にして消す。repos がリンクでも、根の外へはたどらない。
func removeInStore(repos, name string) error {
	root, err := os.OpenRoot(filepath.Dir(repos))
	if err != nil {
		return fmt.Errorf("open store folder: %w", err)
	}
	defer root.Close()

	if err = root.RemoveAll(filepath.Join(filepath.Base(repos), name)); err != nil {
		return fmt.Errorf("remove fetched copy: %w", err)
	}

	return nil
}
