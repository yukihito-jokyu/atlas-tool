package usecase

import (
	"bytes"
	"context"
	"encoding/gob"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

const (
	commitA  = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	commitB  = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	analyzer = "build-1"
	// exportedMark は、書き出したフォルダにだけ置くファイル。
	exportedMark = "exported"
)

func TestOpenUsesTheSavedAnalysisOfTheSameCommitAndCondition(t *testing.T) {
	t.Parallel()

	for name, skip := range map[string][]string{
		"skip":       {"vendor/", "testdata/"},
		"empty skip": {},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			r := newRepository(commitA)
			project := domain.Project{ID: "p1", Dir: "/src/app", Skip: skip}

			first := open(t, r, analyzer, project)
			second := open(t, r, analyzer, project)

			if r.loads != 1 {
				t.Errorf("analyzed %d times, want 1", r.loads)
			}

			if !reflect.DeepEqual(second.Functions, first.Functions) || second.Commit != commitA {
				t.Errorf("second Open() = %+v, want the saved %+v", second, first)
			}
		})
	}
}

// 解析しないフォルダの並びは、解析の結果を変えないので、並べ替えただけでは解析し直さない
func TestOpenUsesTheSavedAnalysisWhenOnlyTheOrderOfSkippedFoldersChanges(t *testing.T) {
	t.Parallel()

	r := newRepository(commitA)
	open(t, r, analyzer, domain.Project{ID: "p1", Dir: "/src/app", Skip: []string{"vendor/", "testdata/"}})
	open(t, r, analyzer, domain.Project{ID: "p1", Dir: "/src/app", Skip: []string{"testdata/", "vendor/"}})

	if r.loads != 1 {
		t.Errorf("analyzed %d times, want 1", r.loads)
	}
}

// ほかの指定が当たるフォルダの中を指す指定は、除くフォルダを変えないので、外しただけでは解析し直さない
func TestOpenUsesTheSavedAnalysisWhenOnlyAFolderInsideASkippedFolderIsRemoved(t *testing.T) {
	t.Parallel()

	r := newRepository(commitA)
	open(t, r, analyzer, domain.Project{ID: "p1", Dir: "/src/app", Skip: []string{"vendor/", "vendor/x/"}})
	open(t, r, analyzer, domain.Project{ID: "p1", Dir: "/src/app", Skip: []string{"vendor/"}})

	if r.loads != 1 {
		t.Errorf("analyzed %d times, want 1", r.loads)
	}
}

func TestOpenAnalyzesAgainWhenTheCommitOrConditionChanges(t *testing.T) {
	t.Parallel()

	project := domain.Project{ID: "p1", Dir: "/src/app", Skip: []string{"vendor/"}}

	cases := map[string]func(r *repository, project domain.Project) (string, domain.Project){
		"commit": func(r *repository, project domain.Project) (string, domain.Project) {
			r.commits = []string{commitB}

			return analyzer, project
		},
		"skipped folders": func(_ *repository, project domain.Project) (string, domain.Project) {
			project.Skip = []string{"vendor/", "internal/db/"}

			return analyzer, project
		},
		"tests": func(_ *repository, project domain.Project) (string, domain.Project) {
			project.SkipTests = true

			return analyzer, project
		},
		"analyzer": func(_ *repository, project domain.Project) (string, domain.Project) {
			return "build-2", project
		},
		"uncommitted change": func(r *repository, project domain.Project) (string, domain.Project) {
			r.commits = []string{""}

			return analyzer, project
		},
		"unknown analyzer": func(_ *repository, project domain.Project) (string, domain.Project) {
			return "", project
		},
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			r := newRepository(commitA)
			open(t, r, analyzer, project)

			changedAnalyzer, changedProject := change(r, project)
			open(t, r, changedAnalyzer, changedProject)
			open(t, r, changedAnalyzer, changedProject)

			want := 2
			if r.commits[0] == "" || changedAnalyzer == "" {
				want = 3
			}

			if r.loads != want {
				t.Errorf("analyzed %d times, want %d", r.loads, want)
			}
		})
	}
}

