package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"time"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// 止めた git の下の git-remote-http や ssh が出力を開いたままでも、Clone が待ち続けない長さ
const waitAfterStop = 5 * time.Second

// 当たる文は、LC_ALL=C の git、curl、ssh のもの。上から順に見る。
var cloneProblems = []struct {
	err   error
	texts []string
}{
	{domain.ErrBranchNotFound, []string{"Remote branch "}},
	{domain.ErrOffline, []string{
		"Could not resolve host", "Failed to connect", "Couldn't connect to server", "Connection refused",
		"Connection timed out", "Operation timed out", "Network is unreachable", "No route to host",
	}},
	{domain.ErrRepoUnreachable, []string{
		"not found", "terminal prompts disabled", "could not read Username", "could not read Password",
		// ssh の Permission denied には、この後に Could not read from remote repository が続く。
		// Permission denied だけで見ると、手元のファイルに書けないときも当たるので、見ない
		"Authentication failed", "does not appear to be a git repository",
		"Could not read from remote repository", "Host key verification failed", "The requested URL returned error",
	}},
}

// Clone は、url のリポジトリを、端末の git の権限で、空のフォルダ dir に取得する。branch が空なら既定のブランチにする。
// 履歴とほかのブランチも取得する。利用者の資格情報ヘルパーと ssh-agent は使うが、鍵やトークンは尋ねない。
// 取得できなければ、domain の理由を包んで返す。ctx が切れたときは、ctx のエラーを包んで返す。
func Clone(ctx context.Context, url, branch, dir string) error {
	args := []string{"clone", "--quiet"}
	if branch != "" {
		args = append(args, "--branch="+branch)
	}

	if err := runFetch(ctx, "clone", append(args, "--", url, dir)...); err != nil {
		return err
	}

	return checkBranch(ctx, branch, dir)
}

// runFetch は、取得元とやりとりする git を、尋ねさせずに動かし、取得できなければ domain の理由を包んで返す。
func runFetch(ctx context.Context, op string, args ...string) error {
	cmd := exec.CommandContext(ctx, "git", args...)
	// 環境変数は読まずに、git が受け継ぐものに、尋ねさせないための値を足すだけにする
	cmd.Env = append(cmd.Environ(),
		// 理由を git の出力から見分けるので、英語に固定する
		"LC_ALL=C",
		"GIT_TERMINAL_PROMPT=0",
		// 空にすると、git は core.askPass と SSH_ASKPASS も使わない
		"GIT_ASKPASS=",
		"SSH_ASKPASS_REQUIRE=never",
		"GCM_INTERACTIVE=never",
	)
	cmd.WaitDelay = waitAfterStop
	detach(cmd)

	// 理由を見分けるのにだけ使い、資格情報が入るおそれがあるので、応答にも記録にも出さない
	var stderr bytes.Buffer

	cmd.Stderr = &stderr

	err := cmd.Run()
	switch {
	case err == nil:
		return nil
	case errors.Is(err, exec.ErrNotFound):
		return fmt.Errorf("%s: %w", op, domain.ErrNoGit)
	case ctx.Err() != nil:
		return fmt.Errorf("%s: %w", op, ctx.Err())
	}

	for _, p := range cloneProblems {
		for _, text := range p.texts {
			if bytes.Contains(stderr.Bytes(), []byte(text)) {
				return fmt.Errorf("%s: %w", op, p.err)
			}
		}
	}

	return fmt.Errorf("%s: %w", op, domain.ErrFetchFailed)
}

// git clone --branch は同じ名前のタグも受け付けるので、取得したものがブランチかを確かめる
func checkBranch(ctx context.Context, branch, dir string) error {
	if branch == "" {
		return nil
	}

	out, err := exec.CommandContext(ctx, "git", "-C", dir, "symbolic-ref", "-q", "HEAD").Output()
	if ctx.Err() != nil {
		return fmt.Errorf("clone: %w", ctx.Err())
	}

	if err != nil || string(bytes.TrimSpace(out)) != "refs/heads/"+branch {
		return fmt.Errorf("clone: %w", domain.ErrBranchNotFound)
	}

	return nil
}
