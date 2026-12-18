// Package git は、端末の git で、リポジトリの状態を読む。
package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"time"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// checkLimit は、CheckRepository が git を待つ長さ。設定の読み込みなどで止まった 1 つの git が、画面を待たせ続けないため
const checkLimit = 5 * time.Second

// errNotWorkTree は、.git の中のように、リポジトリの中でも作業中のフォルダでないことを表す。
var errNotWorkTree = errors.New("not in a work tree")

// Commit は、dir があるリポジトリの今のコミットを返す。
// 未コミットの変更か、無視していない新しいファイルがあると、中身がコミットと違うので、空を返す。
// git で管理していないフォルダ、コミットがないリポジトリ、git が動かないときも、空を返す。
// 作業中のフォルダ、ブランチ、索引は変えない。
func Commit(ctx context.Context, dir string) string {
	// readCommand の --no-optional-locks がないと、git status は索引を書き直す。
	// 利用者の status.showUntrackedFiles が no でも、新しいファイルを見落とさない。
	// サブモジュールの ignore の設定で、中の変更を隠させない。
	status, err := output(dir, readCommand(ctx,
		"status", "--porcelain", "--untracked-files=all", "--ignore-submodules=none"))
	if err != nil || len(status) > 0 {
		return ""
	}

	// --assume-unchanged、--skip-worktree、sparse checkout のファイルは、変わっても status に出ない。
	// サブモジュールの中も、初期化したか、中の設定と索引しだいで、変わっても status に出ないことがある。
	files, err := output(
		dir,
		readCommand(ctx, "ls-files", "-v", "--stage", "-z", "--", ":/"),
	)
	if err != nil || slices.ContainsFunc(bytes.Split(files, []byte{0}), isHidden) {
		return ""
	}

	head, err := output(dir, readCommand(ctx, "rev-parse", "--verify", "HEAD"))
	if err != nil {
		return ""
	}

	return string(bytes.TrimSpace(head))
}

// CheckRepository は、dir が git で管理しているフォルダかを確かめる。リポジトリの下のフォルダは、管理しているとする。
// git がなければ domain.ErrNoGit を、git の外なら domain.ErrNotRepository を包んで返す。
// フォルダがないなど、どちらとも言えないときと、git が checkLimit までに答えないときは、ほかのエラーを返す。
func CheckRepository(ctx context.Context, dir string) error {
	ctx, cancel := context.WithTimeout(ctx, checkLimit)
	defer cancel()

	cmd := readCommand(ctx, "rev-parse", "--is-inside-work-tree")
	cmd.WaitDelay = waitAfterStop
	cmd.Dir = dir
	// 見分けるのに使う文を、利用者の言葉の設定で変えさせない
	cmd.Env = append(cmd.Env, "LC_ALL=C")

	var stderr bytes.Buffer

	cmd.Stderr = &stderr

	out, err := cmd.Output()

	switch {
	case errors.Is(err, exec.ErrNotFound):
		return fmt.Errorf("check repository: %w", domain.ErrNoGit)
	case err == nil && string(bytes.TrimSpace(out)) == "true":
		return nil
	// 親のフォルダまで探して見つからなかったときだけ、git の外とする。.git が消えたリポジトリを指すときは、別の文で終わる
	case err != nil && bytes.HasPrefix(stderr.Bytes(), []byte("fatal: not a git repository (or any")):
		return fmt.Errorf("check repository: %w", domain.ErrNotRepository)
	case err != nil:
		return fmt.Errorf("check repository: %w", err)
	}

	return fmt.Errorf("check repository: %w", errNotWorkTree)
}

func output(dir string, cmd *exec.Cmd) ([]byte, error) {
	cmd.Dir = dir

	return cmd.Output() //nolint:wrapcheck // 呼び出し元は、失敗したかだけを見る
}

// ls-files -v は、索引のとおりに見ているファイルに H を付ける。--stage の 160000 は、サブモジュール。
func isHidden(line []byte) bool {
	return len(line) > 0 && (!bytes.HasPrefix(line, []byte("H ")) || bytes.HasPrefix(line, []byte("H 160000 ")))
}
