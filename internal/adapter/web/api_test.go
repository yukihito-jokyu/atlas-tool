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
		},
		{Name: "market-api", Location: "~/work/market-api", State: domain.ProjectNotAnalyzed},
	}})

	status, contentType, body := get(t, base+"/api/projects")
	if status != http.StatusOK || contentType != "application/json" {
		t.Errorf("GET /api/projects = %d %s, want 200 application/json", status, contentType)
	}

	want := `{"projects":[` +
		`{"name":"shop-api","location":"https://github.com/example/shop-api","state":"analyzed",` +
		`"goVersion":"1.23.0","files":27,"finished":"2026-12-07T14:32:05+09:00"},` +
		`{"name":"market-api","location":"~/work/market-api","state":"notAnalyzed",` +
		`"goVersion":"","files":0,"finished":""}` +
		`]}` + "\n"
	if body != want {
		t.Errorf("GET /api/projects body = %s, want %s", body, want)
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
	summaries []usecase.ProjectSummary
	err       error
	added     string
	addErr    error
	adding    []string
}

func (p *projectList) List() ([]usecase.ProjectSummary, error) {
	return p.summaries, p.err
}

func (p *projectList) Add(_ context.Context, location, branch string, skip []string) (string, error) {
	p.adding = append([]string{location, branch}, skip...)

	return p.added, p.addErr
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
