package main

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"os"
	"os/signal"
	"syscall"

	"github.com/yukihito-jokyu/atlas-tool/internal/adapter/web"
)

const loopbackAddress = "127.0.0.1:28527"

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "atlas:", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var lc net.ListenConfig

	ln, err := lc.Listen(ctx, "tcp", loopbackAddress)
	if err != nil {
		return fmt.Errorf("start server: %w", err)
	}

	site := url.URL{Scheme: "http", Host: loopbackAddress}
	fmt.Fprintln(os.Stdout, site.String())

	return web.Serve(ctx, ln)
}
