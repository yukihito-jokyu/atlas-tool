package git

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// DIF-02。すべてを git add してコミットしたときと、同じファイルと行が出る。今のブランチにコミットしてあるものは入らない。
func TestWorktreeChangesAreEverythingNotCommitted(t *testing.T) {
	t.Parallel()

	dir := newRepository(t)
	for _, name := range []string{"edited", "staged", "partly", "gone", "gone-staged", "old", "kept", "run"} {
		writeFile(
			t,
			filepath.Join(dir, name+".go"),
			"package main\n\nvar "+name[:1]+" = 1\n"+strings.Repeat("//"+name+"\n", 9),
		)
	}

	writeFile(t, filepath.Join(dir, "swap"), "a file\n")
	commitAll(t, dir)
	commitFile(t, dir, "committed.go", "package main\n")

	writeFile(t, filepath.Join(dir, "edited.go"), "package main\n")
	writeFile(t, filepath.Join(dir, "staged.go"), "package main\n\nvar s = 2\n")
	writeFile(t, filepath.Join(dir, "partly.go"), "package main\n\nvar p = 2\n")
	writeFile(t, filepath.Join(dir, "new-staged.go"), "package main\n")
	gitOutput(t, dir, "add", "staged.go", "partly.go", "new-staged.go")
	writeFile(t, filepath.Join(dir, "partly.go"), "package main\n\nvar p = 2\n\nvar q = 3\n")
	gitOutput(t, dir, "rm", "-q", "gone-staged.go")
	gitOutput(t, dir, "rm", "-q", "--cached", "kept.go")
	writeFile(t, filepath.Join(dir, "intent.go"), "package main\n")
	gitOutput(t, dir, "add", "-N", "intent.go")
	writeFile(t, dir+"/日本 語\"\n.go", "package main\n")
	writeFile(t, filepath.Join(dir, "-dash.go"), "package main\n")
	writeFile(t, filepath.Join(dir, "deep", "new.log"), "ignored\n")

	for _, err := range []error{
		os.Remove(filepath.Join(dir, "gone.go")),
		os.Rename(filepath.Join(dir, "old.go"), filepath.Join(dir, "moved.go")),
		os.Chmod(filepath.Join(dir, "run.go"), 0o700),
		os.Symlink("main.go", filepath.Join(dir, "link")),
		os.Remove(filepath.Join(dir, "swap")),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}

	writeFile(t, filepath.Join(dir, "swap", "inner.go"), "package swap\n")

	checkWorktree(t, dir)

	got := changedPaths(worktreeChanges(t, emptyWorktrees(t), dir))
	want := []string{
		"-dash.go",
		"edited.go",
		"gone-staged.go",
		"gone.go",
		"intent.go",
		"link",
		"moved.go",
		"new-staged.go",
		"partly.go",
		"run.go",
		"staged.go",
		"swap",
		"swap/inner.go",
		"日本 語\"\n.go",
	}

	slices.Sort(got)

	if !slices.Equal(got, want) {
		t.Errorf("changed %q, want %q", got, want)
	}
}

// 乱数で、書き換え、移動、削除、git add を混ぜても、git add -A してコミットしたときと同じになる。
func TestWorktreeChangesMatchACommitOfEverything(t *testing.T) {
	t.Parallel()

	for seed := range uint64(12) {
		t.Run(strconv.FormatUint(seed, 10), func(t *testing.T) {
			t.Parallel()

			random := rand.New(rand.NewPCG(seed, 90)) //nolint:gosec // 同じ順に作り直せる乱数が要る
			dir := randomChanges(t, random)

			for range 3 {
				editSomeFiles(t, random, dir)
			}

			checkWorktree(t, dir)
		})
	}
}

