package main

import (
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/yukihito-jokyu/atlas-tool/internal/adapter/gosource"
	"github.com/yukihito-jokyu/atlas-tool/internal/adapter/web"
	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// DIF-02。コミットした変更を除き、まだコミットしていない変更だけの影響、ファイル、差分を出す。リポジトリは、時刻も変えない。
func TestRunShowsTheWorktreeChanges(t *testing.T) {
	t.Parallel()

	// net/http を使う testdata/sample の解析は、-race では何分もかかるので、小さいコードにする
	repo := filepath.Join(t.TempDir(), "shop-api")
	if err := os.Mkdir(repo, 0o700); err != nil {
		t.Fatal(err)
	}

	write(t, repo, "go.mod", "module shop-api\n\ngo 1.24\n")
	write(t, repo, "price.go", "package shop\n\nfunc Price() int { return 1 }\n\nfunc Total() int { return Price() }\n")
	write(t, repo, "committed.go", "package shop\n")
	runGit(t, repo, "init", "-q", "-b", "main")
	runGit(t, repo, "add", ".")
	runGit(t, repo, "commit", "-q", "-m", "first")
	runGit(t, repo, "switch", "-q", "-c", "work")
	write(t, repo, "committed.go", "package shop\n\nfunc Committed() int { return Price() }\n")
	runGit(t, repo, "commit", "-q", "-a", "-m", "second")

	// 1 つは git add した後にさらに直し、1 つは新しく作る
	write(t, repo, "price.go", "package shop\n")
	runGit(t, repo, "add", ".")
	write(t, repo, "price.go", "package shop\n\nfunc Price() int { return 2 }\n\nfunc Total() int { return Price() }\n")
	write(t, repo, "extra.go", "package shop\n\nfunc extra() int { return Total() }\n")

	before := everyFile(t, repo)
	dir := t.TempDir()
	site, _ := startRunIn(t, dir, anyLoopbackPort, nil)

	if got := postJSON(t, site+"/api/projects", `{"location":`+strconv.Quote(repo)+`}`); got != http.StatusCreated {
		t.Fatalf("POST /api/projects = %d, want %d", got, http.StatusCreated)
	}

	got := analyzedWorktree(t, site)

	wantFunctions := []web.FileFunctions{
		{File: "extra.go", Functions: []web.ChangedFunction{{Name: "extra", Status: "added", Line: 3}}},
		{File: "price.go", Functions: []web.ChangedFunction{
			{ID: 1, Name: "Price", Status: "modified", Line: 3, OldLine: 3},
		}},
	}
	if got.State != string(domain.ProjectAnalyzed) || !got.Worktree || got.BaseCommit != commitOf(t, repo, "HEAD") ||
		!reflect.DeepEqual(got.Functions, wantFunctions) ||
		got.Counts != (web.ChangeCounts{Changed: 2, Impacts: 2, Untested: 2}) {
		t.Errorf("GET changes = %+v, want only the uncommitted changes", got)
	}

	commits := "?worktree=1&baseCommit=" + got.BaseCommit + "&headCommit=" + got.HeadCommit

	var files web.ChangedFilesResponse

	readJSON(t, site+"/api/projects/shop-api/changes/files"+commits, &files)

	wantFiles := []web.ChangedFileItem{
		{Path: "extra.go", Status: "added", Added: 3},
		{Path: "price.go", Status: "modified", Added: 1, Deleted: 1},
	}
	if !reflect.DeepEqual(files.Files, wantFiles) {
		t.Errorf("GET changes/files = %+v, want %+v", files.Files, wantFiles)
	}

	var count web.WorktreeFilesResponse

	readJSON(t, site+"/api/projects/shop-api/changes/worktree", &count)

	if count.Files != len(wantFiles) {
		t.Errorf("GET changes/worktree = %+v, want %d files", count, len(wantFiles))
	}

	var diff web.FileDiffResponse

	readJSON(t, site+"/api/projects/shop-api/changes/diff"+commits+"&file="+url.QueryEscape(wantFiles[1].Path), &diff)

	if len(diff.Hunks) != 1 || diff.Problem != "" {
		t.Errorf("GET changes/diff = %+v, want 1 hunk", diff)
	}

	if after := everyFile(t, repo); after != before {
		t.Errorf("the repository changed\nbefore:\n%s\nafter:\n%s", before, after)
	}

	removeProject(t, site)

	if left, err := os.ReadDir(filepath.Join(dir, "tmp")); err != nil || len(left) != 0 {
		t.Errorf("copies after removing the project = %v, %v, want none", left, err)
	}
}

// 調べ直すまで、結果は調べたときのままにする。編集して、メニューの数を何度読んでも、深さを変えた結果と差分は、調べたときの中身になる。
func TestRunKeepsTheWorktreeResultAfterEdits(t *testing.T) {
	t.Parallel()

	repo, dir := editedRepository(t), t.TempDir()
	site, _, stop := startRunWith(t, dir, anyLoopbackPort, nil, gosource.LoadWithProgress)

	if got := postJSON(t, site+"/api/projects", `{"location":`+strconv.Quote(repo)+`}`); got != http.StatusCreated {
		t.Fatalf("POST /api/projects = %d, want %d", got, http.StatusCreated)
	}

	first := analyzedWorktree(t, site)
	commits := "?worktree=1&baseCommit=" + first.BaseCommit + "&headCommit=" + first.HeadCommit
	readDiff := func(site string) web.FileDiffResponse {
		var diff web.FileDiffResponse

		readJSON(t, site+"/api/projects/shop-api/changes/diff"+commits+"&file=price.go", &diff)

		return diff
	}
	firstDiff := readDiff(site)

	extras := []string{"a.go", "b.go", "c.go"}

	var counts []int

	for _, extra := range extras {
		write(t, repo, extra, "package shop\n")

		var count web.WorktreeFilesResponse

		readJSON(t, site+"/api/projects/shop-api/changes/worktree", &count)

		counts = append(counts, count.Files)
	}

	if want := []int{2, 3, 4}; !slices.Equal(counts, want) {
		t.Errorf("GET changes/worktree = %v files, want %v", counts, want)
	}

	before := everyFile(t, repo)

	if got := readDiff(site); len(firstDiff.Hunks) != 1 || !reflect.DeepEqual(got, firstDiff) {
		t.Errorf("GET changes/diff after edits = %+v, want %+v", got, firstDiff)
	}

	if got := readChanges(t, site, commits); !reflect.DeepEqual(got, first) {
		t.Errorf("GET changes of the contents compared = %+v, want %+v", got, first)
	}

	one := readChanges(t, site, commits+"&depth=1")
	if one.Depth != 1 || one.HeadCommit != first.HeadCommit || !reflect.DeepEqual(one.Functions, first.Functions) {
		t.Errorf("GET changes with another depth = %+v, want the contents compared", one)
	}

	if got := readChanges(t, site, "?worktree=1"); got.State != string(domain.ProjectNotAnalyzed) {
		t.Errorf("GET changes = %+v, want the contents of now, which are not analyzed", got)
	}

	if after := everyFile(t, repo); after != before {
		t.Errorf("the repository changed\nbefore:\n%s\nafter:\n%s", before, after)
	}

	// 起動し直すと写しは消え、保存した結果だけが残る
	stop()

	site, _ = startRunIn(t, dir, anyLoopbackPort, nil)

	if got := readChanges(t, site, commits); got.Problem != "worktreeMoved" {
		t.Errorf("GET changes of contents that are gone = %+v, want worktreeMoved", got)
	}

	for _, extra := range extras {
		if err := os.Remove(filepath.Join(repo, extra)); err != nil {
			t.Fatal(err)
		}
	}

	if got := readChanges(t, site, commits); !reflect.DeepEqual(got, first) {
		t.Errorf("GET changes after undoing the edits = %+v, want %+v", got, first)
	}
}

// editedRepository は、コミットした Price を変えて、まだコミットしていないリポジトリを作る。
func editedRepository(t *testing.T) string {
	t.Helper()

	repo := filepath.Join(t.TempDir(), "shop-api")
	if err := os.Mkdir(repo, 0o700); err != nil {
		t.Fatal(err)
	}

	const edited = "package shop\n\nfunc Price() int { return 2 }\n\nfunc Total() int { return Price() }\n"

	write(t, repo, "go.mod", "module shop-api\n\ngo 1.24\n")
	write(t, repo, "price.go", strings.Replace(edited, "2", "1", 1))
	runGit(t, repo, "init", "-q", "-b", "main")
	runGit(t, repo, "add", ".")
	runGit(t, repo, "commit", "-q", "-m", "first")
	write(t, repo, "price.go", edited)

	return repo
}

func analyzedWorktree(t *testing.T, site string) web.ChangesResponse {
	t.Helper()

	if got := postJSON(t, site+"/api/projects/shop-api/changes?worktree=1", ""); got != http.StatusAccepted {
		t.Fatalf("POST changes = %d, want %d", got, http.StatusAccepted)
	}

	got := readChanges(t, site, "?worktree=1")
	for ; got.State == string(domain.ProjectAnalyzing); got = readChanges(t, site, "?worktree=1") {
		time.Sleep(50 * time.Millisecond)
	}

	return got
}

func readFile(t *testing.T, path string) string {
	t.Helper()

	text, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	return string(text)
}

// everyFile は、dir の .git も含む、すべてのファイルの大きさ、時刻、中身を並べる。
func everyFile(t *testing.T, dir string) string {
	t.Helper()

	var b strings.Builder

	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		info, err := d.Info()
		if err != nil {
			return err //nolint:wrapcheck // テストの中だけで使う
		}

		b.WriteString(path + " " + info.Mode().String() + " " + info.ModTime().String())

		if info.Mode().IsRegular() {
			b.WriteString(" " + strconv.Quote(readFile(t, path)))
		}

		b.WriteByte('\n')

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	return b.String()
}
