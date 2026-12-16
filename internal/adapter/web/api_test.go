package web

import (
	"net/http"
	"runtime/debug"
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

func TestUnknownAPI(t *testing.T) {
	t.Parallel()

	base := startServer(t)

	for _, path := range []string{"/api/", "/api/missing", "/api/version/missing", "/api/index.html"} {
		status, contentType, _ := get(t, base+path)
		if status != http.StatusNotFound || contentType == "text/html" {
			t.Errorf("GET %s = %d %s, want 404 and not text/html", path, status, contentType)
		}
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
