package git

import (
	"cmp"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

func TestUpdateMovesTheWorkingFolderToTheNewCommitOfTheBranch(t *testing.T) {
	t.Parallel()

	for _, branch := range []string{"", "main", "dev"} {
		t.Run("branch "+branch, func(t *testing.T) {
			t.Parallel()

			remote := newRemote(t)
			dir := t.TempDir()

			if err := Clone(t.Context(), fileURL(remote), branch, dir); err != nil {
				t.Fatal(err)
			}

			// 同じ名前のタグがあっても、ブランチとして扱う
			gitOutput(t, remote, "tag", cmp.Or(branch, "main"), "main")

			want := pushCommit(t, remote, cmp.Or(branch, "main"), "new.go")

			if _, err := Update(t.Context(), dir, branch); err != nil {
				t.Fatal(err)
			}

			if _, err := os.Stat(filepath.Join(dir, "new.go")); err != nil {
				t.Errorf("new.go of the new commit: %v", err)
			}

			if got := Commit(t.Context(), dir); got != want {
				t.Errorf("Commit() = %q, want the new commit %q", got, want)
			}
		})
	}
}

func TestUpdateFollowsARewrittenHistory(t *testing.T) {
	t.Parallel()

	remote := newRemote(t)
	dir := t.TempDir()

	if err := Clone(t.Context(), fileURL(remote), "", dir); err != nil {
		t.Fatal(err)
	}

	work := t.TempDir()
	gitOutput(t, work, "clone", "-q", remote, ".")
	gitOutput(t, work, "reset", "-q", "--hard", "HEAD~1")
	writeFile(t, filepath.Join(work, "other.go"), "package main\n")
	gitOutput(t, work, "add", ".")
	gitOutput(t, work, "commit", "-q", "-m", "rewritten")
	gitOutput(t, work, "push", "-q", "--force", "origin", "main")

	if _, err := Update(t.Context(), dir, ""); err != nil {
		t.Fatal(err)
	}

	if want := strings.TrimSpace(gitOutput(t, work, "rev-parse", "HEAD")); Commit(t.Context(), dir) != want {
		t.Errorf("Commit() = %q, want the rewritten commit %q", Commit(t.Context(), dir), want)
	}
}

func TestUpdateRefusesWithReason(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		branch string
		change func(t *testing.T, remote string)
		want   error
	}{
		{"消したブランチ", "dev", func(t *testing.T, remote string) {
			t.Helper()
			gitOutput(t, remote, "branch", "-q", "-D", "dev")
		}, domain.ErrBranchNotFound},
		{"大文字と小文字だけが違う名前に変えたブランチ", "dev", func(t *testing.T, remote string) {
			t.Helper()
			pushCommit(t, remote, "dev", "new.go")
			gitOutput(t, remote, "branch", "-M", "dev", "Dev")
		}, domain.ErrBranchNotFound},
		{"消したリポジトリ", "", func(t *testing.T, remote string) {
			t.Helper()

			if err := os.RemoveAll(remote); err != nil {
				t.Fatal(err)
			}
		}, domain.ErrRepoUnreachable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			remote := newRemote(t)
			dir := t.TempDir()

			if err := Clone(t.Context(), fileURL(remote), tt.branch, dir); err != nil {
				t.Fatal(err)
			}

			tt.change(t, remote)

			if _, err := Update(t.Context(), dir, tt.branch); !errors.Is(err, tt.want) {
				t.Errorf("Update() error = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestUpdateAfterAStoppedUpdate(t *testing.T) {
	t.Parallel()

	remote := newRemote(t)
	dir := t.TempDir()

	if err := Clone(t.Context(), fileURL(remote), "", dir); err != nil {
		t.Fatal(err)
	}

	// 取得と書き出しの途中で止めた git が残すもの
	for _, lock := range []string{
		"index.lock", "packed-refs.lock", "shallow.lock", "FETCH_HEAD.lock",
		"refs/heads/main.lock", "refs/remotes/origin/main.lock",
	} {
		writeFile(t, filepath.Join(dir, ".git", lock), "")
	}

	want := pushCommit(t, remote, "main", "new.go")

	if _, err := Update(t.Context(), dir, ""); err != nil {
		t.Fatal(err)
	}

	if got := Commit(t.Context(), dir); got != want {
		t.Errorf("Commit() = %q, want the new commit %q", got, want)
	}
}

func TestUpdateThatCannotWriteHereIsNotUnreachable(t *testing.T) {
	t.Parallel()

	if os.Geteuid() == 0 {
		t.Skip("root は、読み取り専用のファイルにも書ける")
	}

	dir := t.TempDir()
	if err := Clone(t.Context(), fileURL(newRemote(t)), "", dir); err != nil {
		t.Fatal(err)
	}

	writeFile(t, filepath.Join(dir, ".git", "FETCH_HEAD"), "")

	if err := os.Chmod(filepath.Join(dir, ".git", "FETCH_HEAD"), 0o400); err != nil {
		t.Fatal(err)
	}

	if _, err := Update(t.Context(), dir, ""); !errors.Is(err, domain.ErrFetchFailed) {
		t.Errorf("Update() error = %v, want %v", err, domain.ErrFetchFailed)
	}
}

func TestUpdateOffline(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	if err := Clone(t.Context(), fileURL(newRemote(t)), "", dir); err != nil {
		t.Fatal(err)
	}

	gitOutput(t, dir, "remote", "set-url", "origin", "http://"+closedAddress(t)+"/example.git")

	if _, err := Update(t.Context(), dir, ""); !errors.Is(err, domain.ErrOffline) {
		t.Errorf("Update() error = %v, want %v", err, domain.ErrOffline)
	}
}

func TestUpdateStopsWhenTheContextEnds(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	if err := Clone(t.Context(), fileURL(newRemote(t)), "", dir); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	if _, err := Update(ctx, dir, ""); !errors.Is(err, context.Canceled) {
		t.Errorf("Update() error = %v, want %v", err, context.Canceled)
	}
}

// 大文字と小文字を区別しないファイルシステムでは、取得したリポジトリの RELEASE のフォルダに、Release/current の新しいコミットが書かれる。
// packed-refs には、Release/current の古いコミットが残る。
func TestUpdateUsesTheNewCommitOfABranchInAFolderOfAnotherCase(t *testing.T) {
	t.Parallel()

	for _, current := range []string{"Release/current", "RELEASE/stable"} {
		t.Run(current, func(t *testing.T) {
			t.Parallel()

			// 取得元は、大文字と小文字だけが違う名前を区別して持てるよう、reftable にする
			remote := t.TempDir()
			gitOutput(t, remote, "init", "-q", "--ref-format=reftable", "--initial-branch=Release/current")
			gitOutput(t, remote, "commit", "-q", "--allow-empty", "-m", "first")
			gitOutput(t, remote, "branch", "RELEASE/stable")

			dir := t.TempDir()
			if err := Clone(t.Context(), fileURL(remote), current, dir); err != nil {
				t.Fatal(err)
			}

			gitOutput(t, remote, "switch", "-q", "RELEASE/stable")
			gitOutput(t, remote, "commit", "-q", "--allow-empty", "-m", "stable")

			if _, err := Update(t.Context(), dir, current); err != nil {
				t.Fatal(err)
			}

			gitOutput(t, remote, "switch", "-q", "Release/current")
			writeFile(t, filepath.Join(remote, "new.go"), "package main\n")
			gitOutput(t, remote, "add", ".")
			gitOutput(t, remote, "commit", "-q", "-m", "new")

			want := strings.TrimSpace(gitOutput(t, remote, "rev-parse", "HEAD"))

			got := updatedCommit(t, dir, current, "Release/current")
			if got != want {
				t.Errorf("commit of Release/current = %q, want the new commit %q", got, want)
			}

			// 比べるときは取得しないので、取得したリポジトリの中から読む
			if got, err := BranchTip(t.Context(), dir, "Release/current"); got != want || err != nil {
				t.Errorf("BranchTip() = %q, %v, want the new commit %q", got, err, want)
			}
		})
	}
}

// 大文字と小文字を区別しないファイルシステムでは、取得元の Dev の新しいコミットは、取得したリポジトリの dev のファイルに書かれる。
func TestUpdateDoesNotUseTheCommitOfABranchWhoseNameDiffersOnlyInCase(t *testing.T) {
	t.Parallel()

	for _, current := range []string{"dev", "main"} {
		t.Run(current, func(t *testing.T) {
			t.Parallel()

			remote := t.TempDir()
			gitOutput(t, remote, "init", "-q", "--ref-format=reftable", "--initial-branch=main")
			gitOutput(t, remote, "commit", "-q", "--allow-empty", "-m", "first")
			gitOutput(t, remote, "branch", "dev")
			gitOutput(t, remote, "branch", "Dev")

			want := strings.TrimSpace(gitOutput(t, remote, "rev-parse", "dev"))

			dir := t.TempDir()
			if err := Clone(t.Context(), fileURL(remote), current, dir); err != nil {
				t.Fatal(err)
			}

			gitOutput(t, remote, "switch", "-q", "Dev")
			writeFile(t, filepath.Join(remote, "new.go"), "package main\n")
			gitOutput(t, remote, "add", ".")
			gitOutput(t, remote, "commit", "-q", "-m", "new")

			if got := updatedCommit(t, dir, current, "dev"); got != want {
				t.Errorf("commit of dev = %q, want the commit of dev %q", got, want)
			}
		})
	}
}

// updatedCommit は、今いるブランチが current の dir を、branch で Update した後の、branch のコミットを返す。
func updatedCommit(t *testing.T, dir, current, branch string) string {
	t.Helper()

	commit, err := Update(t.Context(), dir, branch)
	if err != nil {
		t.Fatal(err)
	}

	if current == branch {
		if commit != "" {
			t.Errorf("Update() = %q, want empty for the current branch", commit)
		}

		return Commit(t.Context(), dir)
	}

	return commit
}

// remote の branch に、name のファイルを足したコミットを push し、そのコミットを返す
func pushCommit(t *testing.T, remote, branch, name string) string {
	t.Helper()

	work := t.TempDir()
	gitOutput(t, work, "clone", "-q", "--branch="+branch, remote, ".")
	writeFile(t, filepath.Join(work, name), "package main\n")
	gitOutput(t, work, "add", ".")
	gitOutput(t, work, "commit", "-q", "-m", "new")
	gitOutput(t, work, "push", "-q", "origin", "HEAD:refs/heads/"+branch)

	return strings.TrimSpace(gitOutput(t, work, "rev-parse", "HEAD"))
}
