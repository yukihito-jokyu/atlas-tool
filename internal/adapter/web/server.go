package web

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"time"
)

const readHeaderTimeout = 5 * time.Second

//go:embed dist
var dist embed.FS

// Serve は、ctx が切れるまで ln で画面と API を配る。ctx が切れて止まったときは nil を返す。
func Serve(ctx context.Context, logger *slog.Logger, ln net.Listener) error {
	site, err := fs.Sub(dist, "dist")
	if err != nil {
		return fmt.Errorf("open embedded site: %w", err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/version", handleVersion(logger))
	mux.Handle("/api/", http.NotFoundHandler())
	mux.Handle("/", http.FileServerFS(site))

	srv := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: readHeaderTimeout,
	}

	// Shutdown は、ブラウザが先に張っただけの接続も待つので、Ctrl-C ですぐに終わらない
	stop := context.AfterFunc(ctx, func() { srv.Close() })
	defer stop()

	logger.InfoContext(ctx, "atlas started", "version", currentVersion(), "address", ln.Addr())

	if err := srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve site: %w", err)
	}

	logger.InfoContext(ctx, "atlas stopped")

	return nil
}
