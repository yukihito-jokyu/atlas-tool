package main

import (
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
