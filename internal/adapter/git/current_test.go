package git

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

func TestCurrentBranch(t *testing.T) {
	t.Parallel()

	dir := newRepository(t)
	gitOutput(t, dir, "switch", "-q", "-c", "feature/bulk-discount")
	gitOutput(t, dir, "tag", "feature/bulk-discount")

	if got, err := CurrentBranch(t.Context(), dir); err != nil || got != "feature/bulk-discount" {
		t.Errorf("CurrentBranch() = %q, %v, want feature/bulk-discount", got, err)
	}

	gitOutput(t, dir, "switch", "-q", "--detach")

	if got, err := CurrentBranch(t.Context(), dir); !errors.Is(err, domain.ErrDetachedHead) {
		t.Errorf("CurrentBranch() of a detached HEAD = %q, %v, want %v", got, err, domain.ErrDetachedHead)
	}
}

// git は、ASCII でない空白で終わる名前を許す。落とすと、別のブランチになる
func TestBranchNamesKeepTheirLastSpace(t *testing.T) {
	t.Parallel()

	const name = "release\u00a0"

	dir := newRepository(t)
	gitOutput(t, dir, "switch", "-q", "-c", name)
	gitOutput(t, dir, "update-ref", "refs/remotes/origin/"+name, "HEAD")
	gitOutput(t, dir, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/"+name)

	if got, err := CurrentBranch(t.Context(), dir); err != nil || got != name {
		t.Errorf("CurrentBranch() = %q, %v, want %q", got, err, name)
	}

	if got, err := DefaultBranch(t.Context(), dir); err != nil || got != name {
		t.Errorf("DefaultBranch() = %q, %v, want %q", got, err, name)
	}
}

func TestCurrentBranchOutsideGit(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(dir))

	if got, err := CurrentBranch(t.Context(), dir); !errors.Is(err, domain.ErrNotRepository) {
		t.Errorf("CurrentBranch() = %q, %v, want %v", got, err, domain.ErrNotRepository)
	}

	t.Setenv("PATH", t.TempDir())

	if got, err := CurrentBranch(t.Context(), dir); !errors.Is(err, domain.ErrNoGit) {
		t.Errorf("CurrentBranch() without git = %q, %v, want %v", got, err, domain.ErrNoGit)
	}
}

func TestDefaultBranch(t *testing.T) {
	t.Parallel()

	// 初めのブランチの名前を変えて、main も master もないリポジトリから始める
	for name, tc := range map[string]struct {
		build func(t *testing.T, dir string)
		want  string
	}{
		"HEAD of origin": {func(t *testing.T, dir string) {
			t.Helper()
			gitOutput(t, dir, "branch", "main")
			gitOutput(t, dir, "update-ref", "refs/remotes/origin/team/develop", "HEAD")
			gitOutput(t, dir, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/team/develop")
		}, "team/develop"},
		"HEAD of origin is gone": {func(t *testing.T, dir string) {
			t.Helper()
			gitOutput(t, dir, "branch", "main")
			gitOutput(t, dir, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/old")
		}, "main"},
		"main only in origin": {func(t *testing.T, dir string) {
			t.Helper()
			gitOutput(t, dir, "branch", "master")
			gitOutput(t, dir, "update-ref", "refs/remotes/origin/main", "HEAD")
		}, "main"},
		"local master": {func(t *testing.T, dir string) {
			t.Helper()
			gitOutput(t, dir, "branch", "master")
		}, "master"},
		"another remote is not used": {func(t *testing.T, dir string) {
			t.Helper()
			gitOutput(t, dir, "update-ref", "refs/remotes/upstream/main", "HEAD")
			gitOutput(t, dir, "symbolic-ref", "refs/remotes/upstream/HEAD", "refs/remotes/upstream/main")
		}, ""},
		"nothing to find": {func(t *testing.T, _ string) { t.Helper() }, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			dir := newRepository(t)
			gitOutput(t, dir, "branch", "-m", "work")
			tc.build(t, dir)

			got, err := DefaultBranch(t.Context(), dir)
			if got != tc.want || (tc.want == "") != errors.Is(err, domain.ErrNoDefaultBranch) {
				t.Errorf("DefaultBranch() = %q, %v, want %q", got, err, tc.want)
			}
		})
	}
}

func TestUncommitted(t *testing.T) {
	t.Parallel()

	for name, change := range map[string]func(t *testing.T, dir string){
		"changed": func(t *testing.T, dir string) {
			t.Helper()
			writeFile(t, filepath.Join(dir, "main.go"), "package changed\n")
		},
		"staged": func(t *testing.T, dir string) {
			t.Helper()
			writeFile(t, filepath.Join(dir, "staged.go"), "package main\n")
			gitOutput(t, dir, "add", ".")
		},
		"new": func(t *testing.T, dir string) {
			t.Helper()
			writeFile(t, filepath.Join(dir, "new.go"), "package main\n")
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			dir := newRepository(t)
			if got, err := Uncommitted(t.Context(), dir); err != nil || got {
				t.Errorf("Uncommitted() of a clean repository = %v, %v, want false", got, err)
			}

			change(t, dir)

			before := gitFiles(t, dir)
			if got, err := Uncommitted(t.Context(), dir); err != nil || !got {
				t.Errorf("Uncommitted() = %v, %v, want true", got, err)
			}

			if after := gitFiles(t, dir); after != before {
				t.Errorf("the repository changed\nbefore:\n%s\nafter:\n%s", before, after)
			}
		})
	}
}

// まだコミットのないブランチを、同じ名前の origin のブランチと取り違えない
func TestCurrentTipIsOnlyOfTheLocalBranch(t *testing.T) {
	t.Parallel()

	dir := newRepository(t)
	gitOutput(t, dir, "branch", "work")
	gitOutput(t, dir, "update-ref", "refs/remotes/origin/new", "HEAD")

	want := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD"))
	if got, err := CurrentTip(t.Context(), dir, "work"); err != nil || got != want {
		t.Errorf("CurrentTip() = %q, %v, want %q", got, err, want)
	}

	if got, err := CurrentTip(t.Context(), dir, "new"); !errors.Is(err, domain.ErrBranchNotFound) {
		t.Errorf("CurrentTip() of a branch without a commit = %q, %v, want %v", got, err, domain.ErrBranchNotFound)
	}
}
