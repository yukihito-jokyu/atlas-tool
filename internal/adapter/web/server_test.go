package web

import (
	"context"
	"io"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"regexp"
	"strings"
	"testing"
)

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
		// 外のサイトの名前を 127.0.0.1 に向け直したページから届く要求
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

func TestServeRecordsStartAndStop(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	ln := listen(t)

	var record strings.Builder

	if err := Serve(ctx, slog.New(slog.NewTextHandler(&record, nil)), ln); err != nil {
		t.Fatal(err)
	}

	started, stopped, _ := strings.Cut(record.String(), "\n")
	if !strings.Contains(started, "version=devel address="+ln.Addr().String()) ||
		!strings.Contains(stopped, "atlas stopped") {
		t.Errorf("record = %q, want start with version and address, then stop", record.String())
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

	ln := listen(t)
	ctx, cancel := context.WithCancel(t.Context())
	served := make(chan error, 1)

	go func() { served <- Serve(ctx, slog.New(slog.DiscardHandler), ln) }()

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

	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()

	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}

	contentType, _, err := mime.ParseMediaType(res.Header.Get("Content-Type"))
	if err != nil {
		t.Fatal(err)
	}

	return res.StatusCode, contentType, string(body)
}