func TestOpenDoesNotReuseAnAnalysisWhoseCommitChangedWhileAnalyzing(t *testing.T) {
	t.Parallel()

	r := newRepository(commitA, commitB)
	project := domain.Project{ID: "p1", Dir: "/src/app"}

	first := open(t, r, analyzer, project)
	if first.Commit != "" {
		t.Errorf("Commit = %q, want empty", first.Commit)
	}

	r.commits = []string{commitA}
	open(t, r, analyzer, project)

	if r.loads != 2 {
		t.Errorf("analyzed %d times, want 2", r.loads)
	}
}

func TestOpenAnalyzesAgainWhenTheResultMayDependOnTheMachine(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		missing    []domain.Missing
		unreadable []domain.Unreadable
		want       int
	}{
		"missing dependency": {
			missing: []domain.Missing{{Package: "example.com/lib", Command: "go mod download"}},
			want:    2,
		},
		"go list failed": {
			unreadable: []domain.Unreadable{{Package: "example.com/app/a", Reason: domain.ReasonList}},
			want:       2,
		},
		"type error": {
			unreadable: []domain.Unreadable{{Package: "example.com/app/a", Reason: domain.ReasonType}},
			want:       2,
		},
		"syntax error": {
			unreadable: []domain.Unreadable{{Package: "example.com/app/a", Reason: domain.ReasonSyntax}},
			want:       1,
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			r := newRepository(commitA)
			r.missing = c.missing
			r.unreadable = c.unreadable
			project := domain.Project{ID: "p1", Dir: "/src/app"}

			open(t, r, analyzer, project)
			open(t, r, analyzer, project)

			if r.loads != c.want {
				t.Errorf("analyzed %d times, want %d", r.loads, c.want)
			}
		})
	}
}

func TestOpenRecordsWhenTheAnalysisFinished(t *testing.T) {
	t.Parallel()

	r := newRepository(commitA)
	project := domain.Project{ID: "p1", Dir: "/src/app"}
	analyzed := r.clock

	if got := open(t, r, analyzer, project); !got.Finished.Equal(analyzed) {
		t.Errorf("Finished = %v, want %v", got.Finished, analyzed)
	}

	r.clock = analyzed.Add(time.Hour)
	if got := open(t, r, analyzer, project); !got.Finished.Equal(analyzed) {
		t.Errorf("Finished of the reused analysis = %v, want the first %v", got.Finished, analyzed)
	}

	r.commits = []string{commitB}
	if got := open(t, r, analyzer, project); !got.Finished.Equal(r.clock) {
		t.Errorf("Finished after analyzing again = %v, want %v", got.Finished, r.clock)
	}
}

func TestOpenKeepsTheSavedAnalysisWhenAnalysisFails(t *testing.T) {
	t.Parallel()

	r := newRepository(commitA)
	project := domain.Project{ID: "p1", Dir: "/src/app"}
	saved := open(t, r, analyzer, project)

	r.commits = []string{commitB}
	r.loadErr = errors.New("go list failed")

	u := NewAnalyzeUsecase(r, r.load, r.git(), analyzer, r.now)
	if _, err := u.Open(t.Context(), project, ignoreProgress); !errors.Is(err, r.loadErr) {
		t.Fatalf("Open() error = %v, want %v", err, r.loadErr)
	}

	got, err := r.Analysis(project.ID)
	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(got, saved) {
		t.Errorf("saved analysis = %+v, want the previous %+v", got, saved)
	}
}

// ANA-13。読めるパッケージが 1 つもなければ、空の結果で前回の結果を置き換えずに失敗とする。
func TestOpenFailsWhenNoPackageIsReadable(t *testing.T) {
	t.Parallel()

	// 最後の Go のファイルを消して go.mod を残すと、読めないパッケージもない
	for name, unreadable := range map[string][]domain.Unreadable{
		"unreadable": {{Package: "example.com/app", Reason: domain.ReasonSyntax}},
		"no Go file": nil,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			r := newRepository(commitA)
			project := domain.Project{ID: "p1", Dir: "/src/app"}
			saved := open(t, r, analyzer, project)

			r.commits = []string{commitB}
			r.files = nil
			r.unreadable = unreadable

			u := NewAnalyzeUsecase(r, r.load, r.git(), analyzer, r.now)
			if _, err := u.Open(t.Context(), project, ignoreProgress); !errors.Is(err, domain.ErrNothingReadable) {
				t.Fatalf("Open() error = %v, want %v", err, domain.ErrNothingReadable)
			}

			if got, err := r.Analysis(project.ID); err != nil || !reflect.DeepEqual(got, saved) {
				t.Errorf("saved analysis = %+v, %v, want the previous %+v", got, err, saved)
			}
		})
	}
}

