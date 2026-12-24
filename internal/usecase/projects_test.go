package usecase

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

var home = filepath.FromSlash("/home/me")

func TestListShowsEachProjectWithItsLastAnalysis(t *testing.T) {
	t.Parallel()

	finished := time.Date(2026, time.December, 7, 14, 32, 0, 0, time.UTC)
	saved := &savedProjects{
		projects: []domain.Project{
			{
				ID:  "shop-api",
				Dir: filepath.FromSlash("/home/me/.cache/shop-api"),
				URL: "https://github.com/example/shop-api",
			},
			{ID: "market-api", Dir: filepath.FromSlash("/home/me/work/market-api")},
			{ID: "old-api", Dir: filepath.FromSlash("/srv/old-api")},
			{ID: "broken-api", Dir: filepath.FromSlash("/home/meme/broken-api")},
		},
		analyses: map[string]*domain.Analysis{
			"shop-api": {
				GoVersion: "1.23.0",
				Finished:  finished,
				Files:     []domain.File{{Path: "main.go"}, {Path: "main_test.go"}},
			},
		},
		errs: map[string]error{
			"old-api":    fmt.Errorf("open analysis of old-api: %w", domain.ErrOutdatedAnalysis),
			"broken-api": errors.New("decode: unexpected EOF"),
		},
	}

	got, err := newProjects(saved, home).List()
	if err != nil {
		t.Fatal(err)
	}

	want := []ProjectSummary{
		{
			Name: "shop-api", Location: "https://github.com/example/shop-api", State: domain.ProjectAnalyzed,
			GoVersion: "1.23.0", Files: 2, Finished: finished,
		},
		{Name: "market-api", Location: filepath.FromSlash("~/work/market-api"), State: domain.ProjectNotAnalyzed},
		{Name: "old-api", Location: filepath.FromSlash("/srv/old-api"), State: domain.ProjectNotAnalyzed},
		{Name: "broken-api", Location: filepath.FromSlash("/home/meme/broken-api"), State: domain.ProjectNotAnalyzed},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("List() = %+v, want %+v", got, want)
	}
}

// SET-05。保存した結果の解析しないフォルダかテストが、今の設定と違えば、古いとする。解析したプログラムとブランチ、フォルダの並びは比べない。
// ほかの指定が当たるフォルダの中を指す指定は、除くフォルダを変えないので比べない。
func TestListTellsWhetherTheResultWasMadeWithOtherSettings(t *testing.T) {
	t.Parallel()

	skip := []string{"vendor/", "testdata/"}
	now := domain.Condition{Skip: skip, Analyzer: "new"}

	cases := []struct {
		name      string
		condition domain.Condition
		want      bool
	}{
		{"same settings", now, false},
		{"other analyzer", domain.Condition{Skip: skip, Analyzer: "old"}, false},
		{"other folders", domain.Condition{Skip: []string{"vendor/"}, Analyzer: "new"}, true},
		// 並びは解析の結果を変えない
		{"folders in other order", domain.Condition{Skip: []string{"testdata/", "vendor/"}, Analyzer: "new"}, false},
		// vendor/ が vendor/x/ を含むので、vendor/x/ を外しても除くフォルダは変わらない
		{
			"folder inside a skipped folder removed",
			domain.Condition{Skip: []string{"vendor/", "vendor/x/", "testdata/"}, Analyzer: "new"},
			false,
		},
		{"tests skipped", domain.Condition{Skip: skip, SkipTests: true, Analyzer: "new"}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			saved := &savedProjects{
				projects: []domain.Project{
					{ID: "app", Dir: filepath.FromSlash("/srv/app"), Branch: "main", Skip: skip},
				},
				analyses: map[string]*domain.Analysis{"app": {Condition: c.condition}},
			}

			got, err := newProjects(saved, home).List()
			if err != nil {
				t.Fatal(err)
			}

			if len(got) != 1 || got[0].Stale != c.want {
				t.Errorf("List() = %+v, want Stale %v", got, c.want)
			}
		})
	}
}

func TestListWithoutProjectsIsEmpty(t *testing.T) {
	t.Parallel()

	got, err := newProjects(&savedProjects{}, home).List()
	if err != nil || len(got) != 0 {
		t.Errorf("List() = %v, %v, want no projects and no error", got, err)
	}
}

func TestListFailsWhenTheProjectsCannotBeRead(t *testing.T) {
	t.Parallel()

	readErr := errors.New("unsupported save format version")

	if _, err := newProjects(&savedProjects{projectsErr: readErr}, home).List(); !errors.Is(err, readErr) {
		t.Errorf("List() error = %v, want %v", err, readErr)
	}
}

