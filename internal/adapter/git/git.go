// Package git は、端末の git で、リポジトリの状態を読む。
package git

import (
	"bytes"
	"context"
	"os/exec"
	"slices"
)

// Commit は、dir があるリポジトリの今のコミットを返す。
// 未コミットの変更か、無視していない新しいファイルがあると、中身がコミットと違うので、空を返す。
// git で管理していないフォルダ、コミットがないリポジトリ、git が動かないときも、空を返す。
// 作業中のフォルダ、ブランチ、索引は変えない。
func Commit(ctx context.Context, dir string) string {
	// --no-optional-locks がないと、git status は索引を書き直す。
	// 利用者の status.showUntrackedFiles が no でも、新しいファイルを見落とさない。
	// サブモジュールの ignore の設定で、中の変更を隠させない。
	status, err := output(dir, exec.CommandContext(ctx, "git", "--no-optional-locks",
		"status", "--porcelain", "--untracked-files=all", "--ignore-submodules=none"))
	if err != nil || len(status) > 0 {
		return ""
	}

	// --assume-unchanged、--skip-worktree、sparse checkout のファイルは、変わっても status に出ない。
	// サブモジュールの中も、初期化したか、中の設定と索引しだいで、変わっても status に出ないことがある。
	files, err := output(
		dir,
		exec.CommandContext(ctx, "git", "--no-optional-locks", "ls-files", "-v", "--stage", "-z", "--", ":/"),
	)
	if err != nil || slices.ContainsFunc(bytes.Split(files, []byte{0}), isHidden) {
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

// ls-files -v は、索引のとおりに見ているファイルに H を付ける。--stage の 160000 は、サブモジュール。
func isHidden(line []byte) bool {
	return len(line) > 0 && (!bytes.HasPrefix(line, []byte("H ")) || bytes.HasPrefix(line, []byte("H 160000 ")))
}
