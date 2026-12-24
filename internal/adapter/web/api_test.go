package web

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"runtime/debug"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
	"github.com/yukihito-jokyu/atlas-tool/internal/usecase"
)

func TestVersionAPI(t *testing.T) {
	t.Parallel()

	status, contentType, body := get(t, startServer(t)+"/api/version")
	if status != http.StatusOK || contentType != "application/json" {
		t.Errorf("GET /api/version = %d %s, want 200 application/json", status, contentType)
	}

	if want := `{"version":"devel"}` + "\n"; body != want {
		t.Errorf("GET /api/version body = %q, want %q", body, want)
	}
}

func TestInstanceAPI(t *testing.T) {
	t.Parallel()

	status, contentType, body := get(t, startServer(t)+"/api/instance")
	if status != http.StatusOK || contentType != "text/plain" || body != testToken {
		t.Errorf("GET /api/instance = %d %s %q, want 200 text/plain %q", status, contentType, body, testToken)
	}
}

func TestUnknownAPI(t *testing.T) {
	t.Parallel()

	base := startServer(t)

	paths := []string{
		"/api/",
		"/api/missing",
		"/api/version/missing",
		"/api/instance/missing",
		"/api/projects/missing",
		"/api/index.html",
	}
	for _, path := range paths {
		status, contentType, _ := get(t, base+path)
		if status != http.StatusNotFound || contentType == "text/html" {
			t.Errorf("GET %s = %d %s, want 404 and not text/html", path, status, contentType)
		}
	}
}

func TestProjectsAPI(t *testing.T) {
	t.Parallel()

	tokyo := time.FixedZone("JST", 9*60*60)
	base := startServerWith(t, slog.New(slog.DiscardHandler), &projectList{summaries: []usecase.ProjectSummary{
		{
			Name: "shop-api", Location: "https://github.com/example/shop-api", State: domain.ProjectAnalyzed,
			GoVersion: "1.23.0", Files: 27, Finished: time.Date(2026, time.December, 7, 14, 32, 5, 0, tokyo),
			Stale: true,
		},
		{Name: "market-api", Location: "~/work/market-api", State: domain.ProjectNotAnalyzed},
	}})

	status, contentType, body := get(t, base+"/api/projects")
	if status != http.StatusOK || contentType != "application/json" {
		t.Errorf("GET /api/projects = %d %s, want 200 application/json", status, contentType)
	}

	want := `{"projects":[` +
		`{"name":"shop-api","location":"https://github.com/example/shop-api","state":"analyzed",` +
		`"goVersion":"1.23.0","files":27,"finished":"2026-12-07T14:32:05+09:00","stale":true},` +
		`{"name":"market-api","location":"~/work/market-api","state":"notAnalyzed",` +
		`"goVersion":"","files":0,"finished":""}` +
		`]}` + "\n"
	if body != want {
		t.Errorf("GET /api/projects body = %s, want %s", body, want)
	}
}

// ANA-24。git を使えない理由は、プロジェクトごとに返す。使えるときと、わからないときは空にする。
func TestGitAPI(t *testing.T) {
	t.Parallel()

	base := startServerWith(t, slog.New(slog.DiscardHandler), &projectList{git: map[string]usecase.GitProblem{
		"app": usecase.GitUsable, "draft": usecase.GitOutside, "draft-2": usecase.GitMissing,
	}})

	for id, want := range map[string]string{
		"app":     `{"problem":""}`,
		"draft":   `{"problem":"outsideGit"}`,
		"draft-2": `{"problem":"noGit"}`,
	} {
		status, contentType, body := get(t, base+"/api/projects/"+id+"/git")
		if status != http.StatusOK || contentType != "application/json" || body != want+"\n" {
			t.Errorf(
				"GET /api/projects/%s/git = %d %s %s, want 200 application/json %s",
				id,
				status,
				contentType,
				body,
				want,
			)
		}
	}

	if status, _, _ := get(t, base+"/api/projects/unknown/git"); status != http.StatusNotFound {
		t.Errorf("GET /api/projects/unknown/git = %d, want 404", status)
	}
}