// 完了の条件の 3 つ目。外のプログラムも動かさない。中身の同じファイルを触った後や、前のコミットの中身に戻した後も、
// git が .git の中の同じ中身のものの時刻を書き換えないようにする。
func TestWorktreeLeavesTheRepositoryAsItIs(t *testing.T) {
	dir := newRepository(t)
	writeFile(t, filepath.Join(dir, "big.bin"), "pointer\n")
	writeFile(t, filepath.Join(dir, ".gitattributes"), "*.bin filter=drv\n*.go filter=a=b\n")
	commitAll(t, dir)
	commitFile(t, dir, "main.go", "package main\n\nvar packed = 1\n")
	gitOutput(t, dir, "gc", "-q")
	commitFile(t, dir, "loose.go", "package main\n")
	commitFile(t, dir, "loose.go", "package main\n\nvar loose = 1\n")

	home, ran := hostileHome(t, dir)

	// 前のコミットと同じ中身に戻したもの、中身を変えずに触ったもの、足したもの、フィルターのあるもの
	writeFile(t, filepath.Join(dir, "main.go"), "package main\n")
	writeFile(t, filepath.Join(dir, "loose.go"), "package main\n")
	writeFile(t, filepath.Join(dir, "sub", "sub.go"), "package sub\n")
	writeFile(t, filepath.Join(dir, "new.go"), "package main\n")
	writeFile(t, filepath.Join(dir, "big.bin"), "content\n")

	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	// atlas を起動した環境の索引や置き場所は、使わない
	t.Setenv("GIT_INDEX_FILE", filepath.Join(home, "index"))
	t.Setenv("GIT_OBJECT_DIRECTORY", home)

	before := everything(t, dir)
	trees := emptyWorktrees(t)
	got := changedPaths(worktreeChanges(t, trees, dir))
	taken, takeErr := trees.Take(t.Context(), dir)
	_, diffErr := trees.Diff(t.Context(), dir, taken, "new.go")
	_, exportErr := trees.Export(t.Context(), dir, taken.Tree, t.TempDir())

	if err := errors.Join(takeErr, diffErr, exportErr); err != nil {
		t.Fatal(err)
	}

	if want := []string{"big.bin", "loose.go", "main.go", "new.go"}; !slices.Equal(got, want) {
		t.Errorf("changed %q, want %q", got, want)
	}

	if after := everything(t, dir); after != before {
		t.Errorf("the repository changed\nbefore:\n%s\nafter:\n%s", before, after)
	}

	if log, err := os.ReadFile(ran); err == nil {
		t.Errorf("ran a program of the settings:\n%s", log)
	}
}

// 索引より後に触っただけのファイルと、改行の変換で中身が違って見えるファイルを、変更としない。変えたファイルでは、変えた行だけを出す。
func TestWorktreeKeepsLineEndingsLikeGitAdd(t *testing.T) {
	t.Parallel()

	for _, config := range []string{"true", "input", "false"} {
		dir := newRepository(t)
		gitOutput(t, dir, "config", "core.autocrlf", "false")
		writeFile(t, filepath.Join(dir, ".gitattributes"), "*.txt text\n*.auto text=auto\n")

		for _, name := range []string{"lf.go", "lf.txt", "lf.auto"} {
			writeFile(t, filepath.Join(dir, name), "one\ntwo\nthree\n")
		}

		writeFile(t, filepath.Join(dir, "crlf.go"), "one\r\ntwo\r\nthree\r\n")
		writeFile(t, filepath.Join(dir, "touched.go"), "one\r\ntwo\r\n")
		commitAll(t, dir)
		gitOutput(t, dir, "config", "core.autocrlf", config)

		writeFile(t, filepath.Join(dir, "lf.txt"), "one\r\nTWO\r\nthree\r\n")
		writeFile(t, filepath.Join(dir, "lf.auto"), "one\r\nTWO\r\nthree\r\n")
		writeFile(t, filepath.Join(dir, "lf.go"), "one\r\nTWO\r\nthree\r\n")
		writeFile(t, filepath.Join(dir, "crlf.go"), "one\r\nTWO\r\nthree\r\n")
		writeFile(t, filepath.Join(dir, "touched.go"), "one\r\ntwo\r\n")

		later := time.Now().Add(time.Hour)
		if err := os.Chtimes(filepath.Join(dir, "touched.go"), later, later); err != nil {
			t.Fatal(err)
		}

		for _, file := range worktreeChanges(t, emptyWorktrees(t), dir).Files {
			whole := config == "false" && file.Path == "lf.go"
			if file.Path == "touched.go" || (file.Added != 1 && !whole) {
				t.Errorf("autocrlf=%s: changed %+v, want only the second line", config, file)
			}
		}

		checkWorktree(t, dir)
	}
}

