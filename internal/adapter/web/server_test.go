package web

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const testToken = "token"

func TestServe(t *testing.T) {
	t.Parallel()

	base := startServer(t)

	status, contentType, page := get(t, base+"/")
	if status != http.StatusOK || contentType != "text/html" {
		t.Fatalf("GET / = %d %s, want 200 text/html", status, contentType)
	}

	assets := []struct {
		name        string
		link        *regexp.Regexp
		contentType string
	}{
		{"js", regexp.MustCompile(`<script [^>]*src="([^"]+)"`), "text/javascript"},
		{"css", regexp.MustCompile(`<link rel="stylesheet" [^>]*href="([^"]+)"`), "text/css"},
	}
	for _, tt := range assets {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			link := tt.link.FindStringSubmatch(page)
			if link == nil {
				t.Fatalf("no %s link in page:\n%s", tt.name, page)
			}

			status, contentType, _ := get(t, base+link[1])
			if status != http.StatusOK || contentType != tt.contentType {
				t.Errorf("GET %s = %d %s, want 200 %s", link[1], status, contentType, tt.contentType)
			}
		})
	}

	t.Run("missing path", func(t *testing.T) {
		t.Parallel()

		if status, _, _ := get(t, base+"/missing"); status != http.StatusNotFound {
			t.Errorf("GET /missing = %d, want 404", status)
		}
	})
}

func TestServeRefusesOtherHosts(t *testing.T) {
	t.Parallel()

	base := startServer(t)
	port := strings.TrimPrefix(base, "http://127.0.0.1:")

	tests := []struct {
		host string
		want int
	}{
		{"127.0.0.1:" + port, http.StatusOK},
		{"localhost:" + port, http.StatusOK},
		{"attacker.example:" + port, http.StatusForbidden},
		{"0.0.0.0:" + port, http.StatusForbidden},
		{"localhost:1", http.StatusForbidden},
		{"localhost", http.StatusForbidden},
	}
	for _, tt := range tests {
		for _, path := range []string{"/", "/api/version"} {
			t.Run(tt.host+path, func(t *testing.T) {
				t.Parallel()

				req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, base+path, http.NoBody)
				if err != nil {
					t.Fatal(err)
				}

				req.Host = tt.host

				res, err := http.DefaultClient.Do(req)
				if err != nil {
					t.Fatal(err)
				}
				defer res.Body.Close()

				if res.StatusCode != tt.want {
					t.Errorf("GET %s with Host %s = %d, want %d", path, tt.host, res.StatusCode, tt.want)
				}
			})
		}
	}
}

func TestServeRefusesOtherSites(t *testing.T) {
	t.Parallel()

	base := startServer(t)
	port := strings.TrimPrefix(base, "http://127.0.0.1:")

	tests := []struct {
		name    string
		method  string
		headers http.Header
		refused bool
	}{
		{"cross-site fetch", http.MethodPost, http.Header{"Sec-Fetch-Site": {"cross-site"}}, true},
		{"same-site fetch", http.MethodPost, http.Header{"Sec-Fetch-Site": {"same-site"}}, true},
		{"other origin", http.MethodPost, http.Header{"Origin": {"https://attacker.example"}}, true},
		{"other port", http.MethodPost, http.Header{"Origin": {"http://127.0.0.1:1"}}, true},
		{"same origin fetch", http.MethodPost, http.Header{"Sec-Fetch-Site": {"same-origin"}}, false},
		{"same origin", http.MethodPost, http.Header{"Origin": {"http://127.0.0.1:" + port}}, false},
		{"no browser", http.MethodPost, nil, false},
		{
			"cross-site read",
			http.MethodGet,
			http.Header{"Sec-Fetch-Site": {"cross-site"}, "Origin": {"https://attacker.example"}},
			false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			req, err := http.NewRequestWithContext(t.Context(), tt.method, base+"/api/version", http.NoBody)
			if err != nil {
				t.Fatal(err)
			}

			req.Header = tt.headers.Clone()

			res, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()

			if got := res.StatusCode == http.StatusForbidden; got != tt.refused {
				t.Errorf("%s with %v = %d, refused %v, want %v", tt.method, tt.headers, res.StatusCode, got, tt.refused)
			}

			if v := res.Header.Get("Access-Control-Allow-Origin"); v != "" {
				t.Errorf("Access-Control-Allow-Origin = %q, want none", v)
			}
		})
	}
}

