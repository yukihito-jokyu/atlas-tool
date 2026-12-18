package web

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"runtime/debug"
	"strings"
	"testing"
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

	paths := []string{"/api/", "/api/missing", "/api/version/missing", "/api/instance/missing", "/api/index.html"}
	for _, path := range paths {
		status, contentType, _ := get(t, base+path)
		if status != http.StatusNotFound || contentType == "text/html" {
			t.Errorf("GET %s = %d %s, want 404 and not text/html", path, status, contentType)
		}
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
