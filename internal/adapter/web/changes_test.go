package web

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
	"github.com/yukihito-jokyu/atlas-tool/internal/usecase"
)

// comparisons は、決めておいた答えを返す Changes。
type comparisons struct {
	found  usecase.Comparison
	err    error
	starts []string
	limits []int
	// selected は、Start と Read が受け取った選び方。
	selected []usecase.Selection
	list     usecase.BranchList
	base     string
	files    usecase.ChangedFiles
	diff     domain.FileDiff
	// asked は、Files と Diff が受け取った条件。
	asked []string
}

// DIF-07、DIF-08
func TestChangesAPI(t *testing.T) {
	t.Parallel()

	place := domain.Function{
		FullName:  "(*app/order.Service).PlaceOrder",
		Name:      "PlaceOrder",
		Receiver:  "*Service",
		File:      "order/service.go",
		StartLine: 18,
	}
	changes := &comparisons{found: usecase.Comparison{
		State: domain.ProjectAnalyzed, Branch: "feature/a", Base: "main", Current: true,
		Commits: 3, Last: time.Date(2026, time.December, 7, 14, 32, 0, 0, time.UTC), Uncommitted: true,
		Compared: usecase.CommitPair{Base: "b1", Head: "h1"},
		Review: domain.ChangeReview{
			Changed: 2,
			Files: []domain.FileFunctions{{File: "a.go", Functions: []domain.ChangedFunction{
				{Name: "New", OldName: "Old", Status: domain.ChangeRenamed, Line: 2, OldLine: 3},
				{ID: 3, Name: "TestA", Status: domain.ChangeModified, Test: true, OldLine: 4, OtherFile: "b.go"},
			}}},
			Places: []domain.ReviewPlace{
				{
					Function: place,
					Depth:    1,
					Tested:   true,
					Before:   true,
					Calls: []domain.ReviewCall{
						{File: "order/old.go", Line: 23, Callee: "CalcTotal"},
					},
					Callees: []int{0},
					Digest:  "d1",
				},
				{
					FullName:  "app.Create",
					Name:      "Create",
					File:      "a.go",
					StartLine: 3,
					Depth:     2,
					Calls: []domain.ReviewCall{
						{File: "a.go", Line: 4, Callee: "Service.PlaceOrder"},
					},
					Callees: []int{0},
					Entries: []int{0},
					Digest:  "d2",
				},
			},
			Deeper: 4,
			Entries: []domain.ReviewEntry{
				{
					Method:  "POST",
					Path:    "/orders",
					Handler: "app.Create",
					File:    "main.go",
					Line:    18,
					Before:  true,
				},
			},
			Unread: []string{
				"gen_windows.go",
			},
			Unreadable: []domain.UnreadableEnd{
				{
					Package: "app/broken", Test: true, Reason: domain.ReasonSyntax, File: "broken/a_test.go", Line: 3,
					End: domain.EndBefore,
				},
				{Package: "app/use", Reason: domain.ReasonType, Cause: "app/broken", End: domain.EndAfter},
			},
			ChangedFiles: 5,
			GoFiles:      4,
			Missing:      []string{"example.com/lib"},
			Tests: []domain.Function{
				{FullName: "app.TestA", Name: "TestA", File: "a_test.go", StartLine: 4},
				{
					FullName:  "app/order.TestPlaceOrder",
					Name:      "TestPlaceOrder",
					File:      "order/service_test.go",
					StartLine: 9,
				},
			},
		},
		Dir: "/work/app",
	}}
	base := startServerWith(
		t,
		slog.New(slog.DiscardHandler),
		&projectList{changes: changes, outside: []string{"order"}},
	)

	status, contentType, body := get(t, base+"/api/projects/app/changes?depth=1")
	want := `{"state":"analyzed","worktree":false,"branch":"feature/a","base":"main","current":true,"commits":3,` +
		`"last":"2026-12-07T14:32:00Z","baseCommit":"b1","headCommit":"h1","problem":"","uncommitted":true,` +
		`"files":5,"goFiles":4,` +
		`"depth":1,` +
		`"counts":{"changed":2,"impacts":2,"untested":1,"entries":1},"functions":[{"file":"a.go","functions":[` +
		`{"id":0,"name":"New","oldName":"Old","status":"renamed","line":2,"oldLine":3},` +
		`{"id":3,"name":"TestA","status":"modified","test":true,"oldLine":4,"otherFile":"b.go"}]}],` +
		`"deeper":4,"places":[` +
		`{"fullName":"(*app/order.Service).PlaceOrder","name":"Service.PlaceOrder","file":"order/service.go",` +
		`"line":18,"depth":1,"tested":true,"before":true,` +
		`"calls":[{"file":"order/old.go","line":23,"name":"CalcTotal"}],` +
		`"callees":[0],"entries":[],"digest":"d1"},` +
		`{"fullName":"app.Create","name":"Create","file":"a.go","line":3,"depth":2,"tested":false,"before":false,` +
		`"calls":[{"file":"a.go","line":4,"name":"Service.PlaceOrder"}],"callees":[0],"entries":[0],"digest":"d2"}],` +
		`"entries":[{"method":"POST","path":"/orders","file":"main.go","line":18,"before":true}],` +
		`"unread":["gen_windows.go"],"unreadable":[` +
		`{"package":"app/broken","end":"before","reason":"syntax","test":true,"file":"broken/a_test.go","line":3},` +
		`{"package":"app/use","end":"after","reason":"type","cause":"app/broken"}],` +
		`"missing":["example.com/lib"],` +
		`"tests":[{"file":"a_test.go","line":4,"name":"TestA"},` +
		`{"file":"order/service_test.go","line":9,"name":"TestPlaceOrder"}],` +
		`"testCommand":"cd /work/app \u0026\u0026 go test -run '^TestA$' \u0026\u0026 ` +
		`GOWORK=off go -C order test -run '^TestPlaceOrder$'",` +
		`"testRun":"go test -run '^TestA$' \u0026\u0026 GOWORK=off go -C order test -run '^TestPlaceOrder$'"}` + "\n"

	if status != http.StatusOK || contentType != "application/json" || body != want {
		t.Errorf("GET changes = %d %s\n%s\nwant\n%s", status, contentType, body, want)
	}

	get(t, base+"/api/projects/app/changes")
	get(t, base+"/api/projects/app/changes?depth=all")

	if want := []int{1, 3, 0}; !slices.Equal(changes.limits, want) || len(changes.starts) != 0 {
		t.Errorf("asked for limits %v and started %q, want %v and no start", changes.limits, changes.starts, want)
	}
}