type savedProjects struct {
	projects    []domain.Project
	projectsErr error
	analyses    map[string]*domain.Analysis
	errs        map[string]error
	saved       []domain.Project
	saveErr     error
	removed     []string
	removeErr   error
	marks       map[string][]domain.Mark
	unmarked    []string
	read        map[string][]string
	unread      []string
	orders      map[string]domain.TourOrder
	unordered   []string
	orderErr    error
	repos       string
	temp        string
}

func (s *savedProjects) Projects() ([]domain.Project, error) {
	return s.projects, s.projectsErr
}

func (s *savedProjects) Analysis(id string) (*domain.Analysis, error) {
	if err, ok := s.errs[id]; ok {
		return nil, err
	}

	if a, ok := s.analyses[id]; ok {
		return a, nil
	}

	return nil, fs.ErrNotExist
}

func (s *savedProjects) RemoveAnalysis(id string) error {
	if s.removeErr != nil {
		return s.removeErr
	}

	s.removed = append(s.removed, id)

	return nil
}

func (s *savedProjects) Marks(id string) ([]domain.Mark, error) {
	return s.marks[id], nil
}

func (s *savedProjects) SaveMarks(id string, marks []domain.Mark) error {
	if s.marks == nil {
		s.marks = map[string][]domain.Mark{}
	}

	s.marks[id] = marks

	return nil
}

func (s *savedProjects) RemoveMarks(id string) error {
	delete(s.marks, id)

	s.unmarked = append(s.unmarked, id)

	return nil
}

func (s *savedProjects) ReadFiles(id string) ([]string, error) {
	return s.read[id], nil
}

func (s *savedProjects) SaveReadFiles(id string, files []string) error {
	if s.read == nil {
		s.read = map[string][]string{}
	}

	s.read[id] = files

	return nil
}

func (s *savedProjects) RemoveReadFiles(id string) error {
	delete(s.read, id)

	s.unread = append(s.unread, id)

	return nil
}

func (s *savedProjects) TourOrder(id string) (domain.TourOrder, error) {
	return s.orders[id], s.orderErr
}

func (s *savedProjects) SaveTourOrder(id string, order domain.TourOrder) error {
	if s.orders == nil {
		s.orders = map[string]domain.TourOrder{}
	}

	s.orders[id] = order

	return nil
}

func (s *savedProjects) RemoveTourOrder(id string) error {
	delete(s.orders, id)

	s.unordered = append(s.unordered, id)

	return nil
}

func (s *savedProjects) ReposDir() string {
	return s.repos
}

func (s *savedProjects) TempDir() string {
	return s.temp
}

func (s *savedProjects) SaveProjects(projects []domain.Project) error {
	if s.saveErr != nil {
		return s.saveErr
	}

	s.saved = projects

	return nil
}

func TestListShortensHomeWithTrailingSeparator(t *testing.T) {
	t.Parallel()

	saved := &savedProjects{projects: []domain.Project{{ID: "app", Dir: filepath.FromSlash("/home/me/work/app")}}}

	got, err := newProjects(saved, home+string(filepath.Separator)).List()
	if err != nil {
		t.Fatal(err)
	}

	if want := filepath.FromSlash("~/work/app"); len(got) != 1 || got[0].Location != want {
		t.Errorf("List() = %+v, want Location %q", got, want)
	}
}

// PRJ-08。解析している間と、失敗した後は、保存した結果があっても、その様子を出す。
func TestListShowsAnalysesInProgressAndFailed(t *testing.T) {
	t.Parallel()

	finished := time.Date(2026, time.December, 7, 14, 32, 0, 0, time.UTC)
	saved := &savedProjects{
		projects: []domain.Project{{ID: "running"}, {ID: "failed"}, {ID: "done"}, {ID: "new"}},
		analyses: map[string]*domain.Analysis{
			"failed": {GoVersion: "1.23", Finished: finished},
			"done":   {GoVersion: "1.23", Finished: finished},
		},
	}
	runs := fakeRuns{
		"running": {State: domain.ProjectAnalyzing},
		"failed":  {State: domain.ProjectFailed},
		"done":    {State: domain.ProjectAnalyzed},
	}

	got, err := NewProjectsUsecase(
		saved,
		findGoModAtTop,
		ProjectGit{CheckRepository: inRepository},
		home,
		runs,
	).List()
	if err != nil {
		t.Fatal(err)
	}

	want := []ProjectSummary{
		{Name: "running", State: domain.ProjectAnalyzing},
		{Name: "failed", State: domain.ProjectFailed, GoVersion: "1.23", Finished: finished},
		{Name: "done", State: domain.ProjectAnalyzed, GoVersion: "1.23", Finished: finished},
		{Name: "new", State: domain.ProjectNotAnalyzed},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("List() = %+v, want %+v", got, want)
	}
}

