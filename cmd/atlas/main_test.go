package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yukihito-jokyu/atlas-tool/internal/adapter/gosource"
	"github.com/yukihito-jokyu/atlas-tool/internal/adapter/store"
	"github.com/yukihito-jokyu/atlas-tool/internal/adapter/web"
	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
	"github.com/yukihito-jokyu/atlas-tool/internal/usecase"
)

var (
	errNoBrowser = errors.New("no browser")
	errNotFound  = errors.New("not found")
)

// プロキシの設定があると、0.0.0.0 などへの問い合わせがプロキシに向かい、テストが確かめたい相手に届かない。
// net/http はこの値をプロセスで一度しか読まないので、t.Setenv ではなく、テストを始める前に消す
func TestMain(m *testing.M) {
	proxies := []string{
		"HTTP_PROXY",
		"http_proxy",
		"HTTPS_PROXY",
		"https_proxy",
		"NO_PROXY",
		"no_proxy",
		"REQUEST_METHOD",
	}
	for _, name := range proxies {
		if err := os.Unsetenv(name); err != nil {
			panic(err)
		}
	}

	m.Run()
}

func TestRunOpensPrintedURL(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	printed, opened := startRunIn(t, dir, anyLoopbackPort, nil)

	if opened != printed {
		t.Errorf("opened %q, want printed %q", opened, printed)
	}

	assertServesStore(t, printed, dir)
	assertServes(t, printed)
}

func TestRunListsSavedProjects(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	saved := openStore(t, dir)

	err := saved.SaveProjects([]domain.Project{
		{ID: "shop-api", Dir: "/src/shop-api", URL: "https://github.com/example/shop-api"},
		{ID: "market-api", Dir: "/src/market-api"},
	})
	if err != nil {
		t.Fatal(err)
	}

	err = saved.SaveAnalysis("shop-api", &domain.Analysis{
		GoVersion: "1.27.0",
		Finished:  time.Date(2026, time.December, 7, 5, 32, 0, 0, time.UTC),
		Files:     []domain.File{{Path: "main.go"}, {Path: "main_test.go"}},
	})
	if err != nil {
		t.Fatal(err)
	}

	site, _ := startRunIn(t, dir, anyLoopbackPort, nil)

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, site+"/api/projects", http.NoBody)
	if err != nil {
		t.Fatal(err)
	}

	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()

	var got web.ProjectsResponse
	if err := json.NewDecoder(res.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}

	want := []web.ProjectItem{
		{
			Name: "shop-api", Location: "https://github.com/example/shop-api", State: "analyzed",
			GoVersion: "1.27.0", Files: 2, Finished: "2026-12-07T05:32:00Z",
		},
		{Name: "market-api", Location: "/src/market-api", State: "notAnalyzed"},
	}
	if !slices.Equal(got.Projects, want) {
		t.Errorf("GET /api/projects = %+v, want %+v", got.Projects, want)
	}
}

// NAV-04。解析結果がまだないプロジェクトの図を求めても、500 番台でなく、未解析だと分かる応答を返す
func TestRunAnswersPackagesWithoutAnalysis(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	if err := openStore(t, dir).SaveProjects([]domain.Project{{ID: "market-api", Dir: "/src/market-api"}}); err != nil {
		t.Fatal(err)
	}

	site, _ := startRunIn(t, dir, anyLoopbackPort, nil)

	for path, want := range map[string]string{
		"/api/projects/market-api/packages": "409 {\"problem\":\"notAnalyzed\"}\n",
		"/api/projects/unknown/packages":    "404 404 page not found\n",
	} {
		if got := getText(t, site+path); got != want {
			t.Errorf("GET %s = %q, want %q", path, got, want)
		}
	}
}

