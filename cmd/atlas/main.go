// Command atlas は、Go のリポジトリを可視化する画面を、自分の PC のブラウザに出す。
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

// address は、ほかの PC からつなげないように 127.0.0.1 に限る。
const address = "127.0.0.1:28527"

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

	ln, err := lc.Listen(ctx, "tcp", address)
	if err != nil {
		return fmt.Errorf("start server: %w", err)
	}

	site := url.URL{Scheme: "http", Host: address}
	fmt.Fprintln(os.Stdout, site.String())

	return web.Serve(ctx, ln)
}
