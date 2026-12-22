package main

import (
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/yukihito-jokyu/atlas-tool/internal/adapter/web"
	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// 画面案の変更。price.go は +3 −3、price_test.go は +12 行。
const bulkDiscount = `--- a/internal/order/price.go
+++ b/internal/order/price.go
@@ -12,10 +12,10 @@
 	return sum * 110 / 100
 }
 
-// applyDiscount は5点以上で5%引きにする。
+// applyDiscount は10点以上で10%引きにする。
 func applyDiscount(sum, n int) int {
-	if n >= 5 {
-		return sum * 95 / 100
+	if n >= 10 {
+		return sum * 90 / 100
 	}
 	return sum
 }
--- a/internal/order/price_test.go
+++ b/internal/order/price_test.go
@@ -28,3 +28,15 @@
 		})
 	}
 }
+
+func TestBulkDiscount(t *testing.T) {
+	items := make([]model.Item, 10)
+	for i := range items {
+		items[i] = model.Item{Price: 100, Qty: 1}
+	}
+
+	got := CalcTotal(items)
+	if got != 990 {
+		t.Errorf("got %d, want 990", got)
+	}
+}
`

// DIF-07、DIF-08。testdata/sample の写しで、画面案と同じ変更をすると、数も一覧も画面案と同じになる。
// 画面案と違うのは名前の出し方だけで、ほかの画面と同じく、Service.PlaceOrder のように型を付ける。
func TestRunShowsTheChangesOfTheDesign(t *testing.T) {
	t.Parallel()

	repo := filepath.Join(t.TempDir(), "shop-api")
	changeSample(t, repo)

	before := repositoryState(t, repo)
	dir := t.TempDir()
	site, _ := startRunIn(t, dir, freeAddress(t), nil)

	if got := postJSON(t, site+"/api/projects", `{"location":`+strconv.Quote(repo)+`}`); got != http.StatusCreated {
		t.Fatalf("POST /api/projects = %d, want %d", got, http.StatusCreated)
	}

	if got := readChanges(t, site, ""); got.State != string(domain.ProjectNotAnalyzed) {
		t.Errorf("GET changes before analyzing = %+v, want not analyzed", got)
	}

	if got := postJSON(t, site+"/api/projects/shop-api/changes", ""); got != http.StatusAccepted {
		t.Fatalf("POST changes = %d, want %d", got, http.StatusAccepted)
	}

	waitCompared(t, site)

	call := func(file string, line int, name string) []web.ChangeCall {
		return []web.ChangeCall{{File: file, Line: line, Name: name}}
	}

	want := web.ChangesResponse{
		State: string(domain.ProjectAnalyzed), Branch: "feature/bulk-discount", Base: "main", Current: true, Depth: 3,
		Commits: 1, Last: committed(t, repo, "feature/bulk-discount"),
		Counts:     web.ChangeCounts{Changed: 1, Impacts: 5, Untested: 3, Entries: 2},
		BaseCommit: commitOf(t, repo, "main"), HeadCommit: commitOf(t, repo, "feature/bulk-discount"),
		Functions: []web.FileFunctions{
			{File: "internal/order/price.go", Functions: []web.ChangedFunction{
				{Name: "applyDiscount", Status: "modified", Line: 16, OldLine: 16},
			}},
			{File: "internal/order/price_test.go", Functions: []web.ChangedFunction{
				{ID: 1, Name: "TestBulkDiscount", Status: "added", Test: true, Line: 32},
			}},
		},
		Files: 2, GoFiles: 2,
		// 4 段目の RegisterRoutes と、5 段目の main
		Deeper: 2,
		Places: []web.ChangePlace{
			{
				FullName: "shop-api/internal/order.CalcTotal",
				Name:     "CalcTotal",
				File:     "internal/order/price.go",
				Line:     6,
				Depth:    1,
				Tested:   true,
				Calls:    call("internal/order/price.go", 11, "applyDiscount"),
				Callees:  []int{0},
				Entries:  []int{},
			},
			{
				FullName: "(*shop-api/internal/order.Service).PlaceOrder",
				Name:     "Service.PlaceOrder",
				File:     "internal/order/service.go",
				Line:     18,
				Depth:    2,
				Tested:   true,
				Calls:    call("internal/order/service.go", 23, "CalcTotal"),
				Callees:  []int{0},
				Entries:  []int{},
			},
			{
				FullName: "shop-api/internal/order.Quote", Name: "Quote", File: "internal/order/quote.go", Line: 38,
				Depth: 2, Calls: call("internal/order/quote.go", 41, "CalcTotal"), Callees: []int{0}, Entries: []int{},
			},
			{
				FullName: "(*shop-api/internal/handler.OrderHandler).Create",
				Name:     "OrderHandler.Create",
				File:     "internal/handler/order.go",
				Line:     14,
				Depth:    3,
				Calls:    call("internal/handler/order.go", 20, "Service.PlaceOrder"),
				Callees:  []int{1},
				Entries:  []int{0},
			},
			{
				FullName: "(*shop-api/internal/handler.QuoteHandler).Get", Name: "QuoteHandler.Get",
				File: "internal/handler/quote.go", Line: 12,
				Depth: 3, Calls: call("internal/handler/quote.go", 22, "Quote"), Callees: []int{2}, Entries: []int{1},
			},
		},
		Entries: []web.ChangeEntry{
			{Method: "POST", Path: "/orders", File: "cmd/api/main.go", Line: 18},
			{Method: "GET", Path: "/quotes", File: "cmd/api/main.go", Line: 19},
		},
		Unread: []string{}, Unreadable: []web.UnreadablePackage{}, Missing: []string{},
	}
	got := readChanges(t, site, "")

	for i := range got.Places {
		got.Places[i].Digest = ""
	}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("GET changes =\n%+v\nwant\n%+v", got, want)
	}

	if got := readChanges(t, site, "?depth=all"); got.Counts.Impacts != 7 || got.Deeper != 0 {
		t.Errorf("GET changes?depth=all = %+v, want 7 impacts and none deeper", got)
	}

	// DIF-01。数と日付は、メニューの中でも同じになる
	var branches web.BranchesResponse

	readJSON(t, site+"/api/projects/shop-api/branches", &branches)

	wantBranches := web.BranchesResponse{
		Current: "feature/bulk-discount", Base: "main", Worktree: true, Branches: []web.BranchItem{
			{
				Name:    "feature/bulk-discount",
				Commits: 1,
				Last:    want.Last,
			},
			{Name: "main", Last: committed(t, repo, "main")},
		},
	}
	if !reflect.DeepEqual(branches, wantBranches) {
		t.Errorf("GET branches = %+v, want %+v", branches, wantBranches)
	}

	// 逆に比べると、main には足したコミットがない
	if got := readChanges(t, site, "?branch=main&base=feature%2Fbulk-discount"); got.Branch != "main" || got.Current ||
		got.Base != "feature/bulk-discount" || got.Commits != 0 || got.Last != "" || got.Counts.Changed != 0 {
		t.Errorf("GET changes of main against the branch = %+v, want nothing changed", got)
	}

	// 変更の前と後の解析は、プロジェクトの解析とは別のもの
	if got := listProjects(t, site); got[0].State != string(domain.ProjectNotAnalyzed) {
		t.Errorf("GET /api/projects = %+v, want the project itself not analyzed", got)
	}

	if after := repositoryState(t, repo); after != before {
		t.Errorf("the repository changed\nbefore:\n%s\nafter:\n%s", before, after)
	}

	assertOnlyComparedFiles(t, dir)
	removeProject(t, site)

	if left, err := os.ReadDir(filepath.Join(dir, "analyses")); err != nil || len(left) != 0 {
		t.Errorf("analyses after removing the project = %v, %v, want none", left, err)
	}
}

