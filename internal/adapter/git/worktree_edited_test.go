package git

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// ファイルを調べてから写すまでの間に編集されたら、読み直す。片方だけが新しい、実際にはなかった中身にしない。
func TestWorktreeIsReadAgainWhenEditedWhileCopying(t *testing.T) {
	dir := newRepository(t)
	commitFile(t, dir, "a.go", "package main\n")
	commitFile(t, dir, "b.go", "package main\n")
	writeFile(t, filepath.Join(dir, "a.go"), "package main\n\nvar a = 2\n")

	program, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}

	bin := t.TempDir()
	once := filepath.Join(bin, "once")
	script := `#!/bin/sh
case " $* " in *" update-index "*" --stdin "*)
	if [ ! -f "$ATLAS_TEST_ONCE" ]; then
		touch "$ATLAS_TEST_ONCE"
		printf 'package main\n\nvar b = 3\n' > b.go
		printf 'package main\n\nvar a = 3\n' > a.go
	fi
esac
exec "$ATLAS_TEST_GIT" "$@"
`

	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o700); err != nil { //nolint:gosec // 動かすため
		t.Fatal(err)
	}

	t.Setenv("ATLAS_TEST_GIT", program)
	t.Setenv("ATLAS_TEST_ONCE", once)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	trees := emptyWorktrees(t)
	got := changedPaths(worktreeChanges(t, trees, dir))

	if _, err := os.Stat(once); err != nil {
		t.Fatalf("nothing was edited while copying: %v", err)
	}

	if want := []string{"a.go", "b.go"}; !slices.Equal(got, want) {
		t.Errorf("changed %q, want %q", got, want)
	}

	if left := copies(t, trees); len(left) != 1 {
		t.Errorf("copies %q, want only the last one", left)
	}
}

// git status には、サブモジュールの今のコミットが出ない。
func TestWorktreeFollowsASubmoduleMovedAgain(t *testing.T) {
	t.Parallel()

	for _, isConflicted := range []bool{false, true} {
		dir := newRepository(t)
		gitOutput(t, dir, "-c", "protocol.file.allow=always", "submodule", "--quiet", "add", newRepository(t), "lib")
		commitAll(t, dir)

		lib := filepath.Join(dir, "lib")

		if isConflicted {
			conflictSubmodule(t, dir, lib)
		}

		trees := emptyWorktrees(t)
		// フォルダの時刻は、中のファイルを書き換えても変わらない
		old := time.Now().Add(-time.Hour)

		for _, content := range []string{"package main\n\nvar b = 1\n", "package main\n\nvar c = 1\n"} {
			commitFile(t, lib, "main.go", content)

			if err := os.Chtimes(lib, old, old); err != nil {
				t.Fatal(err)
			}

			want := strings.TrimSpace(gitOutput(t, lib, "rev-parse", "HEAD"))
			if got := lastLineOf(t, trees, dir, "lib"); !strings.Contains(got, want) {
				t.Errorf("conflicted %t: lib is at %q, want %s", isConflicted, got, want)
			}
		}
	}
}

// 保存先をリポジトリの中に置いても、写しが前の写しを取り込んで膨らまない。
func TestWorktreeLeavesOutItsOwnFolder(t *testing.T) {
	t.Parallel()

	dir := newRepository(t)

	root, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}

	writeFile(t, filepath.Join(root, "data", "projects.json"), "{}\n")
	writeFile(t, filepath.Join(root, "data-own.go"), "package main\n")

	trees := NewWorktrees(filepath.Join(root, "data", "tmp"))
	t.Cleanup(trees.Close)

	for range 3 {
		if got := changedPaths(worktreeChanges(t, trees, dir)); !slices.Equal(got, []string{"data-own.go"}) {
			t.Fatalf("changed %q, want only data-own.go", got)
		}
	}

	// 保存先の中にあるリポジトリでは、すべてのファイルが保存先の中にある
	inside := NewWorktrees(filepath.Join(filepath.Dir(root), "tmp"))
	t.Cleanup(inside.Close)

	if got := changedPaths(worktreeChanges(t, inside, dir)); !slices.Contains(got, "data-own.go") {
		t.Errorf("changed %q, want data-own.go", got)
	}
}

// 今の中身を読めなくても、比べたときの中身がないことに変わりはない。
func TestWorktreeGoneCopyIsMovedEvenWhenUnreadable(t *testing.T) {
	t.Parallel()

	dir := newRepository(t)
	trees := emptyWorktrees(t)
	secret := filepath.Join(dir, "secret.go")
	writeFile(t, secret, "package main\n")

	if err := os.Chmod(secret, 0); err != nil {
		t.Fatal(err)
	}

	_, err := trees.Diff(t.Context(), dir, domain.Snapshot{Head: "HEAD", Tree: emptyTree}, "secret.go")
	if !errors.Is(err, domain.ErrWorktreeMoved) {
		t.Errorf("err = %v, want %v", err, domain.ErrWorktreeMoved)
	}
}

// lastLineOf は、今の作業中の中身の、path の差分の最後の行を返す。
func lastLineOf(t *testing.T, trees *Worktrees, dir, path string) string {
	t.Helper()

	taken, err := trees.Take(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}

	diff, err := trees.Diff(t.Context(), dir, taken, path)
	if err != nil {
		t.Fatal(err)
	}

	lines := diff.Hunks[0].Lines

	return textOf(lines[len(lines)-1])
}

// conflictSubmodule は、両側で lib の指すコミットを変えた merge を、衝突で止める。
func conflictSubmodule(t *testing.T, dir, lib string) {
	t.Helper()

	main := strings.TrimSpace(gitOutput(t, dir, "branch", "--show-current"))
	first := strings.TrimSpace(gitOutput(t, lib, "rev-parse", "HEAD"))

	gitOutput(t, dir, "switch", "-q", "-c", "other")
	commitFile(t, lib, "other.go", "package main\n")
	commitAll(t, dir)
	gitOutput(t, dir, "switch", "-q", main)
	gitOutput(t, lib, "checkout", "-q", "--detach", first)
	commitFile(t, lib, "ours.go", "package main\n")
	commitAll(t, dir)

	// 衝突した merge は 1 で終わる
	gitOutput(t, dir, "-c", "alias.stopped=!git merge -q other || test -f .git/MERGE_HEAD", "stopped")

	if status := gitOutput(t, dir, "status", "--porcelain", "lib"); !strings.HasPrefix(status, "UU ") {
		t.Fatalf("status %q, want a conflict", status)
	}
}