// DIF-16。解析中は、進み具合を返す。残り時間は、解析の進み具合と同じく、秒に切り上げる。
func TestChangesAPIProgress(t *testing.T) {
	t.Parallel()

	changes := &comparisons{found: usecase.Comparison{
		State: domain.ProjectAnalyzing,
		Progress: usecase.ComparisonProgress{
			Percent: 87, Remaining: 1100 * time.Millisecond,
			End: domain.EndAfter, Last: true, Stage: domain.StageTraceCalls,
		},
	}}
	base := startServerWith(t, slog.New(slog.DiscardHandler), &projectList{changes: changes})

	_, _, body := get(t, base+"/api/projects/app/changes")

	want := `"progress":{"end":"after","last":true,"stage":"traceCalls","percent":87,"remaining":2}`
	if !strings.Contains(body, want) {
		t.Errorf("GET changes = %s, want it to contain %s", body, want)
	}
}

// 結果がないときも、配列を null にしない。理由は、画面が見分けられる名前で返す。
func TestChangesAPIWithoutResult(t *testing.T) {
	t.Parallel()

	empty := func(state, problem string) string {
		progress := ""
		if state == string(domain.ProjectAnalyzing) {
			progress = `"progress":{"end":"before","last":false,"stage":"readFiles","percent":0,"remaining":0},`
		}

		return fmt.Sprintf(
			`{"state":%q,"worktree":false,"branch":"work","base":"main","current":false,"commits":0,"last":"",`+
				`"baseCommit":"","headCommit":"","problem":%q,`+progress+
				`"uncommitted":false,"files":0,"goFiles":0,"depth":3,`+
				`"counts":{"changed":0,"impacts":0,"untested":0,"entries":0},"functions":[],`+
				`"deeper":0,"places":[],"entries":[],`+
				`"unread":[],"unreadable":[],"missing":[],"tests":[],"testCommand":"","testRun":""}`+"\n",
			state,
			problem,
		)
	}

	for _, tc := range []struct {
		state   domain.ProjectState
		err     error
		problem string
	}{
		{domain.ProjectNotAnalyzed, nil, ""},
		{domain.ProjectAnalyzing, nil, ""},
		{domain.ProjectFailed, domain.ErrNoGit, "noGit"},
		{domain.ProjectFailed, domain.ErrNotRepository, "outsideGit"},
		{domain.ProjectFailed, domain.ErrDetachedHead, "detached"},
		{domain.ProjectFailed, domain.ErrBranchNotFound, "noBranch"},
		{domain.ProjectFailed, domain.ErrBranchGone, "branchGone"},
		{domain.ProjectFailed, domain.ErrBaseGone, "baseGone"},
		{domain.ProjectFailed, domain.ErrNoDefaultBranch, "noBase"},
		{domain.ProjectFailed, domain.ErrNoMergeBase, "noMergeBase"},
		{domain.ProjectFailed, domain.ErrShallowClone, "shallowClone"},
		{domain.ProjectFailed, domain.ErrPartialClone, "partialClone"},
		{domain.ProjectFailed, domain.ErrNoGo, "noGo"},
		{domain.ProjectFailed, domain.ErrNoGoMod, "noGoMod"},
		{domain.ProjectFailed, domain.ErrNothingReadable, "nothingReadable"},
		{domain.ProjectFailed, domain.ErrWorktreeUnreadable, "worktreeUnreadable"},
		{domain.ProjectFailed, domain.ErrWorktreeMoved, "worktreeMoved"},
		{domain.ProjectFailed, errors.New("broken"), "other"},
	} {
		found := usecase.Comparison{State: tc.state, Branch: "work", Base: "main"}
		if tc.state == domain.ProjectAnalyzing {
			found.Progress = usecase.ComparisonProgress{End: domain.EndBefore, Stage: domain.StageReadFiles}
		}

		if tc.err != nil {
			found.Err = fmt.Errorf("compare: %w", tc.err)
		}

		base := startServerWith(t, slog.New(slog.DiscardHandler), &projectList{changes: &comparisons{found: found}})

		want := empty(string(tc.state), tc.problem)
		if status, _, body := get(t, base+"/api/projects/app/changes"); status != http.StatusOK || body != want {
			t.Errorf("%s %v: GET changes = %d\n%s\nwant\n%s", tc.state, tc.err, status, body, want)
		}
	}
}