// ブランチにいないとき、衝突しているとき、リポジトリの中のフォルダ、ほかの worktree、途中までの clone でも確かめられる。
func TestWorktreeOfUnusualRepositories(t *testing.T) {
	t.Parallel()

	clone := func(t *testing.T, args ...string) string {
		t.Helper()

		remote := newRepository(t)
		gitOutput(t, remote, "config", "uploadpack.allowFilter", "true")
		commitFile(t, remote, "later/later.go", "package later\n")

		dir := filepath.Join(t.TempDir(), "clone")
		gitOutput(t, t.TempDir(), slices.Concat([]string{"clone", "-q"}, args, []string{fileURL(remote), dir})...)

		return dir
	}

	for name, tc := range map[string]struct {
		build func(t *testing.T) string
		want  []string
	}{
		"detached": {func(t *testing.T) string {
			t.Helper()

			dir := newRepository(t)
			gitOutput(t, dir, "switch", "-q", "--detach")

			return dir
		}, nil},
		"conflict": {func(t *testing.T) string {
			t.Helper()

			dir := newRepository(t)
			gitOutput(t, dir, "switch", "-q", "-c", "other")
			commitFile(t, dir, "main.go", "package main\n\nvar theirs = 1\n")
			gitOutput(t, dir, "switch", "-q", "-")
			commitFile(t, dir, "main.go", "package main\n\nvar ours = 1\n")

			// 衝突すると、merge は失敗で終わる
			gitOutput(t, dir, "-c", "alias.conflict=!git merge -q other || test -f .git/MERGE_HEAD", "conflict")

			return dir
		}, []string{"main.go"}},
		"sparse checkout": {func(t *testing.T) string {
			t.Helper()

			dir := newRepository(t)
			commitFile(t, dir, "later/later.go", "package later\n")
			gitOutput(t, dir, "sparse-checkout", "set", "--sparse-index", "later")

			return dir
		}, nil},
		"shallow clone": {func(t *testing.T) string {
			t.Helper()

			return clone(t, "--depth=1")
		}, nil},
		"partial clone": {func(t *testing.T) string {
			t.Helper()

			return clone(t, "--filter=blob:none")
		}, nil},
		"linked worktree": {func(t *testing.T) string {
			t.Helper()

			dir := filepath.Join(t.TempDir(), "linked")
			gitOutput(t, newRepository(t), "worktree", "add", "-q", dir)

			return dir
		}, nil},
		"split index": {func(t *testing.T) string {
			t.Helper()

			dir := newRepository(t)
			gitOutput(t, dir, "update-index", "--split-index")

			return dir
		}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			dir := tc.build(t)
			writeFile(t, filepath.Join(dir, "new.go"), "package main\n")

			before := everything(t, dir)
			trees := emptyWorktrees(t)
			got := changedPaths(worktreeChanges(t, trees, dir))

			taken, err := trees.Take(t.Context(), dir)
			if err != nil {
				t.Fatal(err)
			}

			if _, err = trees.Diff(t.Context(), dir, taken, "new.go"); err != nil {
				t.Error(err)
			}

			if after := everything(t, dir); after != before {
				t.Errorf("the repository changed\nbefore:\n%s\nafter:\n%s", before, after)
			}

			if want := slices.Concat(tc.want, []string{"new.go"}); !slices.Equal(got, want) {
				t.Errorf("changed %q, want %q", got, want)
			}
		})
	}
}

