package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/yukihito-jokyu/atlas-tool/internal/adapter/git"
	"github.com/yukihito-jokyu/atlas-tool/internal/adapter/gosource"
	"github.com/yukihito-jokyu/atlas-tool/internal/adapter/store"
	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
	"github.com/yukihito-jokyu/atlas-tool/internal/usecase"
)

// ANA-15: 作業の途中のリポジトリで、今いるブランチも、ほかのブランチも、リポジトリを変えずに解析する。
func TestAnalyzeKeepsTheWorkInProgress(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	write(t, dir, "go.mod", "module example.com/app\n\ngo 1.23\n")
	write(t, dir, "main.go", "package main\n\nfunc main() {}\n")
	runGit(t, dir, "init", "-q", "-b", "main")
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-q", "-m", "first")
	runGit(t, dir, "switch", "-q", "-c", "feature")
	write(t, dir, "feature.go", "package main\n\nfunc OnlyInFeature() {}\n")
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-q", "-m", "feature")
	runGit(t, dir, "switch", "-q", "main")
	write(t, dir, "main.go", "package main\n\nfunc main() {}\n\nfunc Stashed() {}\n")
	runGit(t, dir, "stash", "-q")
	write(t, dir, "main.go", "package main\n\nfunc main() {}\n\nfunc Uncommitted() {}\n")
	write(t, dir, "new.go", "package main\n\nfunc Untracked() {}\n")

	saved := store.New(t.TempDir())
	u := usecase.NewAnalyzeUsecase(
		saved,
		gosource.LoadWithProgress,
		usecase.Git{
			Commit: git.Commit,
			Branch: git.BranchCommit,
			Export: git.Export,
			Update: git.Update,
		},
		"test",
		time.Now,
	)

	for _, c := range []struct {
		branch string
		want   []string
		absent string
	}{
		{"", []string{"Uncommitted", "Untracked"}, "OnlyInFeature"},
		{"main", []string{"Uncommitted", "Untracked"}, "OnlyInFeature"},
		{"feature", []string{"OnlyInFeature"}, "Uncommitted"},
	} {
		before := repositoryState(t, dir)

		project := domain.Project{ID: "app-" + c.branch, Dir: dir, Branch: c.branch}

		analysis, err := u.Open(t.Context(), project, func(domain.Progress) {})
		if err != nil {
			t.Fatalf("branch %q: %v", c.branch, err)
		}

		if after := repositoryState(t, dir); after != before {
			t.Errorf("branch %q changed the repository\nbefore:\n%s\nafter:\n%s", c.branch, before, after)
		}

		names := functionNames(analysis)
		if slices.ContainsFunc(c.want, func(n string) bool { return !slices.Contains(names, n) }) ||
			slices.Contains(names, c.absent) || slices.Contains(names, "Stashed") {
			t.Errorf("branch %q: functions = %v, want %v and no %s or Stashed", c.branch, names, c.want, c.absent)
		}
	}

	if entries, err := os.ReadDir(saved.TempDir()); err != nil || len(entries) != 0 {
		t.Errorf("temporary folders = %v, %v, want them removed", entries, err)
	}
}

// ANA-24、ANA-17。git の外のフォルダは、git があってもなくても解析でき、コミットがないので、開くたびに解析し直す。
// 一時のフォルダがどこかのリポジトリの下にあっても、その外と見るよう、探すのを一時のフォルダで止める。
func TestAnalyzeFolderOutsideGit(t *testing.T) {
	goCommand, err := exec.LookPath("go")
	if err != nil {
		t.Fatal(err)
	}

	onlyGo := t.TempDir()
	if err := os.Symlink(goCommand, filepath.Join(onlyGo, "go")); err != nil {
		t.Fatal(err)
	}

	for name, path := range map[string]string{"with git": os.Getenv("PATH"), "without git": onlyGo} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			write(t, dir, "go.mod", "module example.com/app\n\ngo 1.23\n")
			write(t, dir, "main.go", "package main\n\nfunc main() {}\n")
			t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(dir))
			t.Setenv("PATH", path)

			if loads := openTwice(t, dir); loads != 2 {
				t.Errorf("analyzed %d times, want every time", loads)
			}
		})
	}
}