// ANA-24。git の外のフォルダも追加でき、変更の確認と注意するファイルで git を使えない理由を返す。
// 一時のフォルダがどこかのリポジトリの下にあっても、その外と見るよう、探すのを一時のフォルダで止める。
func TestRunAddsFolderAndListsIt(t *testing.T) {
	repo := filepath.Join(t.TempDir(), "shop-api")
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(repo))

	mod := filepath.Join(repo, "app", "go.mod")

	if err := os.MkdirAll(filepath.Dir(mod), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(mod, []byte("module example.com/app\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	site, _ := startRun(t, anyLoopbackPort, nil)
	add := `{"location":` + strconv.Quote(repo) + `,"skip":["vendor/"]}`

	for _, want := range []int{http.StatusCreated, http.StatusUnprocessableEntity} {
		if got := postJSON(t, site+"/api/projects", add); got != want {
			t.Errorf("POST /api/projects = %d, want %d", got, want)
		}
	}

	got := listProjects(t, site)

	want := []web.ProjectItem{{Name: "shop-api", Location: shownLocation(t, repo), State: "notAnalyzed"}}
	if !slices.Equal(got, want) {
		t.Errorf("GET /api/projects = %+v, want %+v", got, want)
	}

	var git web.GitResponse

	readJSON(t, site+"/api/projects/shop-api/git", &git)

	if git.Problem != "outsideGit" {
		t.Errorf("GET /api/projects/shop-api/git = %+v, want outsideGit", git)
	}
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

func TestRunAgainOpensRunningAtlas(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		address string
	}{
		{"default port", anyLoopbackPort},
		{"free port taken instead of busy one", listenLoopback(t).Addr().String()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			dir := t.TempDir()
			running, _ := startRunIn(t, dir, tt.address, nil)

			// 2 度目も同じポートを頼む。番号 0 で起動したときは、動いている atlas が受け取ったポートを頼む
			again := tt.address
			if again == anyLoopbackPort {
				again = strings.TrimPrefix(running, "http://")
			}

			printed, opened := runAgain(t, dir, again)

			if printed != running || opened != running {
				t.Errorf("printed %q and opened %q, want running %q", printed, opened, running)
			}
		})
	}
}

func TestRunAgainEndsWhileBrowserIsOpen(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	running, _ := startRunIn(t, dir, anyLoopbackPort, nil)

	browserClosed := make(chan struct{})

	t.Cleanup(func() { close(browserClosed) })

	open := func(string) error {
		<-browserClosed

		return nil
	}

	var out strings.Builder

	at := place{anyLoopbackPort, openStore(t, dir), gosource.LoadWithProgress}
	done := make(chan error, 1)

	go func() { done <- run(t.Context(), slog.New(slog.DiscardHandler), &out, at, open) }()

	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}

	case <-time.After(5 * time.Second):
		t.Fatal("run waited for the browser to close, want it to return")
	}

	if printed := strings.TrimSpace(out.String()); printed != running {
		t.Errorf("printed %q, want running %q", printed, running)
	}
}

func TestRunStartsWhenRecordedAtlasIsGone(t *testing.T) {
	t.Parallel()

	other, _ := startRun(t, anyLoopbackPort, nil)
	answering := answeringToken(t, "token")

	tests := []struct {
		name     string
		instance store.Instance
	}{
		{"closed port", store.Instance{Address: closedAddress(t), Token: "token"}},
		{"atlas of another folder", store.Instance{Address: strings.TrimPrefix(other, "http://"), Token: "token"}},
		{"not an address", store.Instance{Address: "example.com:80", Token: "token"}},
		// 0.0.0.0 はループバックではないが、つなぐとこの PC に届く。判定を外すと、印を返す相手を開いてしまう
		{"not loopback", store.Instance{Address: "0.0.0.0:" + answering.Port(), Token: "token"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			dir := t.TempDir()
			if err := openStore(t, dir).SaveInstance(tt.instance); err != nil {
				t.Fatal(err)
			}

			printed, opened := startRunIn(t, dir, anyLoopbackPort, nil)
			if recorded := "http://" + tt.instance.Address; printed == recorded {
				t.Errorf("printed %q, want a new atlas, not the recorded one", printed)
			}

			if opened != printed {
				t.Errorf("opened %q, want printed %q", opened, printed)
			}

			assertServesStore(t, printed, dir)

			again, _ := runAgain(t, dir, anyLoopbackPort)
			if again != printed {
				t.Errorf("run again printed %q, want the new atlas %q", again, printed)
			}
		})
	}
}

func TestRunStartsInCopiedFolder(t *testing.T) {
	t.Parallel()

	original, copied := t.TempDir(), t.TempDir()
	running, _ := startRunIn(t, original, anyLoopbackPort, nil)

	if err := os.CopyFS(copied, os.DirFS(original)); err != nil {
		t.Fatal(err)
	}

	printed, _ := startRunIn(t, copied, anyLoopbackPort, nil)
	if printed == running {
		t.Errorf("printed %q, want a new atlas, not the original", printed)
	}

	assertServesStore(t, printed, copied)
}

