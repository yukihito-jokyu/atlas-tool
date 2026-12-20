package git

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// DIF-03。比べる先がどう進んでも、GitHub の PR と同じ A...B の範囲になる。
func TestBranchChangesAreTheRangeOfAPullRequest(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		build func(t *testing.T, dir string)
		want  []string
	}{
		"base moved on": {func(t *testing.T, dir string) {
			t.Helper()
			commitFile(t, dir, "work.go", "package main\n")
			gitOutput(t, dir, "switch", "-q", "base")
			commitFile(t, dir, "later.go", "package main\n")
		}, []string{"work.go"}},
		"base merged into the branch": {func(t *testing.T, dir string) {
			t.Helper()
			commitFile(t, dir, "work.go", "package main\n")
			gitOutput(t, dir, "switch", "-q", "base")
			commitFile(t, dir, "later.go", "package main\n")
			gitOutput(t, dir, "switch", "-q", "work")
			gitOutput(t, dir, "merge", "-q", "--no-edit", "base")
			gitOutput(t, dir, "switch", "-q", "base")
			commitFile(t, dir, "latest.go", "package main\n")
		}, []string{"work.go"}},
		"same commit": {func(t *testing.T, _ string) { t.Helper() }, nil},
		"branch behind the base": {func(t *testing.T, dir string) {
			t.Helper()
			gitOutput(t, dir, "switch", "-q", "base")
			commitFile(t, dir, "later.go", "package main\n")
		}, nil},
		"several common ancestors": {func(t *testing.T, dir string) {
			t.Helper()
			commitFile(t, dir, "work.go", "package main\n")
			gitOutput(t, dir, "branch", "oldwork")
			gitOutput(t, dir, "switch", "-q", "base")
			commitFile(t, dir, "later.go", "package main\n")
			gitOutput(t, dir, "branch", "oldbase")
			gitOutput(t, dir, "merge", "-q", "--no-edit", "oldwork")
			gitOutput(t, dir, "switch", "-q", "work")
			gitOutput(t, dir, "merge", "-q", "--no-edit", "oldbase")
			commitFile(t, dir, "last.go", "package main\n")
		}, nil},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			dir := newRepository(t)
			gitOutput(t, dir, "branch", "base")
			gitOutput(t, dir, "switch", "-q", "-c", "work")
			c.build(t, dir)

			got := changesBetween(t, dir, "base", "work")

			want := c.want
			if name == "several common ancestors" {
				// どの祖先から比べるかは git が選ぶ
				want = strings.Fields(gitOutput(t, dir, "diff", "--name-only", "base...work"))
			}

			if paths := changedPaths(got); !slices.Equal(paths, want) {
				t.Errorf("changed files = %q, want %q", paths, want)
			}

			bases := strings.Fields(gitOutput(t, dir, "merge-base", "--all", "base", "work"))
			if tip := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "work")); !slices.Contains(bases, got.From) ||
				got.To != tip {
				t.Errorf("From, To = %s, %s, want one of %s and %s", got.From, got.To, bases, tip)
			}
		})
	}
}

