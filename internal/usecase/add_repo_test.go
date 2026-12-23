package usecase

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

func TestAddClonesTheGitHubRepositoryIntoTheStore(t *testing.T) {
	t.Parallel()

	repos := filepath.Join(t.TempDir(), "repos")
	fake := &fakeClone{goMod: true}
	saved := &savedProjects{}

	got, err := newRepoProjects(saved, fake, repos).
		Add(t.Context(), " https://github.com/golang/example.git/ ", " dev ", []string{"vendor/", " "})
	if err != nil {
		t.Fatal(err)
	}

	if got != "example" {
		t.Errorf("Add() = %q, want example", got)
	}

	if fake.url != "https://github.com/golang/example" || fake.branch != "dev" {
		t.Errorf("cloned %s at %q, want https://github.com/golang/example at dev", fake.url, fake.branch)
	}

	want := []domain.Project{{
		ID: "example", Dir: filepath.Join(repos, "example"), URL: "https://github.com/golang/example",
		Branch: "dev", Skip: []string{"vendor/"},
	}}
	if !reflect.DeepEqual(saved.saved, want) {
		t.Errorf("saved %+v, want %+v", saved.saved, want)
	}

	if _, err := os.Stat(filepath.Join(repos, "example", "go.mod")); err != nil {
		t.Errorf("cloned repository is not in the store: %v", err)
	}

	if names := folderNames(t, repos); !reflect.DeepEqual(names, []string{"example"}) {
		t.Errorf("repos has %v, want only example", names)
	}

	// 強制終了で残った取得の途中のフォルダは、起動したときに一時のフォルダごと消す
	if filepath.Dir(fake.dir) != saved.temp {
		t.Errorf("cloned into %s, want a folder in %s", fake.dir, saved.temp)
	}
}

func TestAddClonesOverSSHWhenGivenTheSSHForm(t *testing.T) {
	t.Parallel()

	fake := &fakeClone{goMod: true}

	_, err := newRepoProjects(&savedProjects{}, fake, t.TempDir()).
		Add(t.Context(), "git@github.com:golang/example.git", "", nil)
	if err != nil || fake.url != "git@github.com:golang/example.git" || fake.branch != "" {
		t.Errorf("Add() = %v, cloned %s at %q, want git@github.com:golang/example.git at the default branch",
			err, fake.url, fake.branch)
	}
}

func TestAddGivesARepositoryAnotherNameWhenTheNameOrItsFolderIsTaken(t *testing.T) {
	t.Parallel()

	repos := t.TempDir()
	// 一覧から外したプロジェクトのフォルダは残るので、名前が空いていても使わない
	if err := os.Mkdir(filepath.Join(repos, "example-2"), 0o700); err != nil {
		t.Fatal(err)
	}

	saved := &savedProjects{projects: []domain.Project{{ID: "example", Dir: writeRepo(t, "example", true)}}}

	got, err := newRepoProjects(saved, &fakeClone{goMod: true}, repos).
		Add(t.Context(), "github.com/golang/example", "", nil)
	if err != nil || got != "example-3" {
		t.Fatalf("Add() = %q, %v, want example-3", got, err)
	}

	if dir := saved.saved[1].Dir; dir != filepath.Join(repos, "example-3") {
		t.Errorf("Dir = %s, want %s", dir, filepath.Join(repos, "example-3"))
	}
}

func TestAddRefusesARepositoryWithReasonAndLeavesNothing(t *testing.T) {
	t.Parallel()

	registered := domain.Project{ID: "example", Dir: "/elsewhere", URL: "https://github.com/golang/example"}
	other := "https://github.com/golang/other"

	tests := []struct {
		name     string
		location string
		fake     *fakeClone
		want     error
	}{
		{"GitHub でない", "https://gitlab.com/golang/example", nil, domain.ErrNotGitHubURL},
		{"資格情報入り", "https://user:secret-token@github.com/golang/other", nil, domain.ErrCredentialsInURL},
		{"登録済み", "git@github.com:Golang/Example.git", nil, ErrRepoRegistered},
		{"取得できない", other, &fakeClone{err: domain.ErrRepoUnreachable}, domain.ErrRepoUnreachable},
		{"ないブランチ", other, &fakeClone{err: domain.ErrBranchNotFound}, domain.ErrBranchNotFound},
		{"つながらない", other, &fakeClone{err: domain.ErrOffline}, domain.ErrOffline},
		{"git がない", other, &fakeClone{err: domain.ErrNoGit}, domain.ErrNoGit},
		{"そのほか", other, &fakeClone{err: domain.ErrFetchFailed}, domain.ErrFetchFailed},
		{"時間切れ", other, &fakeClone{err: context.DeadlineExceeded}, ErrFetchTimeout},
		{"go.mod がない", other, &fakeClone{}, ErrRepoNoGoMod},
		{"取得の間に登録された", other, &fakeClone{goMod: true, register: true}, ErrRepoRegistered},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			repos := t.TempDir()
			saved := &savedProjects{projects: []domain.Project{registered}}

			fake := tt.fake
			if fake == nil {
				fake = &fakeClone{goMod: true}
			}

			fake.saved = saved

			_, err := newRepoProjects(saved, fake, repos).Add(t.Context(), tt.location, "", nil)
			if !errors.Is(err, tt.want) {
				t.Errorf("Add() error = %v, want %v", err, tt.want)
			}

			if err != nil && strings.Contains(err.Error(), "secret-token") {
				t.Errorf("error %q contains the token", err)
			}

			if tt.fake == nil && fake.url != "" {
				t.Errorf("cloned %s, want no clone", fake.url)
			}

			assertNothingAdded(t, saved, repos)
		})
	}
}