func TestStartChangesAPI(t *testing.T) {
	t.Parallel()

	changes := &comparisons{found: usecase.Comparison{State: domain.ProjectAnalyzing, Branch: "work", Base: "main"}}
	base := startServerWith(t, slog.New(slog.DiscardHandler), &projectList{changes: changes})

	status, _, body := post(t, base+"/api/projects/app/changes", "", nil)
	if status != http.StatusAccepted ||
		!strings.HasPrefix(body, `{"state":"analyzing","worktree":false,"branch":"work","base":"main"`) ||
		!slices.Equal(changes.starts, []string{"app"}) {
		t.Errorf("POST changes = %d %s after starting %q, want 202 analyzing", status, body, changes.starts)
	}
}

// 名前に記号があっても、選んだとおりに渡す。選ばなければ、空で渡す。
func TestChangesAPIPassesTheSelectedBranches(t *testing.T) {
	t.Parallel()

	changes := &comparisons{}
	base := startServerWith(t, slog.New(slog.DiscardHandler), &projectList{changes: changes})

	query := "?branch=-a%23b%26c%2B%25%E6%97%A5&base=team%2Fmain"
	get(t, base+"/api/projects/app/changes"+query)
	post(t, base+"/api/projects/app/changes"+query, "", nil)
	get(t, base+"/api/projects/app/changes")
	// DIF-02。worktree という名前のブランチとは、取り違えない
	get(t, base+"/api/projects/app/changes?worktree=1")
	post(t, base+"/api/projects/app/changes?worktree=1", "", nil)
	get(t, base+"/api/projects/app/changes?branch=worktree")
	get(t, base+"/api/projects/app/changes?worktree=1&baseCommit=b1&headCommit=t1")

	selected, worktree := usecase.Selection{Branch: "-a#b&c+%日", Base: "team/main"}, usecase.Selection{Worktree: true}
	taken := usecase.Selection{Worktree: true, Taken: domain.Snapshot{Head: "b1", Tree: "t1"}}
	want := []usecase.Selection{selected, selected, {}, worktree, worktree, {Branch: "worktree"}, taken}

	if !slices.Equal(changes.selected, want) {
		t.Errorf("selected %+v, want %+v", changes.selected, want)
	}
}