// DIR-01。パッケージの図と、選んだパッケージを直すと影響を受けるパッケージを返す
func TestPackagesAPI(t *testing.T) {
	t.Parallel()

	view := usecase.PackageView{
		Map: domain.PackageMap{
			Packages: []domain.PackageSize{
				{Package: domain.Package{Path: "m/api", Dir: "api"}, Files: 1, Functions: 2},
				{
					Package: domain.Package{Path: "m/model", Dir: "model"}, Files: 2, Functions: 3,
					TestFiles: 1, TestImports: []string{"m/api"},
				},
			},
			Imports: []domain.PackageImport{{From: "m/api", To: "m/model"}},
		},
		Selected: "m/model",
		Impacts: []domain.Impact[domain.Package, domain.Import]{
			{Target: domain.Package{Path: "m/api", Dir: "api"}, Depth: 1, Links: []domain.Import{{File: "api/api.go"}}},
		},
	}
	projects := &projectList{packages: map[string]usecase.PackageView{"app": view}}
	base := startServerWith(t, slog.New(slog.DiscardHandler), projects)

	status, contentType, body := get(t, base+"/api/projects/app/packages?package=m%2Fmodel")
	want := `{"packages":[` +
		`{"path":"m/api","dir":"api","files":1,"functions":2,"testFiles":0,"testImports":[]},` +
		`{"path":"m/model","dir":"model","files":2,"functions":3,"testFiles":1,"testImports":["m/api"]}],` +
		`"imports":[{"from":"m/api","to":"m/model"}],` +
		`"selected":"m/model",` +
		`"impacts":[{"path":"m/api","depth":1}]}` + "\n"

	if status != http.StatusOK || contentType != "application/json" || body != want {
		t.Errorf("GET packages = %d %s %s, want 200 application/json %s", status, contentType, body, want)
	}

	if !slices.Equal(projects.selected, []string{"m/model"}) {
		t.Errorf("selected = %v, want [m/model]", projects.selected)
	}

	if status, _, _ := get(t, base+"/api/projects/unknown/packages"); status != http.StatusNotFound {
		t.Errorf("GET /api/projects/unknown/packages = %d, want 404", status)
	}
}

func TestPackagesAPIWithoutPackages(t *testing.T) {
	t.Parallel()

	projects := &projectList{packages: map[string]usecase.PackageView{"app": {}}}
	base := startServerWith(t, slog.New(slog.DiscardHandler), projects)

	want := `{"packages":[],"imports":[],"selected":"","impacts":[]}` + "\n"
	if _, _, body := get(t, base+"/api/projects/app/packages"); body != want {
		t.Errorf("GET packages body = %q, want %q", body, want)
	}
}

// NAV-04。解析結果がまだないときは、画面が未解析だと分かるように 409 で理由を返す
func TestPackagesAPIWithoutAnalysis(t *testing.T) {
	t.Parallel()

	base := startServerWith(t, slog.New(slog.DiscardHandler), &projectList{
		packagesErr: fmt.Errorf("read packages of app: %w", usecase.ErrNotAnalyzed),
	})

	status, contentType, body := get(t, base+"/api/projects/app/packages")
	if want := `{"problem":"notAnalyzed"}` + "\n"; status != http.StatusConflict ||
		contentType != "application/json" || body != want {
		t.Errorf("GET packages = %d %s %q, want 409 application/json %q", status, contentType, body, want)
	}
}

func TestPackagesAPIFailure(t *testing.T) {
	t.Parallel()

	var record strings.Builder

	base := startServerWith(t, slog.New(slog.NewTextHandler(&record, nil)), &projectList{
		packagesErr: errors.New("decode: unexpected EOF"),
	})

	status, _, body := get(t, base+"/api/projects/app/packages")
	if want := "Internal Server Error\n"; status != http.StatusInternalServerError || body != want {
		t.Errorf("GET packages = %d %q, want 500 %q", status, body, want)
	}

	if want := "unexpected EOF"; !strings.Contains(record.String(), want) {
		t.Errorf("record = %q, want %q", record.String(), want)
	}
}

// DIR-02。フォルダとファイルの木に出すファイルを返す
func TestFilesAPI(t *testing.T) {
	t.Parallel()

	projects := &projectList{files: map[string][]domain.FileSize{"app": {
		{File: domain.File{Path: "api/api.go", Package: "m/api"}, Functions: 2, Users: 1},
		{File: domain.File{Path: "api/api_test.go", Package: "m/api"}, Functions: 1},
	}, "empty": nil}}
	base := startServerWith(t, slog.New(slog.DiscardHandler), projects)

	status, contentType, body := get(t, base+"/api/projects/app/files")
	want := `{"files":[{"path":"api/api.go","test":false,"functions":2},` +
		`{"path":"api/api_test.go","test":true,"functions":1}],"mostUsed":"api/api.go"}` + "\n"

	if status != http.StatusOK || contentType != "application/json" || body != want {
		t.Errorf("GET files = %d %s %s, want 200 application/json %s", status, contentType, body, want)
	}

	if _, _, body := get(t, base+"/api/projects/empty/files"); body != `{"files":[],"mostUsed":""}`+"\n" {
		t.Errorf("GET files of a project without files = %q, want no files", body)
	}

	if status, _, _ := get(t, base+"/api/projects/unknown/files"); status != http.StatusNotFound {
		t.Errorf("GET /api/projects/unknown/files = %d, want 404", status)
	}
}