func TestServeRecordsStartAndStop(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	ln := listen(t)

	var record strings.Builder

	empty := &projectList{}
	logger := slog.New(slog.NewTextHandler(&record, nil))

	api := API{empty, empty, empty, empty, nil, &comparisons{}, empty, empty, empty, empty, empty.goWork, empty}
	if err := Serve(ctx, logger, ln, testToken, api); err != nil {
		t.Fatal(err)
	}

	started, stopped, _ := strings.Cut(record.String(), "\n")
	if !strings.Contains(started, "version=devel address="+ln.Addr().String()) ||
		!strings.Contains(stopped, "atlas stopped") {
		t.Errorf("record = %q, want start with version and address, then stop", record.String())
	}
}

// 取得の途中で止めると、取得を止めて作りかけのフォルダを消し終えるまで、atlas が終わらないことを確かめる
func TestServeStopsAddingAndWaitsForItWhenStopped(t *testing.T) {
	t.Parallel()

	adding := &blockingAdd{started: make(chan struct{})}
	ln := listen(t)
	ctx, cancel := context.WithCancel(t.Context())
	served := make(chan error, 1)

	var record strings.Builder

	go func() {
		logger := slog.New(slog.NewTextHandler(&record, nil))
		served <- Serve(ctx, logger, ln, testToken, API{
			adding, adding, adding, adding, nil, &comparisons{}, adding, adding, adding, adding, adding.goWork, adding,
		})
	}()

	go func() {
		req, err := http.NewRequestWithContext(
			t.Context(), http.MethodPost, "http://"+ln.Addr().String()+"/api/projects",
			strings.NewReader(`{"location":"https://github.com/o/app"}`),
		)
		if err != nil {
			return
		}

		if res, err := http.DefaultClient.Do(req); err == nil {
			res.Body.Close()
		}
	}()

	<-adding.started
	cancel()

	if err := <-served; err != nil {
		t.Fatal(err)
	}

	if !adding.finished.Load() {
		t.Error("Serve returned before the add stopped")
	}

	// 止めたのは失敗ではないので、記録しない
	if strings.Contains(record.String(), "api failed") {
		t.Errorf("record = %q, want no failure", record.String())
	}
}

func listen(t *testing.T) net.Listener {
	t.Helper()

	var lc net.ListenConfig

	ln, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	return ln
}

func startServer(t *testing.T) string {
	t.Helper()

	return startServerWith(t, slog.New(slog.DiscardHandler), &projectList{})
}

func startServerWith(t *testing.T, logger *slog.Logger, projects *projectList) string {
	t.Helper()

	ln := listen(t)
	ctx, cancel := context.WithCancel(t.Context())
	served := make(chan error, 1)

	go func() {
		api := API{
			projects,
			projects,
			projects,
			projects,
			projects,
			projects.changes,
			projects,
			projects,
			projects,
			projects,
			projects.goWork,
			projects,
		}
		served <- Serve(ctx, logger, ln, testToken, api)
	}()

	t.Cleanup(func() {
		cancel()

		if err := <-served; err != nil {
			t.Errorf("Serve after cancel = %v, want nil", err)
		}
	})

	return "http://" + ln.Addr().String()
}

func get(t *testing.T, url string) (int, string, string) {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, http.NoBody)
	if err != nil {
		t.Fatal(err)
	}

	return do(t, req)
}

func do(t *testing.T, req *http.Request) (int, string, string) {
	t.Helper()

	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()

	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}

	// 204 には中身も種類もない
	if res.StatusCode == http.StatusNoContent {
		return res.StatusCode, "", string(body)
	}

	contentType, _, err := mime.ParseMediaType(res.Header.Get("Content-Type"))
	if err != nil {
		t.Fatal(err)
	}

	return res.StatusCode, contentType, string(body)
}

// 止められるまで返らず、止められても後片付けに少しかかる Add
type blockingAdd struct {
	projectList

	started  chan struct{}
	finished atomic.Bool
}

func (b *blockingAdd) Add(ctx context.Context, _, _ string, _ []string) (string, error) {
	close(b.started)
	<-ctx.Done()
	time.Sleep(100 * time.Millisecond)
	b.finished.Store(true)

	return "", fmt.Errorf("add: %w", ctx.Err())
}
