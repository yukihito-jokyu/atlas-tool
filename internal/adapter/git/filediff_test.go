package git

import (
	"cmp"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// DIF-04。一覧にあるどのファイルも、差分の行の数が一覧と同じで、前の中身に当てると後の中身になる。
func TestBranchDiffTurnsTheOldFileIntoTheNew(t *testing.T) {
	t.Parallel()

	for seed := range uint64(25) {
		t.Run(strconv.FormatUint(seed, 10), func(t *testing.T) {
			t.Parallel()

			dir := randomChanges(t, rand.New(rand.NewPCG(seed, 87))) //nolint:gosec // 同じ種で、同じリポジトリを作る

			changes := changesBetween(t, dir, "base", "work")
			if len(changes.Files) == 0 {
				t.Fatal("no changed files")
			}

			for _, file := range changes.Files {
				checkDiff(t, dir, file)
			}
		})
	}
}

func TestBranchDiffTellsWhatTheFileIs(t *testing.T) {
	t.Parallel()

	const long = "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n"

	dir := newRepository(t)
	for name, content := range map[string]string{
		"bin.dat": "\x00a", "mode.sh": "a\n", "link.go": "package main\n", "moved.txt": long, "eol.txt": "a\r\nb\r\n",
		"end.txt": "a\nb", "latin.txt": "caf\xe9\n", "cr.txt": "a\r", "wide.txt": "a\r\n",
	} {
		writeFile(t, filepath.Join(dir, name), content)
	}

	commitAll(t, dir)
	gitOutput(t, dir, "branch", "base")
	gitOutput(t, dir, "switch", "-q", "-c", "work")
	gitOutput(t, dir, "rm", "-q", "link.go")
	gitOutput(t, dir, "mv", "moved.txt", "renamed.txt")

	for name, content := range map[string]string{
		"bin.dat": "\x00b", "eol.txt": "a\nb\r\n", "end.txt": "a\nb\n", "empty.txt": "", "latin.txt": "caf\xe8\n",
		"cr.txt": "b\r", "wide.txt": strings.Repeat("b", maxLineBytes+10) + "\r\n",
		// git の出す文の見出しと同じ形の行
		"patch.txt": "@@ -1 +1 @@\ndiff --git a/x b/x\n\\ No newline at end of file\n-x\n+y\n",
	} {
		writeFile(t, filepath.Join(dir, name), content)
	}

	if err := os.Symlink("main.go", filepath.Join(dir, "link.go")); err != nil {
		t.Fatal(err)
	}

	gitOutput(t, dir, "add", "-A")
	gitOutput(t, dir, "update-index", "--chmod=+x", "mode.sh")
	gitOutput(t, dir, "update-index", "--add", "--cacheinfo", "160000,"+strings.Repeat("1", 40)+",module")
	gitOutput(t, dir, "commit", "-q", "-m", "work")

	line := func(kind domain.LineKind, text string) domain.DiffLine {
		return domain.DiffLine{Kind: kind, Tokens: []domain.Token{{Text: text}}}
	}
	noNewline := func(l domain.DiffLine) domain.DiffLine {
		l.NoNewline = true

		return l
	}
	withCR := func(l domain.DiffLine) domain.DiffLine {
		l.CR = true

		return l
	}

	cutLine := withCR(line(domain.LineAdded, strings.Repeat("b", maxLineBytes)))
	cutLine.Cut = 10

	for path, want := range map[string]domain.FileDiff{
		"cr.txt": {Before: domain.KindFile, After: domain.KindFile, Hunks: []domain.DiffHunk{
			{Old: 1, New: 1, Lines: []domain.DiffLine{
				noNewline(line(domain.LineDeleted, "a\r")), noNewline(line(domain.LineAdded, "b\r")),
			}},
		}},
		"wide.txt": {Before: domain.KindFile, After: domain.KindFile, Hunks: []domain.DiffHunk{
			{Old: 1, New: 1, Lines: []domain.DiffLine{withCR(line(domain.LineDeleted, "a")), cutLine}},
		}},
		"bin.dat":     {Before: domain.KindFile, After: domain.KindFile},
		"mode.sh":     {Before: domain.KindFile, After: domain.KindExecutable},
		"renamed.txt": {Before: domain.KindFile, After: domain.KindFile},
		"empty.txt":   {After: domain.KindFile},
		"link.go": {Before: domain.KindFile, After: domain.KindSymlink, Hunks: []domain.DiffHunk{
			{Old: 1, New: 1, Lines: []domain.DiffLine{line(domain.LineDeleted, "package main")}},
			{Old: 1, New: 1, Lines: []domain.DiffLine{noNewline(line(domain.LineAdded, "main.go"))}},
		}},
		"module": {After: domain.KindSubmodule, Hunks: []domain.DiffHunk{{Old: 1, New: 1, Lines: []domain.DiffLine{
			line(domain.LineAdded, "Subproject commit "+strings.Repeat("1", 40)),
		}}}},
		"eol.txt": {Before: domain.KindFile, After: domain.KindFile, Hunks: []domain.DiffHunk{
			{Old: 1, New: 1, Lines: []domain.DiffLine{
				withCR(line(domain.LineDeleted, "a")), line(domain.LineAdded, "a"), withCR(line(domain.LineSame, "b")),
			}},
		}},
		"end.txt": {Before: domain.KindFile, After: domain.KindFile, Hunks: []domain.DiffHunk{
			{Old: 1, New: 1, Lines: []domain.DiffLine{
				line(domain.LineSame, "a"), noNewline(line(domain.LineDeleted, "b")), line(domain.LineAdded, "b"),
			}},
		}},
		"latin.txt": {Before: domain.KindFile, After: domain.KindFile, Hunks: []domain.DiffHunk{
			{Old: 1, New: 1, Lines: []domain.DiffLine{
				line(domain.LineDeleted, "caf\xe9"), line(domain.LineAdded, "caf\xe8"),
			}},
		}},
		"patch.txt": {After: domain.KindFile, Hunks: []domain.DiffHunk{{Old: 1, New: 1, Lines: []domain.DiffLine{
			line(domain.LineAdded, "@@ -1 +1 @@"), line(domain.LineAdded, "diff --git a/x b/x"),
			line(domain.LineAdded, "\\ No newline at end of file"), line(domain.LineAdded, "-x"),
			line(domain.LineAdded, "+y"),
		}}}},
	} {
		got := diffOf(t, dir, "base", "work", path)
		got.File = domain.ChangedFile{}

		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: diff = %+v, want %+v", path, got, want)
		}
	}
}

