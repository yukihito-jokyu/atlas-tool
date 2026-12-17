// Package git は、端末の git で、リポジトリの状態を読む。
package git

import (
	"bytes"
	"context"
	"os/exec"
)

// Commit は、dir があるリポジトリの今のコミットを返す。
// 未コミットの変更か、無視していない新しいファイルがあると、中身がコミットと違うので、空を返す。
// git で管理していないフォルダ、コミットがないリポジトリ、git が動かないときも、空を返す。
// 作業中のフォルダ、ブランチ、索引は変えない。
func Commit(ctx context.Context, dir string) string {
	// --no-optional-locks がないと、git status は索引を書き直す。
	// 利用者の status.showUntrackedFiles が no でも、新しいファイルを見落とさない。
	status, err := output(dir, exec.CommandContext(ctx, "git", "--no-optional-locks",
		"status", "--porcelain", "--untracked-files=all"))
	if err != nil || len(status) > 0 {
		return ""
	}

	head, err := output(dir, exec.CommandContext(ctx, "git", "--no-optional-locks", "rev-parse", "--verify", "HEAD"))
	if err != nil {
		return ""
	}

	return string(bytes.TrimSpace(head))
}

func output(dir string, cmd *exec.Cmd) ([]byte, error) {
	cmd.Dir = dir

	return cmd.Output() //nolint:wrapcheck // 呼び出し元は、失敗したかだけを見る
}