// PR と同じく、リポジトリ全体の変更を、プロジェクトのフォルダから数えたパスで返す。書き出すと、作業中の中身になる。
func TestWorktreeOfAFolderInsideTheRepository(t *testing.T) {
	t.Parallel()

	dir := newRepository(t)
	writeFile(t, filepath.Join(dir, "main.go"), "package main\n\nvar a = 1\n")
	writeFile(t, filepath.Join(dir, "sub", "new.go"), "package sub\n")

	trees, project := emptyWorktrees(t), filepath.Join(dir, "sub")
	if got, want := changedPaths(worktreeChanges(t, trees, project)), []string{"../main.go", "new.go"}; !slices.Equal(
		got, want,
	) {
		t.Errorf("changed %q, want %q", got, want)
	}

	taken, err := trees.Take(t.Context(), project)
	if err != nil {
		t.Fatal(err)
	}

	into, err := trees.Export(t.Context(), project, taken.Tree, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	for path, want := range map[string]string{"new.go": "package sub\n", "../main.go": "package main\n\nvar a = 1\n"} {
		if got := readText(t, filepath.Join(into, path)); got != want {
			t.Errorf("exported %s = %q, want %q", path, got, want)
		}
	}
}

// サブモジュールは、指すコミットを変えたときだけ出す。中の変更と、中にあるほかのリポジトリは、git add しても入らない。
func TestWorktreeOfSubmodules(t *testing.T) {
	t.Parallel()

	dir := newRepository(t)
	for _, name := range []string{"moved", "edited"} {
		gitOutput(t, dir, "-c", "protocol.file.allow=always", "submodule", "--quiet", "add", newRepository(t), name)
	}

	commitAll(t, dir)
	commitFile(t, filepath.Join(dir, "moved"), "later.go", "package main\n")
	writeFile(t, filepath.Join(dir, "edited", "main.go"), "package main\n\nvar a = 1\n")
	gitOutput(t, dir, "init", "-q", "nested")
	writeFile(t, filepath.Join(dir, "nested", "nested.go"), "package nested\n")

	// サブモジュールの中の設定のコマンドも、動かさない。中身を変えずに触ったファイルを調べると、フィルターが動く
	ran := filepath.Join(t.TempDir(), "ran")
	gitOutput(t, filepath.Join(dir, "edited"), "config", "filter.inner.clean", "echo > '"+ran+"'; cat")
	writeFile(t, filepath.Join(dir, "edited", ".gitattributes"), "*.go filter=inner\n")
	writeFile(
		t,
		filepath.Join(dir, "edited", "sub", "sub.go"),
		readText(t, filepath.Join(dir, "edited", "sub", "sub.go")),
	)

	want := []domain.ChangedFile{
		{Path: "moved", Status: domain.ChangeModified, Submodule: true, Added: 1, Deleted: 1},
	}
	if got := worktreeChanges(t, emptyWorktrees(t), dir).Files; !reflect.DeepEqual(got, want) {
		t.Errorf("changed %+v, want %+v", got, want)
	}

	if _, err := os.Stat(ran); err == nil {
		t.Error("ran a program of the settings of a submodule")
	}
}

// コミットがなければ比べられない。読めないファイルがあれば、変更から黙って落とさない。
func TestWorktreeThatCannotBeRead(t *testing.T) {
	t.Parallel()

	empty := t.TempDir()
	gitOutput(t, empty, "init", "-q")

	if _, err := emptyWorktrees(t).Take(t.Context(), empty); !errors.Is(err, domain.ErrBranchNotFound) {
		t.Errorf("Take() without a commit = %v, want %v", err, domain.ErrBranchNotFound)
	}

	dir := newRepository(t)
	writeFile(t, filepath.Join(dir, "secret.go"), "package main\n")

	if err := os.Chmod(filepath.Join(dir, "secret.go"), 0); err != nil {
		t.Fatal(err)
	}

	trees := emptyWorktrees(t)
	if _, err := trees.Take(t.Context(), dir); !errors.Is(err, domain.ErrWorktreeUnreadable) {
		t.Errorf("Take() with an unreadable file = %v, want %v", err, domain.ErrWorktreeUnreadable)
	}

	if left := copies(t, trees); len(left) != 0 {
		t.Errorf("left %q after a failure, want none", left)
	}
}

// 結果を出した後でフォルダが変わっても、前の中身の差分を返す。写しが消えていれば、違う中身の差分でなく、変わったことを返す。
func TestWorktreeDiffIsOfTheContentsTaken(t *testing.T) {
	t.Parallel()

	dir, trees := newRepository(t), emptyWorktrees(t)
	path := filepath.Join(dir, "main.go")

	take := func(content string) domain.Snapshot {
		writeFile(t, path, content)

		taken, err := trees.Take(t.Context(), dir)
		if err != nil {
			t.Fatal(err)
		}

		return taken
	}

	first := take("package main\n\nvar a = 1\n")
	want, err := trees.Diff(t.Context(), dir, first, "main.go")

	if err != nil || len(want.Hunks) != 1 {
		t.Fatalf("Diff() = %+v, %v, want 1 hunk", want, err)
	}

	take("package main\n\nvar b = 1\n")

	if got, err := trees.Diff(t.Context(), dir, first, "main.go"); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Diff() after an edit = %+v, %v, want %+v", got, err, want)
	}

	last := take("package main\n\nvar c = 1\n")

	if len(copies(t, trees)) != keptSnapshots {
		t.Errorf("kept %q, want %d", copies(t, trees), keptSnapshots)
	}

	if _, err := trees.Diff(t.Context(), dir, first, "main.go"); !errors.Is(err, domain.ErrWorktreeMoved) {
		t.Errorf("Diff() of contents removed = %v, want %v", err, domain.ErrWorktreeMoved)
	}

	// atlas を起動し直しても、中身が同じなら読める
	restarted := emptyWorktrees(t)
	if _, err := restarted.Diff(t.Context(), dir, last, "main.go"); err != nil {
		t.Errorf("Diff() after a restart = %v", err)
	}

	if _, err := restarted.Export(t.Context(), dir, first.Tree, t.TempDir()); !errors.Is(err, domain.ErrWorktreeMoved) {
		t.Errorf("Export() of contents removed = %v, want %v", err, domain.ErrWorktreeMoved)
	}

	trees.Forget(dir)

	restarted.Close()

	if left := append(copies(t, trees), copies(t, restarted)...); len(left) != 0 {
		t.Errorf("left %q, want none", left)
	}
}