// DIF-04。画面案と同じ変更で、解析する前から、ファイルの一覧と差分が画面案と同じになる。
// 一覧を読んだ後にブランチへコミットを足しても、一覧と同じ範囲のままにする。
func TestRunShowsTheChangedFilesOfTheDesign(t *testing.T) {
	t.Parallel()

	repo := filepath.Join(t.TempDir(), "shop-api")
	changeSample(t, repo)

	site, _ := startRunIn(t, t.TempDir(), freeAddress(t), nil)
	if got := postJSON(t, site+"/api/projects", `{"location":`+strconv.Quote(repo)+`}`); got != http.StatusCreated {
		t.Fatalf("POST /api/projects = %d, want %d", got, http.StatusCreated)
	}

	read := readChanges(t, site, "")
	commits := "?baseCommit=" + read.BaseCommit + "&headCommit=" + read.HeadCommit

	write(t, repo, "internal/order/price.go", "package order\n")
	runGit(t, repo, "commit", "-q", "-a", "-m", "later")

	before := repositoryState(t, repo)

	var files web.ChangedFilesResponse

	readJSON(t, site+"/api/projects/shop-api/changes/files"+commits, &files)

	wantFiles := []web.ChangedFileItem{
		{Path: "internal/order/price.go", Status: "modified", Added: 3, Deleted: 3},
		{Path: "internal/order/price_test.go", Status: "modified", Added: 12},
	}
	if !reflect.DeepEqual(files.Files, wantFiles) {
		t.Errorf("GET changes/files = %+v, want %+v", files.Files, wantFiles)
	}

	var diff web.FileDiffResponse

	readJSON(t, site+"/api/projects/shop-api/changes/diff"+commits+"&file=internal%2Forder%2Fprice.go", &diff)

	var got []string

	for _, line := range diff.Hunks[0].Lines {
		parts := []string{line.Kind}
		for _, token := range line.Tokens {
			parts = append(parts, token.Kind+":"+token.Text)
		}

		got = append(got, strings.Join(parts, "|"))
	}

	want := []string{
		"same|:\treturn sum * 110 / 100", "same|:}", "same",
		"deleted|comment:// applyDiscount は5点以上で5%引きにする。",
		"added|comment:// applyDiscount は10点以上で10%引きにする。",
		"same|:func applyDiscount(sum, n int) int {",
		"deleted|:\tif n >= 5 {", "deleted|:\t\treturn sum * 95 / 100",
		"added|:\tif n >= 10 {", "added|:\t\treturn sum * 90 / 100",
		"same|:\t}", "same|:\treturn sum", "same|:}",
	}
	if len(diff.Hunks) != 1 || diff.Hunks[0].Old != 12 || diff.Hunks[0].New != 12 || !slices.Equal(got, want) {
		t.Errorf("GET changes/diff = %+v\n%s\nwant\n%s", diff, strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	if after := repositoryState(t, repo); after != before {
		t.Errorf("the repository changed\nbefore:\n%s\nafter:\n%s", before, after)
	}
}

// DIF-11。確認する場所の指紋は、その関数か、たどって届く関数を直すと変わり、関係のない変更と行のずれでは変わらない
func TestRunDigestsThePlacesByTheCodeTheyDependOn(t *testing.T) {
	t.Parallel()

	repo := filepath.Join(t.TempDir(), "shop-api")
	changeSample(t, repo)

	site, _ := startRunIn(t, t.TempDir(), freeAddress(t), nil)
	if got := postJSON(t, site+"/api/projects", `{"location":`+strconv.Quote(repo)+`}`); got != http.StatusCreated {
		t.Fatalf("POST /api/projects = %d, want %d", got, http.StatusCreated)
	}

	digests := func() map[string]string {
		t.Helper()

		if got := postJSON(t, site+"/api/projects/shop-api/changes", ""); got != http.StatusAccepted {
			t.Fatalf("POST changes = %d, want %d", got, http.StatusAccepted)
		}

		waitCompared(t, site)

		found := map[string]string{}
		for _, place := range readChanges(t, site, "?depth=all").Places {
			found[place.Name] = place.Digest
		}

		return found
	}

	edit := func(name, old, replaced string) {
		t.Helper()

		code := runGit(t, repo, "show", "HEAD:"+name)
		if !strings.Contains(code, old) {
			t.Fatalf("%s = %q, want it to contain %q", name, code, old)
		}

		write(t, repo, name, strings.Replace(code, old, replaced, 1))
		runGit(t, repo, "commit", "-q", "-a", "-m", "edit "+name)
	}

	all := []string{
		"CalcTotal", "OrderHandler.Create", "QuoteHandler.Get", "RegisterRoutes", "Service.PlaceOrder", "main", "Quote",
	}

	last := digests()

	for _, step := range []struct {
		name, file, old, replaced string
		changed                   []string
	}{
		{
			"an unrelated function and lines above the places", "internal/order/price.go",
			"import \"shop-api/internal/model\"\n",
			"import \"shop-api/internal/model\"\n\nfunc unused() int { return 1 }\n",
			nil,
		},
		{"the changed function", "internal/order/price.go", "sum * 90 / 100", "sum * 85 / 100", all},
		// 直した Quote は、変更した関数になり、確認する場所からなくなる
		{
			"a place", "internal/order/quote.go", "Total: CalcTotal(lines),", "Total: CalcTotal(lines) + 0,",
			[]string{"Quote", "QuoteHandler.Get", "RegisterRoutes", "main"},
		},
	} {
		edit(step.file, step.old, step.replaced)

		found := digests()

		changed, want := changedDigests(last, found), slices.Sorted(slices.Values(step.changed))
		if !slices.Equal(changed, want) {
			t.Errorf("after editing %s, changed %q, want %q", step.name, changed, want)
		}

		last = found
	}
}

// changedDigests は、before から after で指紋が変わった名前を、名前の順に返す。after にない名前も入れる。
func changedDigests(before, after map[string]string) []string {
	var changed []string

	for name, digest := range before {
		if after[name] != digest {
			changed = append(changed, name)
		}
	}

	slices.Sort(changed)

	return changed
}

func commitOf(t *testing.T, repo, branch string) string {
	t.Helper()

	return strings.TrimSpace(runGit(t, repo, "rev-parse", branch))
}

func changeSample(t *testing.T, repo string) {
	t.Helper()

	if err := os.CopyFS(repo, os.DirFS("../../testdata/sample")); err != nil {
		t.Fatal(err)
	}

	runGit(t, repo, "init", "-q", "-b", "main")
	runGit(t, repo, "add", ".")
	runGit(t, repo, "commit", "-q", "-m", "first")
	runGit(t, repo, "switch", "-q", "-c", "feature/bulk-discount")

	patch := t.TempDir()
	write(t, patch, "bulk.patch", bulkDiscount)
	runGit(t, repo, "apply", filepath.Join(patch, "bulk.patch"))
	runGit(t, repo, "commit", "-q", "-a", "-m", "bulk discount")
}

func readChanges(t *testing.T, site, query string) web.ChangesResponse {
	t.Helper()

	var got web.ChangesResponse

	readJSON(t, site+"/api/projects/shop-api/changes"+query, &got)

	return got
}

// committed は、branch の最後のコミットの日時を、API の書き方で返す。
func committed(t *testing.T, repo, branch string) string {
	t.Helper()

	seconds, err := strconv.ParseInt(strings.TrimSpace(runGit(t, repo, "log", "-1", "--format=%ct", branch)), 10, 64)
	if err != nil {
		t.Fatal(err)
	}

	return time.Unix(seconds, 0).Format(time.RFC3339)
}

func waitCompared(t *testing.T, site string) {
	t.Helper()

	// 混んだ PC で遅くても、go test の上限まで待つ
	for readChanges(t, site, "").State == string(domain.ProjectAnalyzing) {
		time.Sleep(50 * time.Millisecond)
	}
}

func assertOnlyComparedFiles(t *testing.T, dir string) {
	t.Helper()

	if left, err := os.ReadDir(filepath.Join(dir, "tmp")); err != nil || len(left) != 0 {
		t.Errorf("temporary folders = %v, %v, want none", left, err)
	}

	if saved, err := os.ReadDir(filepath.Join(dir, "analyses")); err != nil || len(saved) != 2 {
		t.Errorf("saved analyses = %v, %v, want the code before and after", saved, err)
	}
}

func removeProject(t *testing.T, site string) {
	t.Helper()

	req, err := http.NewRequestWithContext(
		t.Context(), http.MethodDelete, site+"/api/projects/shop-api", http.NoBody,
	)
	if err != nil {
		t.Fatal(err)
	}

	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()

	if res.StatusCode != http.StatusNoContent {
		t.Errorf("DELETE project = %d, want %d", res.StatusCode, http.StatusNoContent)
	}
}
