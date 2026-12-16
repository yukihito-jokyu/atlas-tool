// Package web は、web/ で作った画面をブラウザに配る。
package web

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"time"
)

const readHeaderTimeout = 5 * time.Second

//go:embed dist
var dist embed.FS

// Serve は、ctx が切れるまで ln で画面を配る。ctx が切れて止まったときは nil を返す。
func Serve(ctx context.Context, ln net.Listener) error {
	site, err := fs.Sub(dist, "dist")
	if err != nil {
		return fmt.Errorf("open embedded site: %w", err)
	}

	srv := &http.Server{
		Handler:           http.FileServerFS(site),
		ReadHeaderTimeout: readHeaderTimeout,
	}

	// Shutdown は、ブラウザが先に張っただけの接続も待つので、Ctrl-C ですぐに終わらない
	stop := context.AfterFunc(ctx, func() { srv.Close() })
	defer stop()

	if err := srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve site: %w", err)
	}

	return nil
}
