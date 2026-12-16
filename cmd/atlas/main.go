package main

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"os"
	"os/signal"
	"syscall"

	"github.com/yukihito-jokyu/atlas-tool/internal/adapter/web"
)

const loopbackAddress = "127.0.0.1:28527"

func main() {
	logger := slog.Default()

	if err := run(logger); err != nil {
		logger.Error("atlas failed", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var lc net.ListenConfig

	ln, err := lc.Listen(ctx, "tcp", loopbackAddress)
	if err != nil {
		return fmt.Errorf("start server: %w", err)
	}

	site := url.URL{Scheme: "http", Host: loopbackAddress}
	fmt.Fprintln(os.Stdout, site.String())

	return web.Serve(ctx, logger, ln)
}
