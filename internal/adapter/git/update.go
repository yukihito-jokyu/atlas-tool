package git

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// Update は、Clone で取得した dir のリポジトリに、取得元の新しいコミットを、端末の git の権限で取得する。
// branch が今いるブランチか空なら、作業中のフォルダを、取得元の今いるブランチのコミットにする。
// 取得元で消えたブランチは取得したものからも消すので、そのブランチは ErrBranchNotFound を包んで返す。
// 作業中のフォルダは atlas が取得したもので、利用者の変更はないので、履歴が書き換えられていても取得元に合わせる。
func Update(ctx context.Context, dir, branch string) error {
	if err := runFetch(ctx, "fetch", "-C", dir, "fetch", "--quiet", "--prune", "origin"); err != nil {
		return err
	}

	head, err := output(dir, readCommand(ctx, "symbolic-ref", "-q", "--short", "HEAD"))
	if ctx.Err() != nil {
		return fmt.Errorf("update: %w", ctx.Err())
	}

	current := string(bytes.TrimSpace(head))
	if err != nil || current == "" {
		return fmt.Errorf("update: %w", domain.ErrBranchNotFound)
	}

	// ほかのブランチは、BranchCommit が取得した origin のものを読む
	if branch != "" && branch != current {
		return nil
	}

	commit, err := output(dir, readCommand(ctx, "show-ref", "--verify", "--hash", "refs/remotes/origin/"+current))
	if ctx.Err() != nil {
		return fmt.Errorf("update: %w", ctx.Err())
	}

	if err != nil {
		return fmt.Errorf("update %s: %w", current, domain.ErrBranchNotFound)
	}

	// 作業中のフォルダの監視のフックは、遅いと止めた後も残るので、動かさない
	//nolint:gosec // show-ref が返したハッシュなので、git に引数と読まれない
	reset := exec.CommandContext(ctx, "git", "-c", "core.fsmonitor=false", "reset", "--hard", "--quiet",
		string(bytes.TrimSpace(commit)))
	detach(reset)

	if _, err := output(dir, reset); err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("update: %w", ctx.Err())
		}

		return fmt.Errorf("update %s: %w", current, err)
	}

	return nil
}