func TestRunAgainThroughLinkOpensRunningAtlas(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	dir := filepath.Join(tmp, "store")
	running, _ := startRunIn(t, dir, anyLoopbackPort, nil)

	if err := os.Symlink(dir, filepath.Join(tmp, "link")); err != nil {
		t.Fatal(err)
	}

	printed, opened := runAgain(t, filepath.Join(tmp, "link"), anyLoopbackPort)
	if printed != running || opened != running {
		t.Errorf("printed %q and opened %q, want running %q", printed, opened, running)
	}
}

func TestRunAgainWithOtherCaseOpensRunningAtlas(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	running, _ := startRunIn(t, filepath.Join(tmp, "store"), anyLoopbackPort, nil)

	if _, err := os.Stat(filepath.Join(tmp, "STORE")); err != nil {
		t.Skip("the file system tells upper and lower case apart")
	}

	printed, opened := runAgain(t, filepath.Join(tmp, "STORE"), anyLoopbackPort)
	if printed != running || opened != running {
		t.Errorf("printed %q and opened %q, want running %q", printed, opened, running)
	}
}

func TestRunStartsWhenRecordIsBroken(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "instance.gob"), []byte("broken"), 0o600); err != nil {
		t.Fatal(err)
	}

	printed, _ := startRunIn(t, dir, anyLoopbackPort, nil)
	assertServesStore(t, printed, dir)

	if again, _ := runAgain(t, dir, anyLoopbackPort); again != printed {
		t.Errorf("run again printed %q, want the new atlas %q", again, printed)
	}
}

func TestRunServesWhenBrowserFails(t *testing.T) {
	t.Parallel()

	printed, _ := startRun(t, anyLoopbackPort, errNoBrowser)

	assertServes(t, printed)
}

func TestRunIsNotReachableFromOtherHosts(t *testing.T) {
	t.Parallel()

	others := otherHostAddresses(t)

	host, _, err := net.SplitHostPort(loopbackAddress)
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name    string
		address string
	}{
		{"default host", net.JoinHostPort(host, "0")},
		{"busy port", listenLoopback(t).Addr().String()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			printed, _ := startRun(t, tt.address, nil)

			site, err := url.Parse(printed)
			if err != nil {
				t.Fatal(err)
			}

			// 届かないアドレスは、断られずに待たされることがある。待たされたものも、つながらなかったとする。
			d := net.Dialer{Timeout: time.Second}

			var dials sync.WaitGroup

			for _, other := range others {
				dials.Go(func() {
					address := net.JoinHostPort(other, site.Port())
					if conn, err := d.DialContext(t.Context(), "tcp", address); err == nil {
						conn.Close()
						t.Errorf("connected to %s while serving %s, want refused", address, printed)
					}
				})
			}

			dials.Wait()
		})
	}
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

func TestReportMissingTools(t *testing.T) {
	t.Parallel()

	const (
		noGo  = "Go が見つからないので、解析ができません。https://go.dev/dl/ から入れてください。\n"
		noGit = "git が見つからないので、GitHub からの取得と、変更の確認ができません。https://git-scm.com/downloads から入れてください。\n"
	)

	tests := []struct {
		name    string
		missing []string
		want    string
	}{
		{"none", nil, ""},
		{"go", []string{"go"}, noGo},
		{"git", []string{"git"}, noGit},
		{"both", []string{"go", "git"}, noGo + noGit},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			lookPath := func(name string) (string, error) {
				if slices.Contains(tt.missing, name) {
					return "", errNotFound
				}

				return "/bin/" + name, nil
			}

			var out strings.Builder

			reportMissingTools(&out, lookPath)

			if out.String() != tt.want {
				t.Errorf("printed %q, want %q", out.String(), tt.want)
			}
		})
	}
}

func startRun(t *testing.T, address string, openErr error) (string, string) {
	t.Helper()

	return startRunIn(t, t.TempDir(), address, openErr)
}

func startRunIn(t *testing.T, dir, address string, openErr error) (string, string) {
	t.Helper()

	printed, opened, _ := startRunWith(t, dir, address, openErr, gosource.LoadWithProgress)

	return printed, opened
}

// startRunWith は、run を動かし、端末に出した URL、ブラウザで開いた URL、run を止めて戻るのを待つ関数を返す。
// 止めていなければ、テストが終わるときに止める。
func startRunWith(
	t *testing.T, dir, address string, openErr error, load usecase.LoadFunc,
) (string, string, func()) {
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
		err := run(ctx, slog.New(slog.DiscardHandler), printer, place{address, openStore(t, dir), load}, open)
		printer.CloseWithError(err)

		done <- err
	}()

	stop := sync.OnceFunc(func() {
		cancel()

		if err := <-done; err != nil {
			t.Errorf("run: %v", err)
		}
	})
	t.Cleanup(stop)

	line := make([]byte, 64)

	n, err := out.Read(line)
	if err != nil {
		t.Fatal(err)
	}

	return strings.TrimSpace(string(line[:n])), <-opened, stop
}