// git がブランチの名前として受けない名前は、取得せずに、ないブランチとする
func TestAddRefusesABadBranchName(t *testing.T) {
	t.Parallel()

	repos := t.TempDir()
	saved := &savedProjects{}
	fake := &fakeClone{goMod: true, saved: saved}

	_, err := newRepoProjects(
		saved,
		fake,
		repos,
	).Add(t.Context(), "https://github.com/golang/example", "release\nnext", nil)
	if !errors.Is(err, domain.ErrBranchNotFound) {
		t.Errorf("Add() error = %v, want ErrBranchNotFound", err)
	}

	if fake.url != "" {
		t.Errorf("cloned %s, want no clone", fake.url)
	}

	assertNothingAdded(t, saved, repos)
}

func TestAddRemovesTheClonedRepositoryWhenTheProjectsCannotBeSaved(t *testing.T) {
	t.Parallel()

	repos := t.TempDir()
	saveErr := errors.New("disk full")

	_, err := newRepoProjects(&savedProjects{saveErr: saveErr}, &fakeClone{goMod: true}, repos).
		Add(t.Context(), "https://github.com/golang/example", "", nil)
	if !errors.Is(err, saveErr) {
		t.Errorf("Add() error = %v, want %v", err, saveErr)
	}

	assertNothingAdded(t, &savedProjects{}, repos)
}

func TestAddDoesNotRegisterWhenCanceledAfterTheFetch(t *testing.T) {
	t.Parallel()

	repos := t.TempDir()
	saved := &savedProjects{repos: repos, temp: filepath.Join(t.TempDir(), "tmp")}
	ctx, cancel := context.WithCancel(t.Context())
	findGoMod := func(dir string, folders []string) error {
		cancel()

		return findGoModAtTop(dir, folders)
	}

	_, err := NewProjectsUsecase(
		saved,
		findGoMod,
		ProjectGit{Clone: (&fakeClone{goMod: true}).clone, CheckRepository: inRepository},
		"",
		fakeRuns(nil),
	).
		Add(ctx, "https://github.com/golang/example", "", nil)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("Add() error = %v, want %v", err, context.Canceled)
	}

	assertNothingAdded(t, saved, repos)
}

func TestAddLimitsTheTimeToFetch(t *testing.T) {
	t.Parallel()

	fake := &fakeClone{goMod: true}

	_, err := newRepoProjects(&savedProjects{}, fake, t.TempDir()).
		Add(t.Context(), "https://github.com/golang/example", "", nil)
	if err != nil {
		t.Fatal(err)
	}

	if !fake.deadline {
		t.Error("cloned without a deadline")
	}
}

func newRepoProjects(saved *savedProjects, fake *fakeClone, repos string) *ProjectsUsecase {
	saved.repos = repos
	saved.temp = filepath.Join(filepath.Dir(repos), "tmp")

	return NewProjectsUsecase(
		saved,
		findGoModAtTop,
		ProjectGit{Clone: fake.clone, CheckRepository: inRepository},
		"",
		fakeRuns(nil),
	)
}

// git の代わり。取得の途中で失敗しても、書きかけのファイルが残るようにする
type fakeClone struct {
	goMod    bool
	err      error
	register bool
	saved    *savedProjects

	url      string
	branch   string
	dir      string
	deadline bool
}

func (f *fakeClone) clone(ctx context.Context, url, branch, dir string) error {
	f.url, f.branch, f.dir = url, branch, dir
	_, f.deadline = ctx.Deadline()

	if err := os.WriteFile(filepath.Join(dir, "README"), []byte("partial\n"), 0o600); err != nil {
		return fmt.Errorf("write README: %w", err)
	}

	if f.goMod {
		if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/app\n"), 0o600); err != nil {
			return fmt.Errorf("write go.mod: %w", err)
		}
	}

	if f.register {
		f.saved.projects = append(f.saved.projects, domain.Project{ID: "other", URL: "git@github.com:golang/other.git"})
	}

	return f.err
}

func assertNothingAdded(t *testing.T, saved *savedProjects, repos string) {
	t.Helper()

	if saved.saved != nil {
		t.Errorf("saved %+v, want nothing", saved.saved)
	}

	if names := folderNames(t, repos); len(names) != 0 {
		t.Errorf("repos has %v, want the half-made folder removed", names)
	}

	if names, err := os.ReadDir(saved.temp); err == nil && len(names) != 0 {
		t.Errorf("%s has %v, want the half-made folder removed", saved.temp, names)
	}
}

func folderNames(t *testing.T, dir string) []string {
	t.Helper()

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}

	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}

	return names
}