type fakeRuns map[string]AnalysisRun

func (f fakeRuns) Running(id string) (AnalysisRun, bool) {
	run, ok := f[id]

	return run, ok
}

func (fakeRuns) Forget(string) error {
	return nil
}

// PRJ-08。保存先を読む間に初めての解析が終わっても、一度もなかった「未解析」を返さない。
func TestListDoesNotShowNotAnalyzedWhenAnalysisFinishesWhileReading(t *testing.T) {
	t.Parallel()

	runs := fakeRuns{"app": {State: domain.ProjectAnalyzing}}
	saved := &finishWhileReading{
		savedProjects: &savedProjects{projects: []domain.Project{{ID: "app"}}},
		runs:          runs,
	}

	got, err := NewProjectsUsecase(
		saved,
		findGoModAtTop,
		ProjectGit{CheckRepository: inRepository},
		home,
		runs,
	).List()
	if err != nil {
		t.Fatal(err)
	}

	if len(got) != 1 || got[0].State == domain.ProjectNotAnalyzed {
		t.Errorf("List() = %+v, want analyzing or analyzed", got)
	}
}

// finishWhileReading は、解析結果を読んだ直後に、解析を終えて結果を保存する。
type finishWhileReading struct {
	*savedProjects

	runs fakeRuns
}

func (s *finishWhileReading) Analysis(id string) (*domain.Analysis, error) {
	defer func() {
		s.analyses = map[string]*domain.Analysis{id: {GoVersion: "1.23"}}
		s.runs[id] = AnalysisRun{State: domain.ProjectAnalyzed}
	}()

	return s.savedProjects.Analysis(id)
}

// ANA-24。一覧は git を動かさない。理由は、変更の確認と注意するファイルが、そのプロジェクトの分だけ読む。
func TestListDoesNotRunGit(t *testing.T) {
	t.Parallel()

	saved := &savedProjects{projects: []domain.Project{{ID: "app", Dir: filepath.FromSlash("/work/app")}}}
	check := func(context.Context, string) error {
		t.Error("List() ran git")

		return nil
	}

	projects := NewProjectsUsecase(saved, findGoModAtTop, ProjectGit{CheckRepository: check}, home, fakeRuns(nil))
	if _, err := projects.List(); err != nil {
		t.Fatal(err)
	}
}

// ANA-24。変更の確認と注意するファイルで git を使えない理由を、git の外のフォルダと、git がないときで分けて返す。
func TestGitTellsWhyGitCannotBeUsed(t *testing.T) {
	t.Parallel()

	unknown := errors.New("cannot change to the folder")
	reasons := map[string]error{
		filepath.FromSlash("/work/outside"): fmt.Errorf("check: %w", domain.ErrNotRepository),
		filepath.FromSlash("/work/no-git"):  fmt.Errorf("check: %w", domain.ErrNoGit),
		filepath.FromSlash("/work/missing"): unknown,
	}
	check := func(_ context.Context, dir string) error { return reasons[dir] }
	saved := &savedProjects{projects: []domain.Project{
		{ID: "inside", Dir: filepath.FromSlash("/work/inside")},
		{ID: "outside", Dir: filepath.FromSlash("/work/outside")},
		{ID: "no-git", Dir: filepath.FromSlash("/work/no-git")},
		{ID: "missing", Dir: filepath.FromSlash("/work/missing")},
	}}
	projects := NewProjectsUsecase(saved, findGoModAtTop, ProjectGit{CheckRepository: check}, home, fakeRuns(nil))

	// git の外か、わからないときは、git の外と言わない
	for id, want := range map[string]GitProblem{
		"inside": GitUsable, "outside": GitOutside, "no-git": GitMissing, "missing": GitUsable,
	} {
		if got, err := projects.Git(t.Context(), id); got != want || err != nil {
			t.Errorf("Git(%s) = %v, %v, want %v", id, got, err, want)
		}
	}

	if _, err := projects.Git(t.Context(), "unknown"); !errors.Is(err, ErrProjectNotFound) {
		t.Errorf("Git(unknown) error = %v, want %v", err, ErrProjectNotFound)
	}
}

func inRepository(context.Context, string) error { return nil }