func TestOpenAnalyzesAnotherBranchFromItsCommit(t *testing.T) {
	t.Parallel()

	r := newRepository(commitA)
	r.temp = t.TempDir()
	r.branches = map[string]string{"feature": commitB}
	project := domain.Project{ID: "p1", Dir: "/src/app", Branch: "feature"}

	got := open(t, r, analyzer, project)
	if got.Commit != commitB {
		t.Errorf("Commit = %q, want the commit of the branch %q", got.Commit, commitB)
	}

	if len(r.loaded) != 1 || r.loaded[0].dir == project.Dir || !r.loaded[0].exported {
		t.Errorf("analyzed %+v, want the files of the branch written out once", r.loaded)
	}

	open(t, r, analyzer, project)

	if len(r.loaded) != 1 || r.exports != 1 {
		t.Errorf(
			"analyzed %d and wrote out %d times, want the saved analysis of the same commit",
			len(r.loaded),
			r.exports,
		)
	}

	assertEmpty(t, r.temp)
}

func TestOpenAnalyzesTheWorkingFolderOfTheCurrentBranch(t *testing.T) {
	t.Parallel()

	for name, branch := range map[string]string{"no branch": "", "current branch": "main"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			r := newRepository("")
			r.branches = map[string]string{"main": ""}
			project := domain.Project{ID: "p1", Dir: "/src/app", Branch: branch}

			if got := open(t, r, analyzer, project); got.Commit != "" {
				t.Errorf("Commit = %q, want empty for uncommitted changes", got.Commit)
			}

			if len(r.loaded) != 1 || r.loaded[0].dir != project.Dir || r.exports != 0 {
				t.Errorf(
					"analyzed %+v after %d write-outs, want the working folder %s",
					r.loaded,
					r.exports,
					project.Dir,
				)
			}
		})
	}
}

func TestOpenRemovesTheWrittenOutFilesWhenAnalysisFails(t *testing.T) {
	t.Parallel()

	failure := errors.New("failed")

	cases := map[string]func(r *repository){
		"analysis":  func(r *repository) { r.loadErr = failure },
		"write-out": func(r *repository) { r.exportErr = failure },
	}
	for name, fail := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			r := newRepository(commitA)
			r.temp = t.TempDir()
			r.branches = map[string]string{"feature": commitB}
			fail(r)

			u := NewAnalyzeUsecase(r, r.load, r.git(), analyzer, r.now)

			_, err := u.Open(t.Context(), domain.Project{ID: "p1", Dir: "/src/app", Branch: "feature"}, ignoreProgress)
			if !errors.Is(err, failure) {
				t.Errorf("Open() error = %v, want %v", err, failure)
			}

			assertEmpty(t, r.temp)
		})
	}
}

func TestOpenFailsWhenTheBranchIsMissing(t *testing.T) {
	t.Parallel()

	r := newRepository(commitA)
	r.branches = map[string]string{}
	u := NewAnalyzeUsecase(r, r.load, r.git(), analyzer, r.now)

	_, err := u.Open(t.Context(), domain.Project{ID: "p1", Dir: "/src/app", Branch: "feature"}, ignoreProgress)
	if !errors.Is(err, domain.ErrBranchNotFound) || len(r.loaded) != 0 {
		t.Errorf("Open() error = %v after %d analyses, want %v", err, len(r.loaded), domain.ErrBranchNotFound)
	}
}

func TestOpenFetchesTheNewCommitOfARepositoryAddedByURL(t *testing.T) {
	t.Parallel()

	r := newRepository(commitA)
	project := domain.Project{ID: "app", Dir: "/repos/app", URL: "https://github.com/owner/app.git", Branch: "main"}
	r.branches = map[string]string{"main": ""}

	open(t, r, analyzer, project)

	r.updated = commitB

	if got := open(t, r, analyzer, project); got.Commit != commitB || r.loads != 2 {
		t.Errorf(
			"Open() analyzed %s in %d analyses, want the fetched commit %s analyzed again",
			got.Commit,
			r.loads,
			commitB,
		)
	}

	if want := []string{"/repos/app main", "/repos/app main"}; !reflect.DeepEqual(r.updates, want) {
		t.Errorf("fetched %v, want %v", r.updates, want)
	}
}