// DIF-01、DIF-14
func TestBranchesAPI(t *testing.T) {
	t.Parallel()

	last := time.Date(2026, time.December, 7, 14, 32, 0, 0, time.UTC)
	changes := &comparisons{list: usecase.BranchList{
		Current: "work", Base: "main", Worktree: true, Branches: []domain.Branch{{Name: "a#b", Commits: 3, Last: last}},
	}}
	base := startServerWith(t, slog.New(slog.DiscardHandler), &projectList{changes: changes})

	want := `{"current":"work","base":"main","worktree":true,` +
		`"branches":[{"name":"a#b","commits":3,"last":"2026-12-07T14:32:00Z"}]}` + "\n"
	if status, _, body := get(t, base+"/api/projects/app/branches?base=a%23b"); status != http.StatusOK ||
		body != want || changes.base != "a#b" {
		t.Errorf("GET branches against %q = %d %s, want 200 %s", changes.base, status, body, want)
	}

	changes.list = usecase.BranchList{}

	want = `{"current":"","base":"","worktree":false,"branches":[]}` + "\n"
	if _, _, body := get(t, base+"/api/projects/app/branches"); body != want {
		t.Errorf("GET branches = %s, want no branches", body)
	}

	changes.err = errors.New("git broke")

	if status, _, _ := get(t, base+"/api/projects/app/branches"); status != http.StatusInternalServerError {
		t.Errorf("GET branches = %d, want 500", status)
	}

	changes.err = fmt.Errorf("list branches: %w", usecase.ErrProjectNotFound)

	if status, _, _ := get(t, base+"/api/projects/app/branches"); status != http.StatusNotFound {
		t.Errorf("GET branches of an unknown project = %d, want 404", status)
	}
}

func TestChangesAPIFailure(t *testing.T) {
	t.Parallel()

	var record bytes.Buffer

	changes := &comparisons{err: errors.New("git broke")}
	base := startServerWith(t, slog.New(slog.NewTextHandler(&record, nil)), &projectList{changes: changes})

	status, _, body := get(t, base+"/api/projects/app/changes")
	if status != http.StatusInternalServerError || strings.Contains(body, "git broke") ||
		!strings.Contains(record.String(), "git broke") {
		t.Errorf(
			"GET changes = %d %q, record %q, want 500 with the reason only in the record",
			status,
			body,
			record.String(),
		)
	}

	changes.err = fmt.Errorf("compare: %w", usecase.ErrProjectNotFound)

	if status, _, _ := get(t, base+"/api/projects/app/changes"); status != http.StatusNotFound {
		t.Errorf("GET changes of an unknown project = %d, want 404", status)
	}

	changes.err = fmt.Errorf("compare: %w", usecase.ErrBadCommit)

	if status, _, _ := get(t, base+"/api/projects/app/changes"); status != http.StatusBadRequest {
		t.Errorf("GET changes of a name that is not a commit = %d, want 400", status)
	}
}

// 画面を離れてやめた要求は、失敗ではないので記録しない
func TestChangesAPIIsSilentWhenTheRequestIsCanceled(t *testing.T) {
	t.Parallel()

	var record bytes.Buffer

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	changes := &comparisons{err: fmt.Errorf("compare: %w", context.Canceled)}
	w := httptest.NewRecorder()
	handleChanges(slog.New(slog.NewTextHandler(&record, nil)), http.StatusOK, changes.Read, (&projectList{}).goWork)(
		w, httptest.NewRequestWithContext(ctx, http.MethodGet, "/api/projects/app/changes", http.NoBody),
	)

	if record.Len() != 0 {
		t.Errorf("record = %q, want nothing", record.String())
	}
}

func (c *comparisons) Start(
	_ context.Context, id string, selected usecase.Selection,
) (usecase.Comparison, error) {
	c.starts = append(c.starts, id)
	c.selected = append(c.selected, selected)

	return c.found, c.err
}

func (c *comparisons) Read(
	_ context.Context, _ string, selected usecase.Selection, limit int,
) (usecase.Comparison, error) {
	c.limits = append(c.limits, limit)
	c.selected = append(c.selected, selected)

	return c.found, c.err
}

func (c *comparisons) Branches(_ context.Context, _, base string) (usecase.BranchList, error) {
	c.base = base

	return c.list, c.err
}

func (c *comparisons) WorktreeFiles(context.Context, string) (usecase.ChangedFiles, error) {
	return c.files, c.err
}

func (c *comparisons) Files(
	_ context.Context, id string, commits usecase.CommitPair,
) (usecase.ChangedFiles, error) {
	c.asked = append(c.asked, id+" "+commitsText(commits))

	return c.files, c.err
}

func (c *comparisons) Diff(
	_ context.Context, id string, commits usecase.CommitPair, path string,
) (domain.FileDiff, error) {
	c.asked = append(c.asked, strings.Join([]string{id, commitsText(commits), path}, " "))

	return c.diff, c.err
}

func commitsText(commits usecase.CommitPair) string {
	text := commits.Base + " " + commits.Head
	if commits.Worktree {
		text += " worktree"
	}

	return text
}

func (p *projectList) goWork(_ context.Context, _ string, folders []string) []string {
	return slices.DeleteFunc(
		slices.Clone(folders),
		func(folder string) bool { return !slices.Contains(p.outside, folder) },
	)
}