// 行の途中から始まるコメントと、複数行のコメントの中だけの変更でも、前と後のそれぞれのコードで色を決める。
func TestBranchDiffColorsEachSideByItsWholeFile(t *testing.T) {
	t.Parallel()

	dir := newRepository(t)
	writeFile(
		t,
		filepath.Join(dir, "a.go"),
		"package a\n\nvar x = 1 /* one\ntwo\nthree\nfour\nfive\nsix */\n\nvar y = \"s\"\n",
	)
	writeFile(t, filepath.Join(dir, "a.txt"), "// not go\n")
	commitAll(t, dir)
	gitOutput(t, dir, "branch", "base")
	gitOutput(t, dir, "switch", "-q", "-c", "work")
	writeFile(
		t,
		filepath.Join(dir, "a.go"),
		"package a\n\nvar x = 1 /* one */\nvar two int\n/* three\nfour\nfive\nsix */\n\nvar y = \"t\"\n",
	)
	writeFile(t, filepath.Join(dir, "a.txt"), "// not go either\n")
	commitAll(t, dir)

	var got []string

	for _, hunk := range diffOf(t, dir, "base", "work", "a.go").Hunks {
		for _, line := range hunk.Lines {
			parts := []string{string(line.Kind)}
			for _, token := range line.Tokens {
				parts = append(parts, string(token.Kind)+":"+token.Text)
			}

			got = append(got, strings.Join(parts, "|"))
		}
	}

	want := []string{
		"same|:package a", "same",
		"deleted|:var x = 1 |comment:/* one", "deleted|comment:two", "deleted|comment:three",
		"added|:var x = 1 |comment:/* one */", "added|:var two int", "added|comment:/* three",
		"same|comment:four", "same|comment:five", "same|comment:six */", "same",
		"deleted|:var y = |string:\"s\"", "added|:var y = |string:\"t\"",
	}
	if !slices.Equal(got, want) {
		t.Errorf("colored lines =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	if token := diffOf(t, dir, "base", "work", "a.txt").Hunks[0].Lines[0].Tokens[0]; token.Kind != domain.TokenPlain {
		t.Errorf("token of a text file = %+v, want no color", token)
	}
}

// 変更にないファイルは、あっても、フォルダの外でも返さない。下のフォルダのプロジェクトでは、一覧と同じパスで選ぶ。
func TestBranchDiffReadsOnlyTheChangedFiles(t *testing.T) {
	t.Parallel()

	dir := newRepository(t)
	writeFile(t, filepath.Join(dir, "sub", "same.txt"), "same\n")
	writeFile(t, filepath.Join(dir, "sub", "old.txt"), "1\n2\n3\n4\n")
	commitAll(t, dir)
	gitOutput(t, dir, "branch", "base")
	gitOutput(t, dir, "switch", "-q", "-c", "work")
	commitFile(t, dir, "out.txt", "out\n")
	gitOutput(t, dir, "mv", "sub/old.txt", "sub/new.txt")
	commitAll(t, dir)

	sub := filepath.Join(dir, "sub")
	writeFile(t, filepath.Join(sub, "uncommitted.txt"), "x\n")

	if got := diffOf(t, sub, "base", "work", "../out.txt"); len(got.Hunks) != 1 || got.File.Path != "../out.txt" {
		t.Errorf("diff of a file outside the folder = %+v, want its added line", got)
	}

	for _, path := range []string{
		"same.txt", "old.txt", "uncommitted.txt", "../main.go", "out.txt", "", "/etc/hosts", "../../../etc/hosts",
	} {
		base, work := tipOf(t, dir, "base"), tipOf(t, dir, "work")
		if got, err := BranchDiff(t.Context(), sub, base, work, path); !errors.Is(err, domain.ErrNotChanged) {
			t.Errorf("BranchDiff(%q) = %+v, %v, want %v", path, got, err, domain.ErrNotChanged)
		}
	}
}

// 名前が UTF-8 でなくても、見せる名前で 1 つに決まる。
func TestBranchDiffOfOddNames(t *testing.T) {
	t.Parallel()

	dir := newRepository(t)
	gitOutput(t, dir, "branch", "base")
	gitOutput(t, dir, "switch", "-q", "-c", "work")

	names := []string{"\xff.txt", "\xfe.txt", "a\nb.txt", "日本語.txt", "-n.txt", "q\"uote.txt", `"\xff.txt"`}
	for i, name := range names {
		content := filepath.Join(t.TempDir(), "content")
		writeFile(t, content, fmt.Sprintf("%d\n", i))

		blob := strings.TrimSpace(gitOutput(t, dir, "hash-object", "-w", content))
		gitOutput(t, dir, "update-index", "--add", "--cacheinfo", "100644", blob, name)
	}

	gitOutput(t, dir, "commit", "-q", "-m", "names")

	for i, name := range names {
		got := diffOf(t, dir, "base", "work", domain.ChangedFile{Path: name}.ShownPath())
		if got.File.Path != name || got.Hunks[0].Lines[0].Tokens[0].Text != strconv.Itoa(i) {
			t.Errorf("diff of %q = %+v, want line %d", name, got, i)
		}
	}
}

// 大きい差分は途中までにし、出していない行を数える。長い行も、文字の途中で切らない。
func TestBranchDiffStopsAtTheLimits(t *testing.T) {
	t.Parallel()

	const over = 7

	dir := newRepository(t)
	gitOutput(t, dir, "branch", "base")
	gitOutput(t, dir, "switch", "-q", "-c", "work")
	writeFile(t, filepath.Join(dir, "many.txt"), strings.Repeat("a\n", maxDiffLines+over))
	writeFile(t, filepath.Join(dir, "wide.txt"), "a"+strings.Repeat("あ", maxLineBytes)+"\nend\n")
	writeFile(t, filepath.Join(dir, "wide.go"), "package a\n\n// "+strings.Repeat("あ", maxLineBytes)+"\n")
	writeFile(t, filepath.Join(dir, "big.txt"), strings.Repeat(strings.Repeat("a", 1023)+"\n", maxDiffBytes/1023+over))
	commitAll(t, dir)

	many := diffOf(t, dir, "base", "work", "many.txt")
	if got := len(many.Hunks[0].Lines); got != maxDiffLines || many.Omitted != over || many.File.Added != got+over {
		t.Errorf("many lines: kept %d, omitted %d, added %d", got, many.Omitted, many.File.Added)
	}

	big := diffOf(t, dir, "base", "work", "big.txt")
	if got := len(big.Hunks[0].Lines); got+big.Omitted != big.File.Added || big.Omitted < over {
		t.Errorf("many bytes: kept %d, omitted %d, added %d", got, big.Omitted, big.File.Added)
	}

	for name, at := range map[string]int{"wide.txt": 0, "wide.go": 2} {
		diff := diffOf(t, dir, "base", "work", name)
		line := diff.Hunks[0].Lines[at]
		text := textOf(line)

		size := 1 + 3*maxLineBytes
		if name == "wide.go" {
			size = 3 + 3*maxLineBytes
		}

		if len(text) > maxLineBytes || !strings.HasSuffix(text, "あ") || len(text)+line.Cut != size ||
			diff.Omitted != 0 {
			t.Errorf(
				"%s: kept %d bytes ending in %q, cut %d, want %d in all",
				name,
				len(text),
				text[len(text)-3:],
				line.Cut,
				size,
			)
		}
	}
}

// 上限にちょうど届いた後のまとまりは、行を 1 つも出せないので、残さない。残すと、画面が続きの間の行の数を出す。
func TestBranchDiffLeavesNoEmptyHunkAtTheLimit(t *testing.T) {
	t.Parallel()

	// 足した行の後に、変わっていない 3 行が付く
	const added = maxDiffLines - 3

	dir := newRepository(t)
	writeFile(t, filepath.Join(dir, "a.txt"), strings.Repeat("k\n", 10)+"old\n")
	commitAll(t, dir)
	gitOutput(t, dir, "branch", "base")
	gitOutput(t, dir, "switch", "-q", "-c", "work")
	writeFile(t, filepath.Join(dir, "a.txt"), strings.Repeat("a\n", added)+strings.Repeat("k\n", 10)+"new\n")
	commitAll(t, dir)

	// 後のまとまりは、変わっていない 3 行と、消した行と、足した行
	diff := diffOf(t, dir, "base", "work", "a.txt")
	if len(diff.Hunks) != 1 || len(diff.Hunks[0].Lines) != maxDiffLines || diff.Omitted != 5 {
		t.Errorf("%d hunks, omitted %d, want 1 hunk and 5 lines", len(diff.Hunks), diff.Omitted)
	}
}

// randomChanges は、base のファイルを乱数で書き換え、移し、消した work を作る。
func randomChanges(t *testing.T, random *rand.Rand) string {
	t.Helper()

	dir := newRepository(t)

	var paths []string
	for i := range 12 {
		paths = append(paths, filepath.Join(dir, fmt.Sprintf("f%d%s", i, []string{".go", ".txt"}[i%2])))
	}

	for _, path := range paths {
		writeFile(t, path, randomText(random, 60))
	}

	commitAll(t, dir)
	gitOutput(t, dir, "branch", "base")
	gitOutput(t, dir, "switch", "-q", "-c", "work")

	for _, path := range paths {
		var err error

		switch random.IntN(5) {
		case 0:
			err = os.Remove(path)
		case 1:
			err = os.Rename(path, path+".moved.go")
		default:
			writeFile(t, path, editText(random, readText(t, path)))
		}

		if err != nil {
			t.Fatal(err)
		}
	}

	writeFile(t, filepath.Join(dir, "added.go"), randomText(random, 60))
	commitAll(t, dir)

	return dir
}

func checkDiff(t *testing.T, dir string, file domain.ChangedFile) {
	t.Helper()

	diff := diffOf(t, dir, "base", "work", file.ShownPath())
	if !reflect.DeepEqual(diff.File, file) {
		t.Errorf("file of the diff = %+v, want %+v", diff.File, file)
	}

	if added, deleted := countDiff(diff); added != file.Added || deleted != file.Deleted || diff.Omitted != 0 {
		t.Errorf("%s: diff has +%d -%d, want +%d -%d", file.Path, added, deleted, file.Added, file.Deleted)
	}

	before, after := "", ""
	if file.Status != domain.ChangeAdded {
		before = gitOutput(t, dir, "show", "base:"+cmp.Or(file.OldPath, file.Path))
	}

	if file.Status != domain.ChangeDeleted {
		after = gitOutput(t, dir, "show", "work:"+file.Path)
	}

	if got := applyDiff(t, before, diff); got != after {
		t.Errorf("%s: applying the diff = %q, want %q", file.Path, got, after)
	}
}

func tipOf(t *testing.T, dir, branch string) string {
	t.Helper()

	return strings.TrimSpace(gitOutput(t, dir, "rev-parse", branch))
}

func diffOf(t *testing.T, dir, base, branch, path string) domain.FileDiff {
	t.Helper()

	diff, err := BranchDiff(t.Context(), dir, tipOf(t, dir, base), tipOf(t, dir, branch), path)
	if err != nil {
		t.Fatalf("BranchDiff(%q): %v", path, err)
	}

	return diff
}

func readText(t *testing.T, path string) string {
	t.Helper()

	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	return string(content)
}

func textOf(line domain.DiffLine) string {
	var text strings.Builder
	for _, token := range line.Tokens {
		text.WriteString(token.Text)
	}

	return text.String()
}

func countDiff(diff domain.FileDiff) (int, int) {
	added, deleted := 0, 0

	for _, hunk := range diff.Hunks {
		for _, line := range hunk.Lines {
			switch line.Kind {
			case domain.LineAdded:
				added++
			case domain.LineDeleted:
				deleted++
			case domain.LineSame:
			}
		}
	}

	return added, deleted
}

// applyDiff は、行の番号も使い、前の中身が差分と合うことも確かめる。
func applyDiff(t *testing.T, before string, diff domain.FileDiff) string {
	t.Helper()

	olds := slices.Collect(strings.Lines(before))
	next := 0

	var after []string

	for _, hunk := range diff.Hunks {
		after = append(after, olds[next:hunk.Old-1]...)
		next = hunk.Old - 1

		if len(after) != hunk.New-1 {
			t.Errorf("hunk starts at the new line %d, want %d", hunk.New, len(after)+1)
		}

		for _, line := range hunk.Lines {
			if line.Kind != domain.LineAdded {
				if got := strings.Join(olds[next:min(next+1, len(olds))], ""); got != rawOf(line) {
					t.Fatalf("old line %d is not %q", next+1, rawOf(line))
				}

				next++
			}

			if line.Kind != domain.LineDeleted {
				after = append(after, rawOf(line))
			}
		}
	}

	return strings.Join(append(after, olds[next:]...), "")
}

func rawOf(line domain.DiffLine) string {
	text := textOf(line)
	if line.CR {
		text += "\r"
	}

	if line.NoNewline {
		return text
	}

	return text + "\n"
}

// randomText は、色の分け方が行をまたぐもの、改行の違い、終わりの改行がないもの、UTF-8 でないものを混ぜる。
func randomText(random *rand.Rand, lines int) string {
	var text strings.Builder
	for range random.IntN(lines) {
		text.WriteString(randomLine(random))
	}

	if random.IntN(3) == 0 {
		return strings.TrimSuffix(text.String(), "\n")
	}

	return text.String()
}

func randomLine(random *rand.Rand) string {
	texts := []string{
		"",
		"a",
		"\tb",
		"/* c",
		"d */",
		"`",
		"\"s\"",
		"// e",
		"@@ -1 +1 @@",
		"-x",
		"+y",
		"\\ z",
		"caf\xe9",
		"日本語",
		"\r",
		"'",
	}

	return texts[random.IntN(len(texts))] + []string{"\n", "\n", "\n", "\r\n"}[random.IntN(4)]
}

func editText(random *rand.Rand, text string) string {
	var edited strings.Builder

	for line := range strings.Lines(text) {
		switch random.IntN(10) {
		case 0:
		case 1:
			edited.WriteString(randomLine(random))
		case 2:
			edited.WriteString(line + randomLine(random))
		default:
			edited.WriteString(line)
		}
	}

	if random.IntN(3) == 0 {
		return strings.TrimSuffix(edited.String(), "\n")
	}

	return edited.String()
}