func TestFilesAPIWithoutAnalysis(t *testing.T) {
	t.Parallel()

	base := startServerWith(t, slog.New(slog.DiscardHandler), &projectList{
		filesErr: fmt.Errorf("read files of app: %w", usecase.ErrNotAnalyzed),
	})

	status, _, body := get(t, base+"/api/projects/app/files")
	if want := `{"problem":"notAnalyzed"}` + "\n"; status != http.StatusConflict || body != want {
		t.Errorf("GET files = %d %q, want 409 %q", status, body, want)
	}
}

func TestFilesAPIFailure(t *testing.T) {
	t.Parallel()

	var record strings.Builder

	base := startServerWith(t, slog.New(slog.NewTextHandler(&record, nil)), &projectList{
		filesErr: errors.New("decode: unexpected EOF"),
	})

	status, _, body := get(t, base+"/api/projects/app/files")
	if want := "Internal Server Error\n"; status != http.StatusInternalServerError || body != want {
		t.Errorf("GET files = %d %q, want 500 %q", status, body, want)
	}

	if want := "unexpected EOF"; !strings.Contains(record.String(), want) {
		t.Errorf("record = %q, want %q", record.String(), want)
	}
}

func TestProjectsAPIWithoutProjects(t *testing.T) {
	t.Parallel()

	if _, _, body := get(t, startServer(t)+"/api/projects"); body != `{"projects":[]}`+"\n" {
		t.Errorf("GET /api/projects body = %q, want an empty list", body)
	}
}

func TestProjectsAPIFailure(t *testing.T) {
	t.Parallel()

	var record strings.Builder

	base := startServerWith(t, slog.New(slog.NewTextHandler(&record, nil)), &projectList{
		err: errors.New("read /store/projects.gob: unsupported save format version 1"),
	})

	status, _, body := get(t, base+"/api/projects")
	if want := "Internal Server Error\n"; status != http.StatusInternalServerError || body != want {
		t.Errorf("GET /api/projects = %d %q, want 500 %q", status, body, want)
	}

	if want := "unsupported save format version 1"; !strings.Contains(record.String(), want) {
		t.Errorf("record = %q, want %q", record.String(), want)
	}
}

func TestAddProjectAPI(t *testing.T) {
	t.Parallel()

	projects := &projectList{added: "app"}
	base := startServerWith(t, slog.New(slog.DiscardHandler), projects)

	status, contentType, body := post(
		t,
		base+"/api/projects",
		`{"location":"github.com/o/app","branch":"dev","skip":["vendor/"]}`,
		nil,
	)
	if status != http.StatusCreated || contentType != "application/json" {
		t.Errorf("POST /api/projects = %d %s, want 201 application/json", status, contentType)
	}

	if want := `{"name":"app"}` + "\n"; body != want {
		t.Errorf("POST /api/projects body = %q, want %q", body, want)
	}

	if want := []string{"github.com/o/app", "dev", "vendor/"}; !slices.Equal(projects.adding, want) {
		t.Errorf("added %q, want %q", projects.adding, want)
	}
}