func TestOpenAnalyzesTheFetchedCommitOfAnotherBranchOfARepositoryAddedByURL(t *testing.T) {
	t.Parallel()

	r := newRepository(commitA)
	r.temp = t.TempDir()
	project := domain.Project{ID: "app", Dir: "/repos/app", URL: "https://github.com/owner/app.git", Branch: "dev"}
	r.branches = map[string]string{"dev": commitA}
	r.fetched = map[string]string{"dev": commitB}

	if got := open(t, r, analyzer, project); got.Commit != commitB || !got.FromCommit {
		t.Errorf("Open() analyzed %s (from commit %t), want the fetched commit %s", got.Commit, got.FromCommit, commitB)
	}
}

func TestOpenDoesNotFetchAFolder(t *testing.T) {
	t.Parallel()

	r := newRepository(commitA)
	open(t, r, analyzer, domain.Project{ID: "app", Dir: "/src/app"})

	if len(r.updates) != 0 {
		t.Errorf("fetched %v, want nothing for a folder", r.updates)
	}
}

func TestOpenFailsWhenItCannotFetchAndKeepsTheSavedAnalysis(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		err  error
		want error
	}{
		{"つながらない", domain.ErrOffline, domain.ErrOffline},
		{"ブランチが消えた", domain.ErrBranchNotFound, domain.ErrBranchNotFound},
		{"時間切れ", context.DeadlineExceeded, ErrFetchTimeout},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			r := newRepository(commitA)
			project := domain.Project{ID: "app", Dir: "/repos/app", URL: "https://github.com/owner/app.git"}
			saved := open(t, r, analyzer, project)

			r.updateErr = fmt.Errorf("fetch: %w", tt.err)
			u := NewAnalyzeUsecase(r, r.load, r.git(), analyzer, r.now)

			if _, err := u.Open(t.Context(), project, ignoreProgress); !errors.Is(err, tt.want) || r.loads != 1 {
				t.Errorf("Open() error = %v after %d analyses, want %v without analyzing", err, r.loads, tt.want)
			}

			if kept, err := r.Analysis("app"); err != nil || !reflect.DeepEqual(kept, saved) {
				t.Errorf("saved analysis = %+v, %v, want the previous %+v", kept, err, saved)
			}
		})
	}
}

func ignoreProgress(domain.Progress) {}

func open(t *testing.T, r *repository, analyzer string, project domain.Project) *domain.Analysis {
	t.Helper()

	got, err := NewAnalyzeUsecase(r, r.load, r.git(), analyzer, r.now).Open(t.Context(), project, ignoreProgress)
	if err != nil {
		t.Fatal(err)
	}

	return got
}

type loaded struct {
	dir      string
	exported bool
}

// repository は、git、解析、保存の代わり。保存は gob を通し、本物と同じく空の slice を nil で読み戻す。
type repository struct {
	projects   []domain.Project
	commits    []string
	missing    []domain.Missing
	unreadable []domain.Unreadable
	files      []domain.File
	loadErr    error
	loads      int
	loaded     []loaded
	branches   map[string]string
	exportErr  error
	exports    int
	temp       string
	saved      map[string][]byte
	unfinished map[string]bool
	// marking は、やめた解析の後片付けと、外すときの後片付けが、同時に印を消すことがあるので使う
	marking sync.Mutex
	markErr error
	clock   time.Time
	// updates は、取得したリポジトリのフォルダとブランチ。取得すると、updateErr を返すか、今のコミットを updated にして、fetched のコミットを返す。
	updates   []string
	updateErr error
	updated   string
	// fetched は、取得元が答えた、今いるブランチのほかのブランチのコミット。
	fetched map[string]string
}

func assertEmpty(t *testing.T, dir string) {
	t.Helper()

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}

	if len(entries) != 0 {
		t.Errorf("%s has %v, want the written-out files removed", dir, entries)
	}
}

func newRepository(commits ...string) *repository {
	return &repository{
		commits:    commits,
		saved:      map[string][]byte{},
		unfinished: map[string]bool{},
		files:      []domain.File{{Path: "main.go", Package: "example.com/app"}},
		clock:      time.Date(2026, time.December, 7, 14, 32, 0, 0, time.UTC),
	}
}

