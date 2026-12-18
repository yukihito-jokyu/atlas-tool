package web

import (
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"runtime/debug"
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
	base := startServerWith(t, slog.New(slog.DiscardHandler), projectList{summaries: []usecase.ProjectSummary{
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

	base := startServerWith(t, slog.New(slog.NewTextHandler(&record, nil)), projectList{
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

func TestAPIFailure(t *testing.T) {
	t.Parallel()

	var record strings.Builder

	res := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/broken", http.NoBody)
	writeJSON(res, req, slog.New(slog.NewTextHandler(&record, nil)), func() {})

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

// projectList は、プロジェクトの一覧を作る usecase の代わり。
type projectList struct {
	summaries []usecase.ProjectSummary
	err       error
}

func (p projectList) List() ([]usecase.ProjectSummary, error) {
	return p.summaries, p.err
}
