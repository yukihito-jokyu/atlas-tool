package git

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// 取得が止まらずに返ってくるかを見る長さ。止まれば、テスト全体の時間切れまで待たずに落とす
const cloneReturns = 10 * time.Second

func TestCloneGetsTheDefaultBranchWithItsHistoryAndOtherBranches(t *testing.T) {
	t.Parallel()

	remote := newRemote(t)
	dir := t.TempDir()

	if err := Clone(t.Context(), fileURL(remote), "", dir); err != nil {
		t.Fatal(err)
	}

	if got := strings.TrimSpace(gitOutput(t, dir, "branch", "--show-current")); got != "main" {
		t.Errorf("branch = %q, want main", got)
	}

	// 注意するファイル（HOT-03）は履歴を、変更の確認（DIF-01）はほかのブランチを使う
	if got := strings.TrimSpace(gitOutput(t, dir, "rev-list", "--count", "HEAD")); got != "2" {
		t.Errorf("commits = %s, want 2", got)
	}

	if got := gitOutput(t, dir, "branch", "-r"); !strings.Contains(got, "origin/dev") {
		t.Errorf("remote branches = %q, want origin/dev", got)
	}
}

func TestCloneGetsTheBranch(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	if err := Clone(t.Context(), fileURL(newRemote(t)), "dev", dir); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(filepath.Join(dir, "dev.go")); err != nil {
		t.Errorf("dev.go of the dev branch: %v", err)
	}
}

func TestCloneRefusesWithReason(t *testing.T) {
	t.Parallel()

	remote := newRemote(t)

	unreadable := newRemote(t)
	if err := os.Chmod(unreadable, 0); err != nil {
		t.Fatal(err)
	}

	// TempDir を消せるように戻す
	t.Cleanup(func() {
		if err := os.Chmod(unreadable, 0o700); err != nil {
			t.Error(err)
		}
	})

	tests := []struct {
		name   string
		url    string
		branch string
		want   error
	}{
		{"ないリポジトリ", fileURL(filepath.Join(t.TempDir(), "missing.git")), "", domain.ErrRepoUnreachable},
		{"読めないリポジトリ", fileURL(unreadable), "", domain.ErrRepoUnreachable},
		{"ないブランチ", fileURL(remote), "missing", domain.ErrBranchNotFound},
		{"タグだけがある名前", fileURL(remote), "v1.0.0", domain.ErrBranchNotFound},
		{"つながらない", "http://" + closedAddress(t) + "/example.git", "", domain.ErrOffline},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if tt.name == "読めないリポジトリ" && os.Geteuid() == 0 {
				t.Skip("root は、読む権限のないフォルダも読める")
			}

			if err := Clone(t.Context(), tt.url, tt.branch, t.TempDir()); !errors.Is(err, tt.want) {
				t.Errorf("Clone() error = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestCloneDoesNotAskForCredentials(t *testing.T) {
	asked := filepath.Join(t.TempDir(), "asked")
	askpass := filepath.Join(t.TempDir(), "askpass.sh")

	script := "#!/bin/sh\ntouch '" + asked + "'\necho secret\n"

	if err := os.WriteFile(askpass, []byte(script), 0o700); err != nil { //nolint:gosec // 実行するスクリプト
		t.Fatal(err)
	}

	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_ASKPASS", askpass)
	t.Setenv("SSH_ASKPASS", askpass)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("WWW-Authenticate", `Basic realm="private"`)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer server.Close()

	ctx, cancel := context.WithTimeout(t.Context(), cloneReturns)
	defer cancel()

	if err := Clone(ctx, server.URL+"/private.git", "", t.TempDir()); !errors.Is(err, domain.ErrRepoUnreachable) {
		t.Errorf("Clone() error = %v, want %v", err, domain.ErrRepoUnreachable)
	}

	if _, err := os.Stat(asked); err == nil {
		t.Error("git asked for credentials")
	}
}

// 端末から動かしたときにだけ、切り離さないと落ちる。CI のように端末がないところでは、いつも通る
func TestCloneDoesNotLetSSHOpenTheTerminal(t *testing.T) {
	opened := filepath.Join(t.TempDir(), "opened")
	ssh := filepath.Join(t.TempDir(), "ssh.sh")
	script := "#!/bin/sh\nif : </dev/tty; then touch '" + opened + "'; fi\nexit 255\n"

	if err := os.WriteFile(ssh, []byte(script), 0o700); err != nil { //nolint:gosec // 実行するスクリプト
		t.Fatal(err)
	}

	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_SSH_COMMAND", ssh)

	if err := Clone(t.Context(), "git@example.invalid:owner/repo.git", "", t.TempDir()); err == nil {
		t.Error("Clone() succeeded, want an error")
	}

	if _, err := os.Stat(opened); err == nil {
		t.Error("ssh opened the terminal, where it could ask for a passphrase")
	}
}

func TestCloneStopsWhenTheContextEnds(t *testing.T) {
	t.Parallel()

	// 受け付けても答えないので、git の下で動く git-remote-http が待ち続ける
	ln, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	go func() {
		for {
			conn, acceptErr := ln.Accept()
			if acceptErr != nil {
				return
			}

			t.Cleanup(func() { conn.Close() })
		}
	}()

	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()

	start := time.Now()

	err = Clone(ctx, "http://"+ln.Addr().String()+"/slow.git", "", t.TempDir())
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Clone() error = %v, want %v", err, context.DeadlineExceeded)
	}

	// 下で動く git-remote-http も止めていれば、その出力を待つ間を使い切らずに返る
	if took := time.Since(start); took > waitAfterStop {
		t.Errorf("Clone() returned after %s, want it to stop at the deadline", took)
	}
}

func TestCloneWithoutGit(t *testing.T) {
	t.Setenv("PATH", t.TempDir())

	err := Clone(t.Context(), "https://github.com/golang/example", "", t.TempDir())
	if !errors.Is(err, domain.ErrNoGit) {
		t.Errorf("Clone() error = %v, want %v", err, domain.ErrNoGit)
	}
}

// main に 2 つ、dev に 1 つコミットし、main にタグ v1.0.0 を付けた、取得元の bare のリポジトリ
func newRemote(t *testing.T) string {
	t.Helper()

	work := t.TempDir()
	gitOutput(t, work, "init", "-q", "--initial-branch=main")
	writeFile(t, filepath.Join(work, "go.mod"), "module example.com/app\n")
	gitOutput(t, work, "add", ".")
	gitOutput(t, work, "commit", "-q", "-m", "first")
	writeFile(t, filepath.Join(work, "main.go"), "package main\n")
	gitOutput(t, work, "add", ".")
	gitOutput(t, work, "commit", "-q", "-m", "second")
	gitOutput(t, work, "tag", "v1.0.0")
	gitOutput(t, work, "switch", "-q", "-c", "dev")
	writeFile(t, filepath.Join(work, "dev.go"), "package main\n")
	gitOutput(t, work, "add", ".")
	gitOutput(t, work, "commit", "-q", "-m", "dev")
	gitOutput(t, work, "switch", "-q", "main")

	remote := filepath.Join(t.TempDir(), "remote.git")
	gitOutput(t, work, "clone", "-q", "--bare", work, remote)

	return remote
}

func fileURL(path string) string {
	return "file://" + filepath.ToSlash(path)
}

// 閉じたばかりのポートは、ほかが使っていなければ、つなぐと断られる
func closedAddress(t *testing.T) string {
	t.Helper()

	ln, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	address := ln.Addr().String()
	ln.Close()

	return address
}