// SET-03。設定で解析しないフォルダとテストを変えて解析し直すと、同じコミットでも、結果から消える
func TestAnalyzeAgainFollowsTheProjectSettings(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	write(t, dir, "go.mod", "module example.com/app\n\ngo 1.23\n")
	write(t, dir, "main.go", "package main\n\nimport \"example.com/app/internal/db\"\n\nfunc main() { db.Open() }\n")
	write(t, dir, "main_test.go", "package main\n\nimport \"testing\"\n\nfunc TestMain(t *testing.T) { main() }\n")

	if err := os.MkdirAll(filepath.Join(dir, "internal", "db"), 0o700); err != nil {
		t.Fatal(err)
	}

	write(t, dir, filepath.Join("internal", "db", "db.go"), "package db\n\nfunc Open() {}\n")
	runGit(t, dir, "init", "-q", "-b", "main")
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-q", "-m", "first")

	saved := store.New(t.TempDir())

	project := domain.Project{ID: "app", Dir: dir, Skip: domain.DefaultSkippedFolders()}
	if err := saved.SaveProjects([]domain.Project{project}); err != nil {
		t.Fatal(err)
	}

	analyses := usecase.NewAnalyzeUsecase(saved, gosource.LoadWithProgress, usecase.Git{
		Commit: git.Commit, Branch: git.BranchCommit, Export: git.Export, Update: git.Update,
	}, "test", time.Now)
	projects := usecase.NewProjectsUsecase(saved, gosource.FindGoMod, usecase.ProjectGit{}, "", analyses)

	open := func() []string {
		t.Helper()

		list, err := saved.Projects()
		if err != nil {
			t.Fatal(err)
		}

		analysis, err := analyses.Open(t.Context(), list[0], func(domain.Progress) {})
		if err != nil {
			t.Fatal(err)
		}

		var files []string
		for _, f := range analysis.Files {
			files = append(files, f.Path)
		}

		return files
	}

	if got, want := open(), []string{"internal/db/db.go", "main.go", "main_test.go"}; !slices.Equal(got, want) {
		t.Fatalf("files before = %v, want %v", got, want)
	}

	settings := usecase.ProjectSettings{Skip: []string{"vendor/", "testdata/", "internal/db/"}, SkipTests: true}
	if err := projects.SaveSettings("app", settings); err != nil {
		t.Fatal(err)
	}

	if got, want := open(), []string{"main.go"}; !slices.Equal(got, want) {
		t.Errorf("files after = %v, want %v", got, want)
	}
}

// openTwice は、dir のプロジェクトを 2 回開き、解析した回数を返す。
func openTwice(t *testing.T, dir string) int {
	t.Helper()

	loads := 0
	load := func(
		ctx context.Context, dir string, scope domain.Scope, report func(domain.Progress),
	) (*domain.Analysis, error) {
		loads++

		return gosource.LoadWithProgress(ctx, dir, scope, report)
	}
	u := usecase.NewAnalyzeUsecase(store.New(t.TempDir()), load, usecase.Git{
		Commit: git.Commit, Branch: git.BranchCommit, Export: git.Export, Update: git.Update,
	}, "test", time.Now)

	for range 2 {
		analysis, err := u.Open(t.Context(), domain.Project{ID: "app", Dir: dir}, func(domain.Progress) {})
		if err != nil {
			t.Fatal(err)
		}

		if names := functionNames(analysis); !slices.Contains(names, "main") || analysis.Commit != "" {
			t.Errorf("Open() = functions %v, commit %q, want main and no commit", names, analysis.Commit)
		}
	}

	return loads
}

func functionNames(analysis *domain.Analysis) []string {
	names := make([]string, 0, len(analysis.Functions))
	for _, f := range analysis.Functions {
		names = append(names, f.Name)
	}

	return names
}

func repositoryState(t *testing.T, dir string) string {
	t.Helper()

	var b strings.Builder

	b.WriteString(
		runGit(t, dir, "--no-optional-locks", "status", "--porcelain=v2", "--branch", "--untracked-files=all"),
	)
	b.WriteString(runGit(t, dir, "rev-parse", "HEAD"))
	b.WriteString(runGit(t, dir, "stash", "list"))
	b.WriteString(runGit(t, dir, "--no-optional-locks", "diff"))

	return b.String()
}

func write(t *testing.T, dir, name, content string) {
	t.Helper()

	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()

	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = dir

	cmd.Env = append(os.Environ(),
		"GIT_CONFIG_GLOBAL="+os.DevNull,
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=atlas", "GIT_AUTHOR_EMAIL=atlas@example.com",
		"GIT_COMMITTER_NAME=atlas", "GIT_COMMITTER_EMAIL=atlas@example.com",
	)

	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}

	return string(out)
}
