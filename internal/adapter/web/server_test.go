package web

import (
	"context"
	"io"
	"mime"
	"net"
	"net/http"
	"regexp"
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

func startServer(t *testing.T) string {
	t.Helper()

	var lc net.ListenConfig

	ln, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	served := make(chan error, 1)

	go func() { served <- Serve(ctx, ln) }()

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
