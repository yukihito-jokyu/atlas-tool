package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

const (
	headsPrefix  = "refs/heads/"
	originPrefix = "refs/remotes/origin/"
)

// CurrentBranch は、dir があるリポジトリの、今いるブランチの名前を返す。まだコミットのないブランチでも返す。
// HEAD がブランチでなければ ErrDetachedHead を、git がなければ ErrNoGit を、git の外なら ErrNotRepository を包んで返す。
func CurrentBranch(ctx context.Context, dir string) (string, error) {
	// --short は、同じ名前のタグがあると heads/ を付けて返すので、使わない
	head, err := output(dir, readCommand(ctx, "symbolic-ref", "-q", "HEAD"))
	if err == nil {
		if branch, ok := strings.CutPrefix(refName(head), headsPrefix); ok {
			return branch, nil
		}

		return "", fmt.Errorf("current branch: %w", domain.ErrDetachedHead)
	}

	// symbolic-ref -q は、HEAD がコミットを指すときだけ 1 で終わる
	if exit := (*exec.ExitError)(nil); errors.As(err, &exit) && exit.ExitCode() == 1 {
		return "", fmt.Errorf("current branch: %w", domain.ErrDetachedHead)
	}

	if outside := CheckRepository(ctx, dir); outside != nil && ctx.Err() == nil {
		return "", fmt.Errorf("current branch: %w", outside)
	}

	return "", gitError(ctx, "current branch", err)
}

// CurrentTip は、dir があるリポジトリの、今いる branch のコミットを返す。未コミットの変更は見ない。
// まだコミットがなければ、同じ名前の origin のブランチがあっても、ErrBranchNotFound を包んで返す。
func CurrentTip(ctx context.Context, dir, branch string) (string, error) {
	// 読む間にほかのブランチへ移っても取り違えないよう、HEAD でなく名前で読む
	return findRef(ctx, dir, branch, headsPrefix)
}

// DefaultBranch は、dir があるリポジトリの既定のブランチの名前を返す。
// origin の HEAD が指すブランチ、main、master の順に探し、どれもなければ ErrNoDefaultBranch を包んで返す。
// origin の HEAD は、clone が置くもので、git init から作ったリポジトリにはないことがある。
func DefaultBranch(ctx context.Context, dir string) (string, error) {
	names := []string{"main", "master"}

	head, err := output(dir, readCommand(ctx, "symbolic-ref", "-q", originPrefix+"HEAD"))
	if branch, ok := strings.CutPrefix(refName(head), originPrefix); err == nil && ok {
		names = append([]string{branch}, names...)
	}

	for _, name := range names {
		_, err := findBranch(ctx, dir, name)
		if err == nil {
			return name, nil
		}

		if !errors.Is(err, domain.ErrBranchNotFound) {
			return "", err
		}
	}

	return "", fmt.Errorf("default branch: %w", domain.ErrNoDefaultBranch)
}

// Uncommitted は、dir があるリポジトリに、未コミットの変更か、無視していない新しいファイルがあるかを返す。索引は書き直さない。
func Uncommitted(ctx context.Context, dir string) (bool, error) {
	// readCommand の --no-optional-locks がないと、git status は索引を書き直す。
	// 利用者の status.showUntrackedFiles が no でも、新しいファイルを見落とさない。
	// サブモジュールの ignore の設定で、中の変更を隠させない。
	status, err := output(dir, readCommand(ctx,
		"status", "--porcelain", "--untracked-files=all", "--ignore-submodules=none"))
	if err != nil {
		return false, gitError(ctx, "uncommitted changes", err)
	}

	return len(status) > 0, nil
}

// refName は、symbolic-ref の出力から名前を返す。名前には ASCII でない空白を使えるので、終わりの改行だけを外す。
func refName(out []byte) string {
	return string(bytes.TrimSuffix(out, []byte("\n")))
}
