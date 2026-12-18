package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"syscall"

	"github.com/yukihito-jokyu/atlas-tool/internal/adapter/web"
)

const (
	loopbackAddress = "127.0.0.1:28527"
	anyLoopbackPort = "127.0.0.1:0"
)

// 画面は開けるので、足りなくても起動は止めない。git の外のフォルダも解析できるので、git がなくても解析はできる
var requiredTools = []struct{ command, name, lost, site string }{
	{"go", "Go", "解析", "https://go.dev/dl/"},
	{"git", "git", "GitHub からの取得と、変更の確認", "https://git-scm.com/downloads"},
}

var errUnknownOS = errors.New("no command to open a browser on this OS")

func main() {
	logger := slog.Default()

	noOpen := flag.Bool("no-open", false, "ブラウザを開かない")

	flag.Parse()

	open := openBrowser
	if *noOpen {
		open = func(string) error { return nil }
	}

	reportMissingTools(os.Stderr, exec.LookPath)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)

	err := run(ctx, logger, os.Stdout, loopbackAddress, open)

	stop()

	if err != nil {
		logger.Error("atlas failed", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, logger *slog.Logger, out io.Writer, address string, open func(site string) error) error {
	ln, err := listen(ctx, logger, address)
	if err != nil {
		return err
	}

	site := url.URL{Scheme: "http", Host: ln.Addr().String()}
	fmt.Fprintln(out, site.String())

	// ブラウザが閉じるまで戻らない OS があるので、待たずに配り始める
	go func() {
		if err := open(site.String()); err != nil {
			logger.WarnContext(ctx, "could not open browser", "error", err)
		}
	}()

	return web.Serve(ctx, logger, ln)
}

func reportMissingTools(out io.Writer, lookPath func(file string) (string, error)) {
	for _, tool := range requiredTools {
		if _, err := lookPath(tool.command); err != nil {
			fmt.Fprintf(out, "%s が見つからないので、%sができません。%s から入れてください。\n", tool.name, tool.lost, tool.site)
		}
	}
}

func listen(ctx context.Context, logger *slog.Logger, address string) (net.Listener, error) {
	var lc net.ListenConfig

	ln, err := lc.Listen(ctx, "tcp", address)
	if err == nil {
		return ln, nil
	}

	logger.InfoContext(ctx, "using another port", "address", address, "error", err)

	ln, err = lc.Listen(ctx, "tcp", anyLoopbackPort)
	if err != nil {
		return nil, fmt.Errorf("start server: %w", err)
	}

	return ln, nil
}

func openBrowser(site string) error {
	command, err := browserCommand(runtime.GOOS, site)
	if err != nil {
		return err
	}

	//nolint:gosec // 動かすのは browserCommand が選んだ OS の標準のコマンドで、引数は自分で作った URL だけ
	if err := exec.Command(command[0], command[1:]...).Run(); err != nil {
		return fmt.Errorf("open browser: %w", err)
	}

	return nil
}

func browserCommand(goos, site string) ([]string, error) {
	switch goos {
	case "darwin":
		return []string{"open", site}, nil
	case "windows":
		return []string{"rundll32", "url.dll,FileProtocolHandler", site}, nil
	case "linux", "freebsd", "netbsd", "openbsd":
		return []string{"xdg-open", site}, nil
	default:
		return nil, fmt.Errorf("%s: %w", goos, errUnknownOS)
	}
}