func TestAddProjectAPIReasons(t *testing.T) {
	t.Parallel()

	tests := []struct {
		err  error
		want string
	}{
		{fmt.Errorf("add /src/app: %w", usecase.ErrFolderNotFound), "notFound"},
		{fmt.Errorf("add /src/app: %w", domain.ErrNoGoMod), "noGoMod"},
		{fmt.Errorf("add /src/app: %w", usecase.ErrRegistered), "registered"},
		{fmt.Errorf("add repository: %w", domain.ErrNotGitHubURL), "badUrl"},
		{fmt.Errorf("add repository: %w", domain.ErrCredentialsInURL), "credentials"},
		{fmt.Errorf("add o/app: %w", usecase.ErrRepoRegistered), "repoRegistered"},
		{fmt.Errorf("add o/app: %w", usecase.ErrRepoNoGoMod), "repoNoGoMod"},
		{fmt.Errorf("add o/app: clone: %w", domain.ErrRepoUnreachable), "unreachable"},
		{fmt.Errorf("add o/app: clone: %w", domain.ErrBranchNotFound), "noBranch"},
		{fmt.Errorf("add o/app: clone: %w", domain.ErrOffline), "offline"},
		{fmt.Errorf("add o/app: clone: %w", domain.ErrNoGit), "noGit"},
		{fmt.Errorf("add o/app: %w", usecase.ErrFetchTimeout), "timeout"},
		{fmt.Errorf("add o/app: clone: %w", domain.ErrFetchFailed), "fetchFailed"},
	}
	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			t.Parallel()

			base := startServerWith(t, slog.New(slog.DiscardHandler), &projectList{addErr: tt.err})

			status, contentType, body := post(t, base+"/api/projects", `{"location":"/src/app","skip":[]}`, nil)
			if status != http.StatusUnprocessableEntity || contentType != "application/json" {
				t.Errorf("POST /api/projects = %d %s, want 422 application/json", status, contentType)
			}

			if want := `{"problem":"` + tt.want + `"}` + "\n"; body != want {
				t.Errorf("POST /api/projects body = %q, want %q", body, want)
			}
		})
	}
}

func TestAddProjectAPIRefusesBrokenRequest(t *testing.T) {
	t.Parallel()

	projects := &projectList{}
	base := startServerWith(t, slog.New(slog.DiscardHandler), projects)

	tooLarge := strings.Repeat(" ", maxAddRequest) + "{}"
	for _, body := range []string{"", "{", `{"location":1}`, `{"location":"/a"} {}`, tooLarge} {
		if status, _, _ := post(t, base+"/api/projects", body, nil); status != http.StatusBadRequest {
			t.Errorf("POST /api/projects %.20q = %d, want 400", body, status)
		}
	}

	if projects.adding != nil {
		t.Errorf("added %q, want nothing", projects.adding)
	}
}

func TestAddProjectAPIFailure(t *testing.T) {
	t.Parallel()

	var record strings.Builder

	base := startServerWith(t, slog.New(slog.NewTextHandler(&record, nil)), &projectList{
		addErr: errors.New("replace /store/projects.gob: disk full"),
	})

	status, _, body := post(t, base+"/api/projects", `{"location":"/src/app"}`, nil)
	if want := "Internal Server Error\n"; status != http.StatusInternalServerError || body != want {
		t.Errorf("POST /api/projects = %d %q, want 500 %q", status, body, want)
	}

	if want := "disk full"; !strings.Contains(record.String(), want) {
		t.Errorf("record = %q, want %q", record.String(), want)
	}
}

func TestAddProjectAPIOnlyFromTheSameSite(t *testing.T) {
	t.Parallel()

	tests := []struct {
		site  string
		want  int
		added bool
	}{
		{"same-origin", http.StatusCreated, true},
		{"cross-site", http.StatusForbidden, false},
	}
	for _, tt := range tests {
		t.Run(tt.site, func(t *testing.T) {
			t.Parallel()

			projects := &projectList{added: "app"}
			base := startServerWith(t, slog.New(slog.DiscardHandler), projects)

			status, _, _ := post(
				t,
				base+"/api/projects",
				`{"location":"/src/app"}`,
				http.Header{"Sec-Fetch-Site": {tt.site}},
			)
			if status != tt.want || (projects.adding != nil) != tt.added {
				t.Errorf("POST from %s = %d, added %q, want %d", tt.site, status, projects.adding, tt.want)
			}
		})
	}
}

// PRJ-12。外すと 204 を返し、登録していないプロジェクトには 404 を返す。ほかのサイトからは外せない。
func TestRemoveProjectAPI(t *testing.T) {
	t.Parallel()

	projects := &projectList{registered: []string{"shop api"}}
	base := startServerWith(t, slog.New(slog.DiscardHandler), projects)

	tests := []struct {
		path, site string
		want       int
	}{
		{"/api/projects/shop%20api", "cross-site", http.StatusForbidden},
		{"/api/projects/shop%20api", "same-origin", http.StatusNoContent},
		{"/api/projects/missing", "same-origin", http.StatusNotFound},
	}
	for _, tt := range tests {
		status, _, body := remove(t, base+tt.path, tt.site)
		if status != tt.want || (status == http.StatusNoContent && body != "") {
			t.Errorf("DELETE %s from %s = %d %q, want %d", tt.path, tt.site, status, body, tt.want)
		}
	}

	if want := []string{"shop api"}; !slices.Equal(projects.removed, want) {
		t.Errorf("removed %v, want %v", projects.removed, want)
	}
}

