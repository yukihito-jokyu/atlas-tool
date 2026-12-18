package usecase

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

func TestAddSavesFolderWithItsNameAndSkippedFolders(t *testing.T) {
	t.Parallel()

	repo := writeRepo(t, "shop-api", true)
	saved := &savedProjects{projects: []domain.Project{{ID: "market-api", Dir: writeRepo(t, "market-api", true)}}}

	skip := []string{" vendor/ ", "", "testdata/"}

	got, err := newProjects(saved, t.TempDir()).Add(t.Context(), repo+string(filepath.Separator), "main", skip)
	if err != nil {
		t.Fatal(err)
	}

	if got != "shop-api" {
		t.Errorf("Add() = %q, want shop-api", got)
	}

	want := []domain.Project{
		saved.projects[0],
		{ID: "shop-api", Dir: repo, Skip: []string{"vendor/", "testdata/"}},
	}
	if !reflect.DeepEqual(saved.saved, want) {
		t.Errorf("saved %+v, want %+v", saved.saved, want)
	}
}

func TestAddExpandsHome(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	repo := filepath.Join(home, "work", "app")
	writeGoMod(t, repo)

	saved := &savedProjects{}
	if _, err := newProjects(saved, home).Add(t.Context(), filepath.Join("~", "work", "app"), "", nil); err != nil {
		t.Fatal(err)
	}

	if len(saved.saved) != 1 || saved.saved[0].Dir != repo {
		t.Errorf("saved %+v, want Dir %s", saved.saved, repo)
	}
}

func TestAddGivesAnotherNameWhenTheNameIsTaken(t *testing.T) {
	t.Parallel()

	saved := &savedProjects{projects: []domain.Project{
		{ID: "app", Dir: writeRepo(t, "app", true)},
		{ID: "app-2", Dir: writeRepo(t, "app", true)},
	}}

	got, err := newProjects(saved, "").Add(t.Context(), writeRepo(t, "app", true), "", nil)
	if err != nil || got != "app-3" {
		t.Errorf("Add() = %q, %v, want app-3", got, err)
	}
}

func TestAddRefusesWithReason(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	registered := filepath.Join(home, "app")
	writeGoMod(t, registered)

	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(registered, link); err != nil {
		t.Fatal(err)
	}

	file := filepath.Join(registered, "go.mod")

	tests := []struct {
		name     string
		location string
		want     error
	}{
		{"空", "  ", ErrFolderNotFound},
		{"ない", filepath.Join(home, "missing"), ErrFolderNotFound},
		{"相対", "app", ErrFolderNotFound},
		{"ファイル", file, ErrFolderNotFound},
		{"go.mod がない", writeRepo(t, "plain", false), domain.ErrNoGoMod},
		{"同じフォルダ", registered, ErrRegistered},
		{"末尾に区切り", registered + string(filepath.Separator), ErrRegistered},
		{"リンク", link, ErrRegistered},
		{"ホームから", filepath.Join("~", "app"), ErrRegistered},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			saved := &savedProjects{projects: []domain.Project{{ID: "app", Dir: registered}}}

			if _, err := newProjects(saved, home).Add(t.Context(), tt.location, "", nil); !errors.Is(err, tt.want) {
				t.Errorf("Add(%q) error = %v, want %v", tt.location, err, tt.want)
			}

			if saved.saved != nil {
				t.Errorf("saved %+v, want nothing", saved.saved)
			}
		})
	}
}

func TestAddLooksForGoModWithSkippedFolders(t *testing.T) {
	t.Parallel()

	var got []string

	find := func(_ string, skip []string) error {
		got = skip

		return nil
	}

	_, err := NewProjectsUsecase(&savedProjects{}, find, ProjectGit{CheckRepository: inRepository}, "", fakeRuns(nil)).
		Add(t.Context(), writeRepo(t, "app", false), "", []string{"tools/"})
	if err != nil || !reflect.DeepEqual(got, []string{"tools/"}) {
		t.Errorf("Add() = %v, looked with skip %v, want nil and [tools/]", err, got)
	}
}

func TestAddFailsWhenTheProjectsCannotBeSaved(t *testing.T) {
	t.Parallel()

	saveErr := errors.New("disk full")
	saved := &savedProjects{saveErr: saveErr}

	if _, err := newProjects(saved, "").Add(t.Context(), writeRepo(t, "app", true), "", nil); !errors.Is(err, saveErr) {
		t.Errorf("Add() error = %v, want %v", err, saveErr)
	}
}

func newProjects(saved *savedProjects, home string) *ProjectsUsecase {
	return NewProjectsUsecase(saved, findGoModAtTop, ProjectGit{CheckRepository: inRepository}, home, fakeRuns(nil))
}

// gosource.FindGoMod の代わり。下のフォルダの探し方は gosource で確かめる
func findGoModAtTop(dir string, _ []string) error {
	if _, err := os.Stat(filepath.Join(dir, "go.mod")); errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%w in %s", domain.ErrNoGoMod, dir)
	}

	return nil
}

func writeRepo(t *testing.T, name string, withGoMod bool) string {
	t.Helper()

	dir := filepath.Join(t.TempDir(), name)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}

	if withGoMod {
		writeGoMod(t, dir)
	}

	return dir
}

func writeGoMod(t *testing.T, dir string) {
	t.Helper()

	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/app\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}
