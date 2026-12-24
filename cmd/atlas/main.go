package main

import (
	"context"
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"sync"
	"syscall"
	"time"

	"github.com/yukihito-jokyu/atlas-tool/internal/adapter/atlasyml"
	"github.com/yukihito-jokyu/atlas-tool/internal/adapter/git"
	"github.com/yukihito-jokyu/atlas-tool/internal/adapter/gosource"
	"github.com/yukihito-jokyu/atlas-tool/internal/adapter/store"
	"github.com/yukihito-jokyu/atlas-tool/internal/adapter/web"
	"github.com/yukihito-jokyu/atlas-tool/internal/usecase"
)

const (
	loopbackAddress = "127.0.0.1:28527"
	anyLoopbackPort = "127.0.0.1:0"
	// 記録したポートを、応答しないプログラムがふさいでいても、起動を待たせない長さ
	probeTimeout = 2 * time.Second
	openWait     = 2 * time.Second
	// atlas が解析のために、自分を子のプロセスとして起動するときのコマンド。利用者が使うものではない
	analyzeCommand = "analyze-apart"
)

// 画面は開けるので、足りなくても起動は止めない。git の外のフォルダも解析できるので、git がなくても解析はできる
var requiredTools = []struct{ command, name, lost, site string }{
	{"go", "Go", "解析", "https://go.dev/dl/"},
	{"git", "git", "GitHub からの取得と、変更の確認", "https://git-scm.com/downloads"},
}

type place struct {
	address string
	saved   *store.Store
	load    usecase.LoadFunc
}

var errUnknownOS = errors.New("no command to open a browser on this OS")