func TestRemoveProjectAPIFailure(t *testing.T) {
	t.Parallel()

	var record strings.Builder

	base := startServerWith(t, slog.New(slog.NewTextHandler(&record, nil)), &projectList{
		removeErr: errors.New("remove /store/repos/shop-api: permission denied"),
	})

	status, _, body := remove(t, base+"/api/projects/shop-api", "same-origin")
	if want := "Internal Server Error\n"; status != http.StatusInternalServerError || body != want {
		t.Errorf("DELETE = %d %q, want 500 %q", status, body, want)
	}

	if want := "permission denied"; !strings.Contains(record.String(), want) {
		t.Errorf("record = %q, want %q", record.String(), want)
	}
}

func TestAPIFailure(t *testing.T) {
	t.Parallel()

	var record strings.Builder

	res := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/broken", http.NoBody)
	writeJSON(res, req, slog.New(slog.NewTextHandler(&record, nil)), http.StatusOK, func() {})

	if want := "Internal Server Error\n"; res.Code != http.StatusInternalServerError || res.Body.String() != want {
		t.Errorf("response = %d %q, want 500 %q", res.Code, res.Body, want)
	}

	if want := `path=/api/broken error="json: unsupported type: func()"`; !strings.Contains(record.String(), want) {
		t.Errorf("record = %q, want %q", record.String(), want)
	}
}

// ANA-11、ANA-19。解析を始めると、終わるのを待たずに、今の段階と、終わった段階の数と、終わるまでの見込みを返す。
func TestStartAnalysisAPI(t *testing.T) {
	t.Parallel()

	tokyo := time.FixedZone("JST", 9*60*60)
	projects := &projectList{runs: map[string]usecase.AnalysisRun{
		"shop-api": {
			State:    domain.ProjectAnalyzing,
			Branch:   "main",
			Started:  time.Date(2026, time.December, 7, 14, 31, 0, 0, tokyo),
			Previous: time.Date(2026, time.December, 6, 9, 5, 0, 0, tokyo),
			Progress: domain.Progress{Stage: domain.StageTraceCalls, Files: 27, Functions: 58},
			Estimate: domain.Estimate{Percent: 64, Remaining: 25500 * time.Millisecond},
		},
	}}
	base := startServerWith(t, slog.New(slog.DiscardHandler), projects)
	want := `{"state":"analyzing","stage":"traceCalls","branch":"main","started":"2026-12-07T14:31:00+09:00",` +
		`"reason":"","failed":"","previous":"2026-12-06T09:05:00+09:00","files":27,"functions":58,"calls":0,` +
		`"percent":64,"remaining":26}` + "\n"

	status, contentType, body := post(t, base+"/api/projects/shop-api/analysis", "", nil)
	if status != http.StatusAccepted || contentType != "application/json" || body != want {
		t.Errorf("POST /api/projects/shop-api/analysis = %d %s %s, want 202 application/json %s",
			status, contentType, body, want)
	}

	if !slices.Equal(projects.started, []string{"shop-api"}) {
		t.Errorf("started %q, want shop-api", projects.started)
	}

	status, _, body = get(t, base+"/api/projects/shop-api/analysis")
	if status != http.StatusOK || body != want {
		t.Errorf("GET /api/projects/shop-api/analysis = %d %s, want 200 %s", status, body, want)
	}

	if len(projects.started) != 1 {
		t.Errorf("GET started %q, want no new analysis", projects.started)
	}
}

