package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// Update は、Clone で取得した dir のリポジトリに、取得元の新しいコミットを、端末の git の権限で取得する。
// branch が今いるブランチか空なら、作業中のフォルダを、取得元の今いるブランチのコミットにする。
// 取得元で消えたブランチは取得したものからも消すので、そのブランチは ErrBranchNotFound を包んで返す。
// 作業中のフォルダは atlas が取得したもので、利用者の変更はないので、履歴が書き換えられていても取得元に合わせる。
func Update(ctx context.Context, dir, branch string) error {
	if err := removeLocks(dir); err != nil {
		return fmt.Errorf("update: %w: %w", domain.ErrFetchFailed, err)
	}

	if err := runFetch(ctx, "fetch", "-C", dir, "fetch", "--quiet", "--prune", "origin"); err != nil {
		return err
	}

	// --short は、同じ名前のタグがあると heads/ を付けて返すので、使わない
	head, err := output(dir, readCommand(ctx, "symbolic-ref", "-q", "HEAD"))
	if ctx.Err() != nil {
		return fmt.Errorf("update: %w", ctx.Err())
	}

	current, isBranch := strings.CutPrefix(string(bytes.TrimSpace(head)), "refs/heads/")
	if err != nil || !isBranch {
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

	// 作業中のフォルダに書き出すときに、LFS のようなフィルターが取得元とやりとりすることがあるので、取得と同じく尋ねさせない。
	// 作業中のフォルダの監視のフックは、遅いと止めた後も残るので、動かさない。
	return runFetch(ctx, "update", "-C", dir, "-c", "core.fsmonitor=false",
		"reset", "--hard", "--quiet", string(bytes.TrimSpace(commit)))
}

// removeLocks は、取得と書き出しの途中で止めた git が残した、.git の中の *.lock を消す。
// dir は atlas だけが使い、解析は一度に 1 つなので、ほかの git が書いている途中のものではない。
func removeLocks(dir string) error {
	root, err := os.OpenRoot(filepath.Join(dir, ".git"))
	if err != nil {
		return fmt.Errorf("open: %w", err)
	}
	defer root.Close()

	err = fs.WalkDir(root.FS(), ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || !entry.Type().IsRegular() || !strings.HasSuffix(entry.Name(), ".lock") {
			return err
		}

		if err := root.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("remove %s: %w", path, err)
		}

		return nil
	})
	if err != nil {
		return fmt.Errorf("remove locks: %w", err)
	}

	return nil
}