// メニューの数を何度読んでも、比べた中身は消えず、写しもたまらない。数えた中身を選んで比べるときは、写し直さずに使う。
func TestWorktreeCountingKeepsTheContentsTaken(t *testing.T) {
	t.Parallel()

	dir, trees := newRepository(t), emptyWorktrees(t)
	writeOldFile(t, filepath.Join(dir, "first.go"))

	first, err := trees.Take(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}

	for i := range 4 {
		writeOldFile(t, filepath.Join(dir, strconv.Itoa(i)+".go"))

		if got, err := trees.ChangesNow(t.Context(), dir); err != nil || len(got.Files) != i+2 {
			t.Errorf("ChangesNow() = %+v, %v, want %d files", got, err, i+2)
		}

		// 消えた中身を読もうとしても、比べた中身は消えない
		gone := domain.Snapshot{Head: first.Head, Tree: emptyTree}
		if _, err := trees.Changes(t.Context(), dir, gone); !errors.Is(err, domain.ErrWorktreeMoved) {
			t.Errorf("Changes() of contents that are gone = %v, want %v", err, domain.ErrWorktreeMoved)
		}

		if got, err := trees.Changes(t.Context(), dir, first); err != nil || len(got.Files) != 1 {
			t.Errorf("Changes() after counting = %+v, %v, want the file taken", got, err)
		}
	}

	counted := copies(t, trees)
	if len(counted) != 2 {
		t.Errorf("kept %q, want the contents taken and the last counted", counted)
	}

	if _, err := trees.Take(t.Context(), dir); err != nil || !slices.Equal(copies(t, trees), counted) {
		t.Errorf("Take() of the contents counted = %v, kept %q, want %q", err, copies(t, trees), counted)
	}

	trees.Forget(dir)

	if left := copies(t, trees); len(left) != 0 {
		t.Errorf("left %q, want none", left)
	}
}

// 1 秒ごとに聞き直されても、変わっていなければ、ファイルを写し直さない。保存したばかりのファイルは、同じ時刻でまた変わりうるので、写し直す。
func TestWorktreeIsCopiedAgainOnlyWhenItChanges(t *testing.T) {
	t.Parallel()

	dir, trees := newRepository(t), emptyWorktrees(t)
	path := filepath.Join(dir, "new.go")

	take := func(content string, at time.Time) domain.Snapshot {
		writeFile(t, path, content)

		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}

		taken, err := trees.Take(t.Context(), dir)
		if err != nil {
			t.Fatal(err)
		}

		return taken
	}

	old := time.Now().Add(-time.Hour)
	first := take("package a\n", old)

	// 大きさも時刻も同じなので、前の写しを使う。写し直していれば、違う中身になる
	if again := take("package b\n", old); again != first {
		t.Errorf("Take() = %+v, want the copy taken before %+v", again, first)
	}

	now := time.Now()
	if third, fourth := take("package c\n", now), take("package d\n", now); third == fourth {
		t.Errorf("Take() = %+v after a change within the same time, want another", fourth)
	}
}

// 起動し直した後に、見ている結果と同じ中身を先に数えても、その後に編集して数えたときに、結果の写しを消さない。
func TestWorktreeCountedContentsAreKeptOnceRead(t *testing.T) {
	t.Parallel()

	dir := newRepository(t)
	writeOldFile(t, filepath.Join(dir, "first.go"))

	first, err := emptyWorktrees(t).Take(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}

	restarted := emptyWorktrees(t)

	for _, next := range []string{"second.go", "third.go"} {
		if _, err := restarted.ChangesNow(t.Context(), dir); err != nil {
			t.Fatal(err)
		}

		if _, err := restarted.Changes(t.Context(), dir, first); err != nil {
			t.Errorf("Changes() before adding %s = %v, want the contents taken", next, err)
		}

		writeOldFile(t, filepath.Join(dir, next))
	}
}

// writeOldFile は、写し直さずに済む、変えてから時間のたったファイルを作る。
func writeOldFile(t *testing.T, path string) {
	t.Helper()

	writeFile(t, path, "package main\n")

	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
}