// ANA-20。やめると、やめた後の様子を返す。
func TestCancelAnalysisAPI(t *testing.T) {
	t.Parallel()

	projects := &projectList{runs: map[string]usecase.AnalysisRun{
		"shop-api": {State: domain.ProjectAnalyzing, Progress: domain.Progress{Stage: domain.StageTraceCalls}},
	}}
	base := startServerWith(t, slog.New(slog.DiscardHandler), projects)
	want := `{"state":"analyzed","stage":"","branch":"","started":"","reason":"","failed":"","previous":"",` +
		`"files":0,"functions":0,"calls":0,"percent":0,"remaining":0}` + "\n"

	status, contentType, body := post(t, base+"/api/projects/shop-api/analysis/cancel", "", nil)
	if status != http.StatusOK || contentType != "application/json" || body != want {
		t.Errorf("POST /api/projects/shop-api/analysis/cancel = %d %s %s, want 200 application/json %s",
			status, contentType, body, want)
	}

	if !slices.Equal(projects.canceled, []string{"shop-api"}) {
		t.Errorf("canceled %q, want shop-api", projects.canceled)
	}

	if status, _, _ := post(t, base+"/api/projects/missing/analysis/cancel", "", nil); status != http.StatusNotFound {
		t.Errorf("POST cancel of an unknown project = %d, want 404", status)
	}
}

func TestAnalysisAPIOutsideAnalysis(t *testing.T) {
	t.Parallel()

	base := startServerWith(t, slog.New(slog.DiscardHandler), &projectList{runs: map[string]usecase.AnalysisRun{
		"done": {State: domain.ProjectAnalyzed},
		"new":  {State: domain.ProjectNotAnalyzed},
	}})

	for id, state := range map[string]string{"done": "analyzed", "new": "notAnalyzed"} {
		want := `{"state":"` + state + `","stage":"","branch":"","started":"","reason":"","failed":"","previous":"",` +
			`"files":0,"functions":0,"calls":0,` +
			`"percent":0,"remaining":0}` + "\n"
		if status, _, body := get(t, base+"/api/projects/"+id+"/analysis"); status != http.StatusOK || body != want {
			t.Errorf("GET %s = %d %s, want 200 %s", id, status, body, want)
		}
	}
}

// ANA-13。失敗の理由は名前で返し、エラーの文は返さない。
func TestFailedAnalysisAPI(t *testing.T) {
	t.Parallel()

	tokyo := time.FixedZone("JST", 9*60*60)
	failed := time.Date(2026, time.December, 8, 9, 12, 0, 0, tokyo)
	previous := time.Date(2026, time.December, 7, 14, 32, 0, 0, tokyo)
	secret := errors.New("read /home/me/shop-api/go.mod: token=hunter2")

	reasons := map[string]error{
		"noGoMod":         fmt.Errorf("analyze p: %w in /home/me/shop-api", domain.ErrNoGoMod),
		"noGo":            fmt.Errorf("analyze p: %w", domain.ErrNoGo),
		"noGit":           fmt.Errorf("analyze p: branch main: %w", domain.ErrNoGit),
		"noBranch":        fmt.Errorf("analyze p: branch main: %w", domain.ErrBranchNotFound),
		"partialClone":    fmt.Errorf("write out main: %w", domain.ErrPartialClone),
		"nothingReadable": fmt.Errorf("analyze p: %w", domain.ErrNothingReadable),
		"stopped":         usecase.ErrStopped,
		"unreachable":     fmt.Errorf("analyze p: fetch p: %w", domain.ErrRepoUnreachable),
		"offline":         fmt.Errorf("analyze p: fetch p: %w", domain.ErrOffline),
		"timeout":         fmt.Errorf("analyze p: fetch p: %w", usecase.ErrFetchTimeout),
		"fetchFailed":     fmt.Errorf("analyze p: fetch p: %w", domain.ErrFetchFailed),
		"other":           fmt.Errorf("analyze p: %w", secret),
	}

	runs := map[string]usecase.AnalysisRun{}
	for name, err := range reasons {
		runs[name] = usecase.AnalysisRun{
			State: domain.ProjectFailed, Branch: "main", Started: failed.Add(-time.Minute), Failed: failed,
			Previous: previous, Err: err, Progress: domain.Progress{Stage: domain.StageReadFiles},
		}
	}

	runs["restarted"] = usecase.AnalysisRun{State: domain.ProjectFailed, Err: usecase.ErrStopped}

	base := startServerWith(t, slog.New(slog.DiscardHandler), &projectList{runs: runs})

	for name := range reasons {
		want := `{"state":"failed","stage":"","branch":"main","started":"","reason":"` + name + `",` +
			`"failed":"2026-12-08T09:12:00+09:00","previous":"2026-12-07T14:32:00+09:00",` +
			`"files":0,"functions":0,"calls":0,` +
			`"percent":0,"remaining":0}` + "\n"
		if status, _, body := get(t, base+"/api/projects/"+name+"/analysis"); status != http.StatusOK || body != want {
			t.Errorf("GET %s = %d %s, want 200 %s", name, status, body, want)
		}
	}

	want := `{"state":"failed","stage":"","branch":"","started":"","reason":"stopped","failed":"","previous":"",` +
		`"files":0,"functions":0,"calls":0,` +
		`"percent":0,"remaining":0}` + "\n"
	if status, _, body := get(t, base+"/api/projects/restarted/analysis"); status != http.StatusOK || body != want {
		t.Errorf("GET restarted = %d %s, want 200 %s", status, body, want)
	}
}