func main() {
	logger := slog.Default()

	if len(os.Args) > 1 && os.Args[1] == analyzeCommand {
		if err := gosource.ServeApart(context.Background(), os.Stdin, os.Stdout); err != nil {
			logger.Error("analysis process failed", "error", err)
			os.Exit(1)
		}

		return
	}

	noOpen := flag.Bool("no-open", false, "ブラウザを開かない")
	dir := flag.String("dir", "", "保存先のフォルダ（省略すると利用者の設定のフォルダの下）")

	flag.Parse()

	if *dir == "" {
		var err error
		if *dir, err = store.DefaultDir(); err != nil {
			logger.Error("atlas failed", "error", err)
			os.Exit(1)
		}
	}

	open := openBrowser
	if *noOpen {
		open = func(string) error { return nil }
	}

	reportMissingTools(os.Stderr, exec.LookPath)

	// 端末を閉じたときも、解析を止めて後片付けをしてから終わる。nohup で動かしたときは、端末を閉じても動き続ける
	signals := []os.Signal{os.Interrupt, syscall.SIGTERM}
	if !signal.Ignored(syscall.SIGHUP) {
		signals = append(signals, syscall.SIGHUP)
	}

	ctx, stop := signal.NotifyContext(context.Background(), signals...)

	// やめた解析の計算とメモリを残さないように、解析は自分を子のプロセスとして起動して動かす
	self, err := os.Executable()

	var saved *store.Store
	if err == nil {
		saved, err = store.Open(*dir)
	}

	if err == nil {
		err = run(ctx, logger, os.Stdout, place{loopbackAddress, saved, gosource.LoadApart(self, analyzeCommand)}, open)
	}

	stop()

	if err != nil {
		logger.Error("atlas failed", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, logger *slog.Logger, out io.Writer, at place, open func(site string) error) error {
	if site, ok := runningSite(ctx, at.saved); ok {
		fmt.Fprintln(out, site.String())

		// ブラウザが閉じるまで戻らない OS があるので、開き始める間だけ待って終わる。開くコマンドは、終わった後も残る
		opened := make(chan error, 1)

		go func() { opened <- open(site.String()) }()

		select {
		case err := <-opened:
			if err != nil {
				logger.WarnContext(ctx, "could not open browser", "error", err)
			}

		case <-time.After(openWait):
		case <-ctx.Done():
		}

		return nil
	}

	ln, err := listen(ctx, logger, at.address)
	if err != nil {
		return err
	}

	token := rand.Text()
	if err := at.saved.SaveInstance(store.Instance{Address: ln.Addr().String(), Token: token}); err != nil {
		ln.Close()

		return fmt.Errorf("record running atlas: %w", err)
	}

	site := url.URL{Scheme: "http", Host: ln.Addr().String()}
	fmt.Fprintln(out, site.String())

	// ブラウザが閉じるまで戻らない OS があるので、待たずに配り始める
	go func() {
		if err := open(site.String()); err != nil {
			logger.WarnContext(ctx, "could not open browser", "error", err)
		}
	}()

	// 動いている atlas の一時のフォルダを消さないように、ほかに動いている atlas がないと確かめた後で片付ける
	if err := at.saved.RemoveTemp(); err != nil {
		logger.WarnContext(ctx, "could not remove temporary folder", "error", err)
	}

	load, analyzer := usecase.OneAtATime(at.load), gosource.Version()
	analyses := usecase.NewAnalyzeUsecase(
		at.saved,
		load,
		usecase.Git{Commit: git.Commit, Branch: git.BranchCommit, Export: git.Export, Update: git.Update},
		analyzer,
		time.Now,
	)

	// 一覧を読める前に入れないと、止められた解析が一瞬、解析済みか未解析と出る
	if err := analyses.RestoreStopped(); err != nil {
		logger.WarnContext(ctx, "could not restore stopped analyses", "error", err)
	}

	worktrees := git.NewWorktrees(at.saved.TempDir())
	changes := usecase.NewCompareUsecase(
		at.saved,
		load,
		usecase.ComparisonGit{
			Current: git.CurrentBranch, Default: git.DefaultBranch, Head: git.CurrentTip, Tip: git.BranchTip,
			Branches: git.Branches, Commits: git.CommitsBetween,
			Changes: git.BranchChanges, Diff: git.BranchDiff, Uncommitted: git.Uncommitted, Export: git.Export,
			Worktree: worktrees,
		},
		analyzer,
		time.Now,
	)

	projects := usecase.NewProjectsUsecase(
		at.saved,
		gosource.FindGoMod,
		usecase.ProjectGit{
			Clone: git.Clone, CheckRepository: git.CheckRepository, ChangeCounts: git.ChangeCounts,
			OpenCommit: func(ctx context.Context, dir, commit string) (usecase.CommitFiles, error) {
				return git.OpenCommit(ctx, dir, commit)
			},
		},
		userHome(),
		usecase.ProjectRuns{AnalysisRuns: analyses, Comparisons: changes},
	)

	// 解析の git も端末から切り離して動かすので、止めるときは、解析を止めて一時のフォルダを消し終えるまで待つ
	working, stop := context.WithCancel(ctx)

	var worked sync.WaitGroup

	worked.Go(func() {
		analyses.Work(working, func(id string, err error) {
			logger.ErrorContext(ctx, "analysis failed", "project", id, "error", err)
		})
	})
	worked.Go(func() {
		changes.Work(working, func(id string, err error) {
			logger.ErrorContext(ctx, "comparison failed", "project", id, "error", err)
		})
	})

	served := web.Serve(working, logger, ln, token, web.API{
		Projects: projects, Analyses: analyses, Names: projects, CodeSearcher: projects, Entries: projects,
		Changes:  changes,
		Hotspots: projects,
		Tours:    projects,
		Rules:    usecase.NewRulesUsecase(projects, atlasyml.Parse, atlasyml.Format),
		Marks:    projects,
		GoWork:   gosource.OutsideWorkspace,
		Settings: projects,
	})

	stop()
	worked.Wait()
	worktrees.Close()

	return served
}

func userHome() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}

	return home
}

// 落ちた atlas の記録が残っていることも、そのポートを別の保存先の atlas が使っていることもあるので、印で確かめる。
func runningSite(ctx context.Context, saved *store.Store) (*url.URL, bool) {
	instance, err := saved.Instance()
	if err != nil {
		return nil, false
	}

	// 記録の中身をそのままブラウザに渡さないように、この PC のアドレスとして読めるものだけを使う
	address, err := netip.ParseAddrPort(instance.Address)
	if err != nil || !address.Addr().IsLoopback() {
		return nil, false
	}

	site := &url.URL{Scheme: "http", Host: address.String()}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, site.JoinPath("api", "instance").String(), http.NoBody)
	if err != nil {
		return nil, false
	}

	client := http.Client{Timeout: probeTimeout}

	res, err := client.Do(req)
	if err != nil {
		return nil, false
	}
	defer res.Body.Close()

	body, err := io.ReadAll(io.LimitReader(res.Body, int64(len(instance.Token))+1))
	if err != nil || res.StatusCode != http.StatusOK || string(body) != instance.Token {
		return nil, false
	}

	return site, true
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