func emptyWorktrees(t *testing.T) *Worktrees {
	t.Helper()

	// 環境変数で区切りに使う文字が、保存先のパスにあっても動く
	return NewWorktrees(t.TempDir() + `/a:b "c"/tmp`)
}

func copies(t *testing.T, trees *Worktrees) []string {
	t.Helper()

	found, err := os.ReadDir(trees.temp)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}

	var names []string
	for _, entry := range found {
		names = append(names, entry.Name())
	}

	return names
}

func worktreeChanges(t *testing.T, trees *Worktrees, dir string) domain.Changes {
	t.Helper()

	taken, err := trees.Take(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}

	changes, err := trees.Changes(t.Context(), dir, taken)
	if err != nil {
		t.Fatal(err)
	}

	return changes
}

// checkWorktree は、dir の変更を、dir の写しですべてをコミットしたときの変更と比べる。
func checkWorktree(t *testing.T, dir string) {
	t.Helper()

	before := everything(t, dir)
	got := worktreeChanges(t, emptyWorktrees(t), dir).Files

	if after := everything(t, dir); after != before {
		t.Errorf("the repository changed\nbefore:\n%s\nafter:\n%s", before, after)
	}

	copied := filepath.Join(t.TempDir(), "copy")
	if err := os.CopyFS(copied, os.DirFS(dir)); err != nil {
		t.Fatal(err)
	}

	gitOutput(t, copied, "branch", "before")
	gitOutput(t, copied, "add", "-A")
	gitOutput(t, copied, "commit", "-q", "--allow-empty", "-m", "everything")
	gitOutput(t, copied, "branch", "after")
	compareFiles(t, got, changesBetween(t, copied, "before", "after").Files)
}

// everything は、dir の .git も含む、すべてのファイルとフォルダの種類、時刻、中身を並べる。
func everything(t *testing.T, dir string) string {
	t.Helper()

	var b strings.Builder

	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		info, err := d.Info()
		if err != nil {
			return fmt.Errorf("stat: %w", err)
		}

		content := ""
		if d.Type().IsRegular() {
			content = readText(t, path)
		}

		fmt.Fprintf(&b, "%s %v %v %x\n", path, info.Mode(), info.ModTime(), sha256.Sum256([]byte(content)))

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	return b.String()
}

func editSomeFiles(t *testing.T, random *rand.Rand, dir string) {
	t.Helper()

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}

	for _, e := range entries {
		path := filepath.Join(dir, e.Name())
		if e.IsDir() {
			continue
		}

		switch random.IntN(7) {
		case 0:
			err = os.Remove(path)
		case 1:
			err = os.Rename(path, path+".go")
		case 2:
			gitOutput(t, dir, "add", "-A")
		case 3, 4:
			writeFile(t, path, editText(random, readText(t, path)))
		}

		if err != nil {
			t.Fatal(err)
		}
	}
}

// hostileHome は、git が動かしうる外のプログラムを、dir のフックと、返すフォルダの設定に書く。動いたら、返すファイルに書かれる。
func hostileHome(t *testing.T, dir string) (string, string) {
	t.Helper()

	ran := filepath.Join(t.TempDir(), "ran")
	program := filepath.Join(t.TempDir(), "program")
	writeFile(t, program, "#!/bin/sh\necho \"$0 $*\" >> '"+ran+"'\ncat\n")

	hooks := filepath.Join(dir, ".git", "hooks")
	if err := errors.Join(os.Chmod(program, 0o700), os.RemoveAll(hooks), os.Mkdir(hooks, 0o700)); err != nil {
		t.Fatal(err)
	}

	for _, hook := range []string{"post-index-change", "pre-commit", "reference-transaction"} {
		if err := os.Symlink(program, filepath.Join(hooks, hook)); err != nil {
			t.Fatal(err)
		}
	}

	home := t.TempDir()
	config := hostileConfig(program, filepath.Join(home, "order")) + fmt.Sprintf(`	safecrlf = true
	splitIndex = true
	untrackedCache = true
[filter "a=b"]
	process = %[1]s
	required = true
[status]
	showUntrackedFiles = no
	relativePaths = true
	short = true
[index]
	threads = 1
`, program)
	writeFile(t, filepath.Join(home, ".gitconfig"), config)
	writeFile(t, filepath.Join(home, "order"), "new2.go\n*.txt\n")
	writeFile(t, filepath.Join(home, "attributes"), "*.go diff=drv\n")

	return home, ran
}