func TestBranchChangesTellHowEachFileChanged(t *testing.T) {
	t.Parallel()

	const long = "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n"

	dir := newRepository(t)
	for name, content := range map[string]string{
		"deleted.go": "a\nb\n", "link.go": "a\nb\n", "bin.dat": "\x00a", "moved.go": long, "same.txt": long + "same\n",
		"mode.go": "a\n", "Case.go": long + "case\n", "lines.go": long, "note.txt": "a\n", "text.txt": long + "text\n",
		"code.go": long + "code\n", "blob.go": "\x00a\n", "blob.dat": "\x00b\n",
		"photo.dat": "\x00photo",
	} {
		writeFile(t, filepath.Join(dir, name), content)
	}

	commitAll(t, dir)
	gitOutput(t, dir, "branch", "base")
	gitOutput(t, dir, "switch", "-q", "-c", "work")

	gitOutput(t, dir, "rm", "-q", "deleted.go", "link.go", "blob.go", "blob.dat", "code.go")
	gitOutput(t, dir, "mv", "moved.go", "sub/moved.go")
	gitOutput(t, dir, "mv", "same.txt", "renamed.txt")
	gitOutput(t, dir, "mv", "Case.go", "case.go")
	gitOutput(t, dir, "mv", "text.txt", "text.go")
	gitOutput(t, dir, "mv", "photo.dat", "picture.dat")

	for name, content := range map[string]string{
		"added.go": "x\ny", "empty.go": "", "bin.dat": "\x00b", "sub/moved.go": long + "11\n", "note.txt": "b\nc\n",
		"lines.go": "0\n1\n2\nthree\n4\n5\n6\n7\n10\r\n", "-dash.go": "-x\n",
		"code.txt": long + "text\nmore\n",
		// git の出す文の見出しと同じ形の行
		"patch.go": "@@ -1 +1 @@\ndiff --git a/x b/x\n\\ No newline at end of file\nBinary files a/x and b/x differ\n",
		"wide.go":  strings.Repeat("あ", 100_000) + "\nend\n",
	} {
		writeFile(t, filepath.Join(dir, name), content)
	}

	for _, name := range []string{"link.go", "blob.go", "blob.dat"} {
		if err := os.Symlink("main.go", filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}

	gitOutput(t, dir, "add", "-A")
	gitOutput(t, dir, "update-index", "--chmod=+x", "mode.go")
	gitOutput(t, dir, "update-index", "--add", "--cacheinfo", "160000,"+strings.Repeat("1", 40)+",module")
	gitOutput(t, dir, "commit", "-q", "-m", "work")

	lines := func(ranges ...int) []domain.LineChange {
		var changes []domain.LineChange
		for r := range slices.Chunk(ranges, 4) {
			changes = append(changes, domain.LineChange{
				Old: domain.LineRange{Start: r[0], Count: r[1]}, New: domain.LineRange{Start: r[2], Count: r[3]},
			})
		}

		return changes
	}
	want := []domain.ChangedFile{
		{Path: "-dash.go", Status: domain.ChangeAdded, Added: 1, Lines: lines(0, 0, 1, 1)},
		{Path: "added.go", Status: domain.ChangeAdded, Added: 2, Lines: lines(0, 0, 1, 2)},
		{Path: "bin.dat", Status: domain.ChangeModified, Binary: true},
		{Path: "blob.dat", Status: domain.ChangeType, Binary: true},
		// Go のファイルは、NUL があっても行を読む
		{Path: "blob.go", Status: domain.ChangeType, Added: 1, Deleted: 1, Lines: lines(1, 1, 0, 0)},
		{Path: "case.go", OldPath: "Case.go", Status: domain.ChangeRenamed},
		{
			Path: "code.txt", OldPath: "code.go", Status: domain.ChangeRenamed, Added: 2, Deleted: 1,
			Lines: lines(11, 1, 11, 2),
		},
		{Path: "deleted.go", Status: domain.ChangeDeleted, Deleted: 2, Lines: lines(1, 2, 0, 0)},
		{Path: "empty.go", Status: domain.ChangeAdded},
		{
			Path: "lines.go", Status: domain.ChangeModified, Added: 3, Deleted: 4,
			Lines: lines(0, 0, 1, 1, 3, 1, 4, 1, 8, 3, 9, 1),
		},
		// リンクの先の名前は Go のコードでないので、ファイルだったときの行だけを入れる
		{Path: "link.go", Status: domain.ChangeType, Added: 1, Deleted: 2, Lines: lines(1, 2, 0, 0)},
		{Path: "mode.go", Status: domain.ChangeModified},
		{Path: "module", Status: domain.ChangeAdded, Submodule: true, Added: 1},
		{Path: "note.txt", Status: domain.ChangeModified, Added: 2, Deleted: 1},
		{Path: "patch.go", Status: domain.ChangeAdded, Added: 4, Lines: lines(0, 0, 1, 4)},
		{Path: "picture.dat", OldPath: "photo.dat", Status: domain.ChangeRenamed},
		{Path: "renamed.txt", OldPath: "same.txt", Status: domain.ChangeRenamed},
		{Path: "sub/moved.go", OldPath: "moved.go", Status: domain.ChangeRenamed, Added: 1, Lines: lines(10, 0, 11, 1)},
		{Path: "text.go", OldPath: "text.txt", Status: domain.ChangeRenamed},
		{Path: "wide.go", Status: domain.ChangeAdded, Added: 2, Lines: lines(0, 0, 1, 2)},
	}
	compareFiles(t, changesBetween(t, dir, "base", "work").Files, want)
}

func TestBranchChangesKeepOddNames(t *testing.T) {
	t.Parallel()

	dir := newRepository(t)
	gitOutput(t, dir, "branch", "base")
	gitOutput(t, dir, "switch", "-q", "-c", "work")

	// 端末のファイルの名前にできないものもあるので、索引に直に入れる
	blob := strings.TrimSpace(gitOutput(t, dir, "hash-object", "-w", "main.go"))
	names := []string{
		"a b.go",
		"日本語.go",
		"q\"uote.go",
		"new\nline.go",
		"tab\t.go",
		"-n.go",
		":colon.go",
		"\xff\xfe.go",
		"back\\slash.go",
		"x\ndiff --git a/y b/y.go",
	}

	for _, name := range names {
		gitOutput(t, dir, "update-index", "--add", "--cacheinfo", "100644", blob, name)
	}

	gitOutput(t, dir, "commit", "-q", "-m", "names")
	slices.Sort(names)

	got := changesBetween(t, dir, "base", "work")
	if paths := changedPaths(got); !slices.Equal(paths, names) {
		t.Errorf("changed files = %q, want %q", paths, names)
	}

	for _, file := range got.Files {
		if file.Added != 1 || len(file.Lines) != 1 {
			t.Errorf("%q: added %d lines %v, want 1", file.Path, file.Added, file.Lines)
		}
	}
}

// 解析結果のパスは、解析するフォルダから数える。PR にあるファイルは、フォルダの外のものも落とさない。
func TestBranchChangesOfASubfolderCountPathsFromIt(t *testing.T) {
	t.Parallel()

	dir := newRepository(t)
	writeFile(t, filepath.Join(dir, "sub", "out.go"), "package sub\n\nfunc Out() {}\n")
	writeFile(t, filepath.Join(dir, "other", "in.go"), "package other\n\nfunc In() {}\n")
	commitAll(t, dir)
	gitOutput(t, dir, "branch", "base")
	gitOutput(t, dir, "switch", "-q", "-c", "work")
	gitOutput(t, dir, "mv", "sub/out.go", "other/out.go")
	gitOutput(t, dir, "mv", "other/in.go", "sub/in.go")
	writeFile(t, filepath.Join(dir, "sub", "deep", "new.txt"), "x\n")
	commitAll(t, dir)

	compareFiles(t, changesBetween(t, filepath.Join(dir, "sub"), "base", "work").Files, []domain.ChangedFile{
		{Path: "../other/out.go", OldPath: "out.go", Status: domain.ChangeRenamed},
		{Path: "deep/new.txt", Status: domain.ChangeAdded, Added: 1},
		{Path: "in.go", OldPath: "../other/in.go", Status: domain.ChangeRenamed},
	})
}

// 利用者の設定、環境変数、コミットしていない .gitattributes で、結果を変えず、外のプログラムも動かさない。
func TestBranchChangesIgnoreTheSettingsOfTheUser(t *testing.T) {
	dir := newRepository(t)
	sub := strings.Repeat("1", 40)
	gitOutput(t, dir, "update-index", "--add", "--cacheinfo", "160000,"+sub+",module")

	// 差分の求め方（diff.algorithm、diff.indentHeuristic）で行が変わる中身
	lines := func(text string) string {
		return strings.ReplaceAll(strings.Join(strings.Split(text, ""), "\n"), "_", "") + "\n"
	}
	algorithm := []string{lines("acacc_bc"), lines("acacc_abbac")}
	indent := []string{lines("_cab_cbc"), lines("_cab_cccbc")}

	writeFile(t, filepath.Join(dir, "algorithm.go"), algorithm[0])
	writeFile(t, filepath.Join(dir, "indent.go"), indent[0])
	writeFile(t, filepath.Join(dir, "data.txt"), algorithm[0])
	writeFile(t, filepath.Join(dir, "old1.go"), strings.Repeat("one\n", 30))
	writeFile(t, filepath.Join(dir, "old2.go"), strings.Repeat("two\n", 30))
	gitOutput(t, dir, "add", "algorithm.go", "indent.go", "data.txt", "old1.go", "old2.go")
	gitOutput(t, dir, "commit", "-q", "-m", "first")
	gitOutput(t, dir, "branch", "base")
	gitOutput(t, dir, "switch", "-q", "-c", "work")
	gitOutput(t, dir, "rm", "-q", "old1.go", "old2.go")
	writeFile(t, filepath.Join(dir, "algorithm.go"), algorithm[1])
	writeFile(t, filepath.Join(dir, "indent.go"), indent[1])
	writeFile(t, filepath.Join(dir, "data.txt"), algorithm[1])
	writeFile(t, filepath.Join(dir, "new1.go"), strings.Repeat("one\n", 31))
	writeFile(t, filepath.Join(dir, "new2.go"), strings.Repeat("two\n", 31))
	gitOutput(t, dir, "update-index", "--cacheinfo", "160000,"+strings.Repeat("2", 40)+",module")
	gitOutput(t, dir, "add", "algorithm.go", "indent.go", "data.txt", "new1.go", "new2.go")
	gitOutput(t, dir, "commit", "-q", "-m", "work")

	want := changesBetween(t, dir, "base", "work").Files
	if len(want) != 6 {
		t.Fatalf("changed files = %+v, want 6", want)
	}

	var diffs []domain.FileDiff
	for _, file := range want {
		diffs = append(diffs, diffOf(t, dir, "base", "work", file.Path))
	}

	ran := filepath.Join(t.TempDir(), "ran")
	program := filepath.Join(t.TempDir(), "program")
	writeFile(t, program, "#!/bin/sh\necho ran >> '"+ran+"'\n")

	if err := os.Chmod(program, 0o700); err != nil {
		t.Fatal(err)
	}

	home := t.TempDir()
	attributes := "*.go diff=drv filter=drv\n*.txt diff=drv -text\n"

	writeFile(t, filepath.Join(home, ".gitconfig"), hostileConfig(program, filepath.Join(home, "order")))
	writeFile(t, filepath.Join(home, "order"), "new2.go\n*.txt\n")
	writeFile(t, filepath.Join(home, "attributes"), attributes)
	writeFile(t, filepath.Join(dir, ".gitattributes"), attributes)
	writeFile(t, filepath.Join(dir, ".gitmodules"), "[submodule \"module\"]\n\tpath = module\n\tignore = all\n")
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("GIT_DIFF_OPTS", "--unified=0")
	t.Setenv("GIT_EXTERNAL_DIFF", program)

	files := gitFiles(t, dir)

	compareFiles(t, changesBetween(t, dir, "base", "work").Files, want)

	for i, file := range want {
		if got := diffOf(t, dir, "base", "work", file.Path); !reflect.DeepEqual(got, diffs[i]) {
			t.Errorf("diff of %s = %+v, want %+v", file.Path, got, diffs[i])
		}
	}

	if after := gitFiles(t, dir); after != files {
		t.Errorf(".git changed\nbefore:\n%s\nafter:\n%s", files, after)
	}

	// .git の中の属性は、git に無視させる方法がない。解析する Go のファイルは、それでも行を読む
	writeFile(t, filepath.Join(dir, ".git", "info", "attributes"), "*.go diff=drv\n")
	compareFiles(t, changesBetween(t, dir, "base", "work").Files, want)

	if _, err := os.Stat(ran); err == nil {
		t.Error("BranchChanges() ran a program of the settings")
	}
}

func TestBranchTipIsTheCommitOfTheBranch(t *testing.T) {
	t.Parallel()

	remote := newRepository(t)
	gitOutput(t, remote, "switch", "-q", "-c", "current")
	gitOutput(t, remote, "branch", "other")

	dir := filepath.Join(t.TempDir(), "clone")
	gitOutput(t, t.TempDir(), "clone", "-q", remote, dir)
	gitOutput(t, dir, "branch", "stale")
	commitFile(t, dir, "new.go", "package main\n")

	// 未コミットの変更があっても、今いるブランチはコミットを指す
	writeFile(t, filepath.Join(dir, "main.go"), "package main\n\nfunc main() {}\n")

	for branch, rev := range map[string]string{"current": "HEAD", "stale": "HEAD~1", "other": "origin/other"} {
		want := strings.TrimSpace(gitOutput(t, dir, "rev-parse", rev))
		if got, err := BranchTip(t.Context(), dir, branch); err != nil || got != want {
			t.Errorf("BranchTip(%s) = %q, %v, want %q", branch, got, err, want)
		}
	}

	noCommit := t.TempDir()
	gitOutput(t, noCommit, "init", "-q", "--initial-branch=main")

	// 今いるブランチにまだコミットがなくても、取得した同じ名前のブランチがあれば使う
	fetched := t.TempDir()
	gitOutput(t, fetched, "init", "-q", "--initial-branch=other")
	gitOutput(t, fetched, "remote", "add", "origin", remote)
	gitOutput(t, fetched, "fetch", "-q", "origin")

	want := strings.TrimSpace(gitOutput(t, fetched, "rev-parse", "origin/other"))
	if got, err := BranchTip(t.Context(), fetched, "other"); err != nil || got != want {
		t.Errorf("BranchTip() of a branch without a commit = %q, %v, want %q", got, err, want)
	}

	for branch, dir := range map[string]string{"missing": dir, "": dir, "main": noCommit} {
		if got, err := BranchTip(t.Context(), dir, branch); !errors.Is(err, domain.ErrBranchNotFound) {
			t.Errorf("BranchTip(%q) = %q, %v, want %v", branch, got, err, domain.ErrBranchNotFound)
		}
	}
}

// 比べられない理由を見分ける（DIF-15）。
func TestBranchChangesTellWhyTheyCannotCompare(t *testing.T) {
	remote := newRepository(t)
	gitOutput(t, remote, "config", "uploadpack.allowFilter", "true")
	gitOutput(t, remote, "branch", "base")
	gitOutput(t, remote, "switch", "-q", "-c", "work")
	commitFile(t, remote, "sub/secret.go", "package sub\n")
	commitFile(t, remote, "sub/secret.go", "package sub\n\nfunc Secret() {}\n")
	gitOutput(t, remote, "switch", "-q", "--orphan", "orphan")
	commitFile(t, remote, "orphan.go", "package main\n")

	clone := func(args ...string) string {
		dir := filepath.Join(t.TempDir(), "clone")
		gitOutput(
			t,
			t.TempDir(),
			slices.Concat([]string{"clone", "-q", "--no-checkout"}, args, []string{fileURL(remote), dir})...)

		return dir
	}

	canceled, cancel := context.WithCancel(t.Context())
	cancel()

	blobless, treeless := clone("--filter=blob:none"), clone("--filter=tree:0")
	tip := func(branch string) string { return strings.TrimSpace(gitOutput(t, remote, "rev-parse", branch)) }

	for _, c := range []struct {
		name string
		ctx  context.Context //nolint:containedctx // 表の 1 行だけで、止めた ctx を渡す
		dir  string
		base string
		want error
	}{
		{"no common ancestor", t.Context(), remote, tip("orphan"), domain.ErrNoMergeBase},
		{"shallow clone", t.Context(), clone("--depth=1", "--no-single-branch"), tip("base"), domain.ErrShallowClone},
		{"clone without blobs", t.Context(), blobless, tip("base"), domain.ErrPartialClone},
		{"clone without trees", t.Context(), treeless, tip("base"), domain.ErrPartialClone},
		{"stopped", canceled, remote, tip("base"), context.Canceled},
	} {
		before := gitFiles(t, c.dir)

		got, err := BranchChanges(c.ctx, c.dir, c.base, tip("work"))
		if !errors.Is(err, c.want) || !reflect.DeepEqual(got, domain.Changes{}) {
			t.Errorf("%s: BranchChanges() = %+v, %v, want %v", c.name, got, err, c.want)
		}

		if after := gitFiles(t, c.dir); after != before {
			t.Errorf("%s: .git changed", c.name)
		}
	}

	known := []error{domain.ErrNoMergeBase, domain.ErrShallowClone, domain.ErrPartialClone, domain.ErrNoGit}

	for name, c := range map[string][2]string{
		"missing commit": {remote, strings.Repeat("1", 40)},
		"missing folder": {filepath.Join(remote, "missing"), tip("base")},
	} {
		_, err := BranchChanges(t.Context(), c[0], c[1], tip("work"))
		if err == nil || slices.ContainsFunc(known, func(k error) bool { return errors.Is(err, k) }) {
			t.Errorf("%s: BranchChanges() error = %v, want another error", name, err)
		}
	}

	base, work := tip("base"), tip("work")

	t.Setenv("PATH", t.TempDir())

	if _, err := BranchChanges(t.Context(), remote, base, work); !errors.Is(err, domain.ErrNoGit) {
		t.Errorf("BranchChanges() without git = %v, want %v", err, domain.ErrNoGit)
	}
}

// コミットした中身と、作業中のファイルの改行が違っていても、コミットした中身で比べる。
func TestBranchChangesAreNotReadFromTheWorkingTree(t *testing.T) {
	t.Parallel()

	dir := newRepository(t)
	writeFile(t, filepath.Join(dir, ".gitattributes"), "*.txt text\n")
	commitFile(t, dir, "a.txt", "one\r\ntwo\r\nthree\r\n")
	gitOutput(t, dir, "branch", "before")

	writeFile(t, filepath.Join(dir, "a.txt"), "one\r\nTWO\r\nthree\r\n")

	// 索引と作業中のファイルが同じだと、git が時刻だけでわかるようにする
	earlier := time.Now().Add(-time.Hour)
	if err := os.Chtimes(filepath.Join(dir, "a.txt"), earlier, earlier); err != nil {
		t.Fatal(err)
	}

	commitAll(t, dir)
	gitOutput(t, dir, "branch", "after")

	files := changesBetween(t, dir, "before", "after").Files
	if len(files) != 1 || files[0].Added != 1 || files[0].Deleted != 1 {
		t.Errorf("changed %+v, want only the second line", files)
	}
}

func hostileConfig(program, order string) string {
	return fmt.Sprintf(`[diff]
	external = %[1]s
	noprefix = true
	mnemonicPrefix = true
	renames = false
	renameLimit = 1
	algorithm = patience
	context = 0
	interHunkContext = 9
	indentHeuristic = false
	orderFile = %[2]s
	ignoreSubmodules = all
	submodule = log
	relative = true
	suppressBlankEmpty = true
	srcPrefix = x
	dstPrefix = y
	colorMoved = zebra
	wsErrorHighlight = all
[diff "drv"]
	command = %[1]s
	textconv = %[1]s
	binary = true
	algorithm = patience
[diff "default"]
	command = %[1]s
	textconv = %[1]s
	binary = true
	algorithm = patience
	xfuncname = [
[filter "drv"]
	clean = %[1]s
	smudge = %[1]s
	required = true
[color]
	ui = always
	diff = always
[core]
	quotePath = false
	autocrlf = true
	attributesFile = %[3]s
	bigFileThreshold = 10
	pager = %[1]s
	fsmonitor = %[1]s
`, program, order, filepath.Join(filepath.Dir(order), "attributes"))
}

func changesBetween(t *testing.T, dir, base, branch string) domain.Changes {
	t.Helper()

	from, err := BranchTip(t.Context(), dir, base)
	if err != nil {
		t.Fatal(err)
	}

	to, err := BranchTip(t.Context(), dir, branch)
	if err != nil {
		t.Fatal(err)
	}

	changes, err := BranchChanges(t.Context(), dir, from, to)
	if err != nil {
		t.Fatal(err)
	}

	return changes
}

func changedPaths(changes domain.Changes) []string {
	var paths []string
	for _, file := range changes.Files {
		paths = append(paths, file.Path)
	}

	return paths
}

func compareFiles(t *testing.T, got, want []domain.ChangedFile) {
	t.Helper()

	for i := range max(len(got), len(want)) {
		switch {
		case i >= len(got):
			t.Errorf("missing %+v", want[i])
		case i >= len(want):
			t.Errorf("unexpected %+v", got[i])
		case !reflect.DeepEqual(got[i], want[i]):
			t.Errorf("file %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func commitFile(t *testing.T, dir, name, content string) {
	t.Helper()
	writeFile(t, filepath.Join(dir, name), content)
	commitAll(t, dir)
}

func commitAll(t *testing.T, dir string) {
	t.Helper()
	gitOutput(t, dir, "add", "-A")
	gitOutput(t, dir, "commit", "-q", "-m", "change")
}