func TestAnalysisAPIOfUnknownProject(t *testing.T) {
	t.Parallel()

	base := startServerWith(t, slog.New(slog.DiscardHandler), &projectList{})

	if status, _, _ := post(t, base+"/api/projects/missing/analysis", "", nil); status != http.StatusNotFound {
		t.Errorf("POST = %d, want 404", status)
	}

	if status, _, _ := get(t, base+"/api/projects/missing/analysis"); status != http.StatusNotFound {
		t.Errorf("GET = %d, want 404", status)
	}
}

func TestAnalysisAPIFailure(t *testing.T) {
	t.Parallel()

	var record strings.Builder

	base := startServerWith(t, slog.New(slog.NewTextHandler(&record, nil)), &projectList{
		analysisErr: errors.New("read /store/projects.gob: unsupported save format version 1"),
	})

	for _, method := range []string{http.MethodGet, http.MethodPost} {
		req, err := http.NewRequestWithContext(t.Context(), method, base+"/api/projects/p1/analysis", http.NoBody)
		if err != nil {
			t.Fatal(err)
		}

		status, _, body := do(t, req)
		if want := "Internal Server Error\n"; status != http.StatusInternalServerError || body != want {
			t.Errorf("%s = %d %q, want 500 %q", method, status, body, want)
		}
	}

	if want := "unsupported save format version 1"; !strings.Contains(record.String(), want) {
		t.Errorf("record = %q, want %q", record.String(), want)
	}
}

func TestDisplayVersion(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		info *debug.BuildInfo
		ok   bool
		want string
	}{
		{"released", &debug.BuildInfo{Main: debug.Module{Version: "v1.2.3"}}, true, "v1.2.3"},
		{"devel", &debug.BuildInfo{Main: debug.Module{Version: "(devel)"}}, true, "devel"},
		{"empty", &debug.BuildInfo{}, true, "devel"},
		{"no build info", nil, false, "devel"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := displayVersion(tt.info, tt.ok); got != tt.want {
				t.Errorf("displayVersion() = %q, want %q", got, tt.want)
			}
		})
	}
}

type projectList struct {
	settings       map[string]usecase.ProjectSettings
	settingsErr    error
	summaries      []usecase.ProjectSummary
	err            error
	added          string
	addErr         error
	adding         []string
	runs           map[string]usecase.AnalysisRun
	analysisErr    error
	started        []string
	canceled       []string
	git            map[string]usecase.GitProblem
	registered     []string
	removed        []string
	removeErr      error
	packages       map[string]usecase.PackageView
	packagesErr    error
	selected       []string
	files          map[string][]domain.FileSize
	filesErr       error
	overviews      map[string]usecase.Overview
	overviewErr    error
	code           map[string]usecase.Code
	codeErrs       map[string]error
	fileMaps       map[string]usecase.FileView
	fileMapErr     error
	mapped         []string
	functionMaps   map[string]usecase.FunctionView
	functionMapErr error
	chosen         []usecase.FunctionChoice
	limits         []int
	entries        map[string]usecase.EntryView
	entryErr       error
	entryChoices   []usecase.EntryChoice
	tours          map[string][]domain.TourFile
	tourErr        error
	names          map[string]usecase.Names
	namesErr       error
	searches       map[string]usecase.CodeSearch
	searched       []string
	// outside は、GoWork が返すフォルダ。
	outside   []string
	searchErr error
	// searching を決めると、SearchCode は、要求がやめられるまで返らない
	searching     chan struct{}
	searchStopped chan struct{}
	changes       *comparisons
	hotspots      map[string][]domain.Hotspot
	hotspotsErr   error
	since         []time.Time
	marks         []domain.Mark
	markErr       error
	read          []string
	readErr       error
	orders        map[string]domain.TourOrder
	orderErr      error
	rules         map[string]usecase.Rules
	rulesErr      error
}