func postJSON(t *testing.T, target, body string) int {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, target, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}

	req.Header.Set("Content-Type", "application/json")

	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()

	return res.StatusCode
}

// CI では一時フォルダがホームの下にあり、一覧はそれを ~ から書く
func shownLocation(t *testing.T, dir string) string {
	t.Helper()

	home, err := os.UserHomeDir()
	if err != nil {
		return dir
	}

	rel, err := filepath.Rel(home, dir)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return dir
	}

	return "~" + string(filepath.Separator) + rel
}

func listProjects(t *testing.T, site string) []web.ProjectItem {
	t.Helper()

	var got web.ProjectsResponse

	readJSON(t, site+"/api/projects", &got)

	return got.Projects
}

// getText は、状態の番号と本文を「409 本文」の形で返す。
func getText(t *testing.T, address string) string {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, address, http.NoBody)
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

	return strconv.Itoa(res.StatusCode) + " " + string(body)
}

func readJSON(t *testing.T, address string, body any) {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, address, http.NoBody)
	if err != nil {
		t.Fatal(err)
	}

	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()

	if err := json.NewDecoder(res.Body).Decode(body); err != nil {
		t.Fatal(err)
	}
}

func openStore(t *testing.T, dir string) *store.Store {
	t.Helper()

	saved, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}

	return saved
}

func runAgain(t *testing.T, dir, address string) (string, string) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	var out strings.Builder

	opened := make(chan string, 1)
	open := func(site string) error {
		opened <- site

		return nil
	}

	at := place{address, openStore(t, dir), gosource.LoadWithProgress}
	if err := run(ctx, slog.New(slog.DiscardHandler), &out, at, open); err != nil {
		t.Fatal(err)
	}

	if ctx.Err() != nil {
		t.Fatal("run kept serving, want it to return after opening the running atlas")
	}

	select {
	case site := <-opened:
		return strings.TrimSpace(out.String()), site
	default:
		return strings.TrimSpace(out.String()), ""
	}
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

// assertServesStore は、site が dir の保存先の atlas を配っていることを、その atlas が記録した印で確かめる。
// 古い記録の場所や、ほかの atlas の場所を出したときは、印が合わないか、つながらない。
func assertServesStore(t *testing.T, site, dir string) {
	t.Helper()

	instance, err := openStore(t, dir).Instance()
	if err != nil {
		t.Fatal(err)
	}

	if want := "http://" + instance.Address; site != want {
		t.Errorf("site %q, want the recorded atlas %q", site, want)
	}

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, site+"/api/instance", http.NoBody)
	if err != nil {
		t.Fatal(err)
	}

	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Errorf("GET %s/api/instance: %v, want the atlas of the store", site, err)

		return
	}
	defer res.Body.Close()

	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}

	if res.StatusCode != http.StatusOK || string(body) != instance.Token {
		t.Errorf("GET %s/api/instance = %d with another token, want the token the store recorded", site, res.StatusCode)
	}
}

// closedAddress は、閉じたばかりのポートを返す。ほかのものがすぐ取り直すこともある。
func closedAddress(t *testing.T) string {
	t.Helper()

	ln := listenLoopback(t)
	if err := ln.Close(); err != nil {
		t.Fatal(err)
	}

	return ln.Addr().String()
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

func otherHostAddresses(t *testing.T) []string {
	t.Helper()

	interfaces, err := net.Interfaces()
	if err != nil {
		t.Fatal(err)
	}

	var others []string

	for _, i := range interfaces {
		if i.Flags&net.FlagLoopback != 0 {
			continue
		}

		addresses, err := i.Addrs()
		if err != nil {
			t.Fatal(err)
		}

		for _, a := range addresses {
			ip, ok := a.(*net.IPNet)
			if !ok {
				continue
			}

			other := ip.IP.String()
			if ip.IP.IsLinkLocalUnicast() {
				other += "%" + i.Name
			}

			others = append(others, other)
		}
	}

	if len(others) == 0 {
		t.Skip("no address other than loopback")
	}

	return others
}

// answeringToken は、ループバックで待ち受け、/api/instance に token を返す相手を立てる。
func answeringToken(t *testing.T, token string) *url.URL {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if _, err := io.WriteString(w, token); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(server.Close)

	site, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}

	return site
}
