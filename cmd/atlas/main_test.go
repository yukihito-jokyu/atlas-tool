package main

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
)

var errNoBrowser = errors.New("no browser")

func TestRunOpensPrintedURL(t *testing.T) {
	t.Parallel()

	address := freeAddress(t)

	printed, opened := startRun(t, address, nil)

	if printed != "http://"+address {
		t.Errorf("printed %q, want http://%s", printed, address)
	}

	if opened != printed {
		t.Errorf("opened %q, want printed %q", opened, printed)
	}

	assertServes(t, printed)
}

func TestRunUsesFreePortWhenBusy(t *testing.T) {
	t.Parallel()

	busy := listenLoopback(t)

	printed, opened := startRun(t, busy.Addr().String(), nil)

	site, err := url.Parse(printed)
	if err != nil {
		t.Fatal(err)
	}

	if site.Hostname() != "127.0.0.1" || site.Host == busy.Addr().String() {
		t.Errorf("printed %q, want 127.0.0.1 with a port other than busy %s", printed, busy.Addr())
	}

	if opened != printed {
		t.Errorf("opened %q, want printed %q", opened, printed)
	}

	assertServes(t, printed)
}

func TestRunServesWhenBrowserFails(t *testing.T) {
	t.Parallel()

	printed, _ := startRun(t, freeAddress(t), errNoBrowser)

	assertServes(t, printed)
}

func TestBrowserCommand(t *testing.T) {
	t.Parallel()

	const site = "http://127.0.0.1:28527"

	tests := []struct {
		goos string
		want []string
	}{
		{"darwin", []string{"open", site}},
		{"linux", []string{"xdg-open", site}},
		{"windows", []string{"rundll32", "url.dll,FileProtocolHandler", site}},
	}
	for _, tt := range tests {
		t.Run(tt.goos, func(t *testing.T) {
			t.Parallel()

			got, err := browserCommand(tt.goos, site)
			if err != nil || !slices.Equal(got, tt.want) {
				t.Errorf("browserCommand(%q) = %q, %v, want %q", tt.goos, got, err, tt.want)
			}
		})
	}

	t.Run("unknown", func(t *testing.T) {
		t.Parallel()

		if got, err := browserCommand("plan9", site); err == nil {
			t.Errorf("browserCommand(plan9) = %q, want error", got)
		}
	})
}

// startRun は run を動かし、端末に出た URL と、開こうとした URL を返す。
func startRun(t *testing.T, address string, openErr error) (string, string) {
	t.Helper()

	ctx, cancel := context.WithCancel(t.Context())
	out, printer := io.Pipe()
	opened := make(chan string, 1)
	done := make(chan error, 1)

	open := func(site string) error {
		opened <- site

		return openErr
	}

	go func() {
		err := run(ctx, slog.New(slog.DiscardHandler), printer, address, open)
		printer.CloseWithError(err)

		done <- err
	}()

	t.Cleanup(func() {
		cancel()

		if err := <-done; err != nil {
			t.Errorf("run: %v", err)
		}
	})

	line := make([]byte, 64)

	n, err := out.Read(line)
	if err != nil {
		t.Fatal(err)
	}

	return strings.TrimSpace(string(line[:n])), <-opened
}

func assertServes(t *testing.T, site string) {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, site+"/", http.NoBody)
	if err != nil {
		t.Fatal(err)
	}

	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()

	if res.StatusCode != http.StatusOK {
		t.Errorf("GET %s/ = %d, want 200", site, res.StatusCode)
	}
}

func freeAddress(t *testing.T) string {
	t.Helper()

	ln := listenLoopback(t)
	address := ln.Addr().String()

	if err := ln.Close(); err != nil {
		t.Fatal(err)
	}

	return address
}

func listenLoopback(t *testing.T) net.Listener {
	t.Helper()

	var lc net.ListenConfig

	ln, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { ln.Close() })

	return ln
}