func (p *projectList) Marked(id string, scope domain.MarkScope) ([]domain.Mark, error) {
	if !slices.Contains(p.registered, id) {
		return nil, fmt.Errorf("read marks of %s: %w", id, usecase.ErrProjectNotFound)
	}

	return domain.MarkedIn(p.marks, scope), p.markErr
}

func (p *projectList) Mark(id string, mark domain.Mark, checked bool) error {
	if !slices.Contains(p.registered, id) {
		return fmt.Errorf("mark %s: %w", id, usecase.ErrProjectNotFound)
	}

	if p.markErr != nil {
		return p.markErr
	}

	p.marks = domain.WithMark(p.marks, mark, checked)

	return nil
}

func (p *projectList) Files(id string) ([]domain.FileSize, error) {
	if p.filesErr != nil {
		return nil, p.filesErr
	}

	files, ok := p.files[id]
	if !ok {
		return nil, fmt.Errorf("read files of %s: %w", id, usecase.ErrProjectNotFound)
	}

	return files, nil
}

func (p *projectList) Packages(id, selected string) (usecase.PackageView, error) {
	p.selected = append(p.selected, selected)

	if p.packagesErr != nil {
		return usecase.PackageView{}, p.packagesErr
	}

	view, ok := p.packages[id]
	if !ok {
		return usecase.PackageView{}, fmt.Errorf("read packages of %s: %w", id, usecase.ErrProjectNotFound)
	}

	return view, nil
}

func (p *projectList) Git(_ context.Context, id string) (usecase.GitProblem, error) {
	problem, ok := p.git[id]
	if !ok {
		return usecase.GitUsable, fmt.Errorf("find project %s: %w", id, usecase.ErrProjectNotFound)
	}

	return problem, nil
}

func (p *projectList) List() ([]usecase.ProjectSummary, error) {
	return p.summaries, p.err
}

func (p *projectList) Add(_ context.Context, location, branch string, skip []string) (string, error) {
	p.adding = append([]string{location, branch}, skip...)

	return p.added, p.addErr
}

func (p *projectList) Settings(id string) (usecase.ProjectSettings, error) {
	settings, ok := p.settings[id]
	if !ok {
		return usecase.ProjectSettings{}, fmt.Errorf("find project %s: %w", id, usecase.ErrProjectNotFound)
	}

	return settings, nil
}

func (p *projectList) SaveSettings(id string, settings usecase.ProjectSettings) error {
	if p.settingsErr != nil {
		return p.settingsErr
	}

	if _, ok := p.settings[id]; !ok {
		return fmt.Errorf("save settings of %s: %w", id, usecase.ErrProjectNotFound)
	}

	p.settings[id] = settings

	return nil
}

func (p *projectList) Remove(id string) error {
	if p.removeErr != nil {
		return p.removeErr
	}

	if !slices.Contains(p.registered, id) {
		return fmt.Errorf("remove %s: %w", id, usecase.ErrProjectNotFound)
	}

	p.removed = append(p.removed, id)

	return nil
}

func (p *projectList) Start(id string) (usecase.AnalysisRun, error) {
	p.started = append(p.started, id)

	return p.Progress(id)
}

func (p *projectList) Cancel(id string) (usecase.AnalysisRun, error) {
	p.canceled = append(p.canceled, id)

	if run, ok := p.runs[id]; ok && run.State == domain.ProjectAnalyzing {
		p.runs[id] = usecase.AnalysisRun{State: domain.ProjectAnalyzed}
	}

	return p.Progress(id)
}

func (p *projectList) Progress(id string) (usecase.AnalysisRun, error) {
	if p.analysisErr != nil {
		return usecase.AnalysisRun{}, p.analysisErr
	}

	run, ok := p.runs[id]
	if !ok {
		return usecase.AnalysisRun{}, fmt.Errorf("find project %s: %w", id, usecase.ErrProjectNotFound)
	}

	return run, nil
}

func post(t *testing.T, url, body string, headers http.Header) (int, string, string) {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}

	req.Header = headers.Clone()
	if req.Header == nil {
		req.Header = http.Header{}
	}

	req.Header.Set("Content-Type", "application/json")

	return do(t, req)
}

func remove(t *testing.T, url, site string) (int, string, string) {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodDelete, url, http.NoBody)
	if err != nil {
		t.Fatal(err)
	}

	req.Header.Set("Sec-Fetch-Site", site)

	return do(t, req)
}