func (r *repository) SaveAnalysis(id string, analysis *domain.Analysis) error {
	var b bytes.Buffer
	if err := gob.NewEncoder(&b).Encode(analysis); err != nil {
		return fmt.Errorf("encode: %w", err)
	}

	r.saved[id] = b.Bytes()

	return nil
}

func (r *repository) Analysis(id string) (*domain.Analysis, error) {
	b, ok := r.saved[id]
	if !ok {
		return nil, fs.ErrNotExist
	}

	var analysis domain.Analysis
	if err := gob.NewDecoder(bytes.NewReader(b)).Decode(&analysis); err != nil {
		return nil, fmt.Errorf("decode: %w", err)
	}

	return &analysis, nil
}

func (r *repository) MarkUnfinished(id string) error {
	if r.markErr != nil {
		return r.markErr
	}

	r.marking.Lock()
	defer r.marking.Unlock()

	r.unfinished[id] = true

	return nil
}

func (r *repository) ClearUnfinished(id string) error {
	r.marking.Lock()
	defer r.marking.Unlock()

	delete(r.unfinished, id)

	return nil
}

func (r *repository) Unfinished(id string) bool {
	r.marking.Lock()
	defer r.marking.Unlock()

	return r.unfinished[id]
}

func (r *repository) RemoveAnalysis(id string) error {
	delete(r.saved, id)

	return r.ClearUnfinished(id)
}

func (r *repository) Projects() ([]domain.Project, error) {
	return r.projects, nil
}

func (r *repository) SaveProjects(projects []domain.Project) error {
	r.projects = projects

	return nil
}

func (*repository) Marks(string) ([]domain.Mark, error) {
	return nil, nil
}

func (*repository) SaveMarks(string, []domain.Mark) error {
	return nil
}

func (*repository) RemoveMarks(string) error {
	return nil
}

func (*repository) ReadFiles(string) ([]string, error) {
	return nil, nil
}

func (*repository) SaveReadFiles(string, []string) error {
	return nil
}

func (*repository) RemoveReadFiles(string) error {
	return nil
}

func (*repository) TourOrder(string) (domain.TourOrder, error) {
	return domain.TourOrder{}, nil
}

func (*repository) SaveTourOrder(string, domain.TourOrder) error {
	return nil
}

func (*repository) RemoveTourOrder(string) error {
	return nil
}

func (*repository) ReposDir() string {
	return ""
}

func (r *repository) TempDir() string {
	return r.temp
}

func (r *repository) git() Git {
	return Git{Commit: r.commit, Branch: r.branch, Export: r.export, Update: r.update}
}

func (r *repository) update(_ context.Context, dir, branch string) (string, error) {
	r.updates = append(r.updates, dir+" "+branch)

	if r.updateErr != nil {
		return "", r.updateErr
	}

	if r.updated != "" {
		r.commits = []string{r.updated}
	}

	return r.fetched[branch], nil
}

func (r *repository) branch(_ context.Context, _, branch string) (string, error) {
	commit, ok := r.branches[branch]
	if !ok {
		return "", fmt.Errorf("branch %q: %w", branch, domain.ErrBranchNotFound)
	}

	return commit, nil
}

func (r *repository) export(_ context.Context, _, _, into string) (string, error) {
	r.exports++

	if r.exportErr != nil {
		return "", r.exportErr
	}

	dir := filepath.Join(into, "app")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("export: %w", err)
	}

	return dir, os.WriteFile(filepath.Join(dir, exportedMark), nil, 0o600) //nolint:wrapcheck // 試すための代わり
}

func (r *repository) commit(context.Context, string) string {
	c := r.commits[0]
	if len(r.commits) > 1 {
		r.commits = r.commits[1:]
	}

	return c
}

func (r *repository) load(
	_ context.Context,
	dir string,
	_ domain.Scope,
	_ func(domain.Progress),
) (*domain.Analysis, error) {
	if r.loadErr != nil {
		return nil, r.loadErr
	}

	r.loads++

	_, err := os.Stat(filepath.Join(dir, exportedMark))
	r.loaded = append(r.loaded, loaded{dir: dir, exported: err == nil})

	return &domain.Analysis{
		Files:      r.files,
		Functions:  []domain.Function{{FullName: fmt.Sprintf("%s.main%d", dir, r.loads), Name: "main"}},
		Missing:    r.missing,
		Unreadable: r.unreadable,
	}, nil
}

func (r *repository) now() time.Time {
	return r.clock
}
