package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// git が、どのリポジトリにもあるものとして扱う、空のツリーの名前
const (
	emptyTree       = "4b825dc642cb6eb9a060e54bf8d69288fbee4904"
	emptyTreeSHA256 = "6ef19b41225c5369f1c104d45d8d85efa9b057b53b14b4b9b939dd74decc5321"
)

// diffFile は、変わったファイルと、行を読むのに使う前と後のモード。
type diffFile struct {
	domain.ChangedFile

	oldMode string
	newMode string
}

// BranchTip は、dir があるリポジトリの branch のコミットを返す。どのブランチを使うかと、返すエラーは、BranchCommit と同じ。
// BranchCommit と違い、今いるブランチでもコミットを返す。未コミットの変更は見ない。
func BranchTip(ctx context.Context, dir, branch string) (string, error) {
	commit, err := BranchCommit(ctx, dir, branch)
	if err != nil || commit != "" {
		return commit, err
	}

	// 読む間にほかのブランチへ移っても取り違えないよう、HEAD でなく名前で読む
	head, err := output(
		dir,
		command(ctx, "--no-optional-locks", "show-ref", "--verify", "--hash", "refs/heads/"+branch),
	)
	if ctx.Err() != nil {
		return "", fmt.Errorf("branch %s: %w", branch, ctx.Err())
	}

	if err != nil {
		return "", fmt.Errorf("branch %s: %w", branch, domain.ErrBranchNotFound)
	}

	return string(bytes.TrimSpace(head)), nil
}

// BranchChanges は、base と head のコミットが分かれた時点から、head までに変わったファイルを返す（DIF-03）。
// git diff base...head と同じ範囲で、並びも同じ。base と head は、BranchTip が返したコミット。
// 比べられなければ、ErrNoMergeBase、ErrShallowClone、ErrPartialClone、ErrNoGit のどれかを包んで返す。ほかの理由なら、ほかのエラーを返す。
// 作業中のフォルダ、ブランチ、索引、.git の中は変えない。
func BranchChanges(ctx context.Context, dir, base, head string) (domain.Changes, error) {
	from, err := mergeBase(ctx, dir, base, head)
	if err != nil {
		return domain.Changes{}, gitError(ctx, "merge base", err)
	}

	prefix, err := output(dir, readCommand(ctx, "rev-parse", "--show-prefix"))
	if err != nil {
		return domain.Changes{}, gitError(ctx, "changes", err)
	}

	files, err := diffFiles(ctx, dir, from, head)
	if err != nil {
		// 2 つのコミットは手元にあるので、部分 clone で git が失敗するのは、手元にないツリーか中身のため
		if exit := (*exec.ExitError)(nil); errors.As(err, &exit) && isPartialClone(ctx, dir) {
			err = domain.ErrPartialClone
		}

		return domain.Changes{}, gitError(ctx, "changes", err)
	}

	folder := string(bytes.TrimSuffix(prefix, []byte("\n")))

	changed := make([]domain.ChangedFile, len(files))
	for i, file := range files {
		changed[i] = file.ChangedFile
		changed[i].Path = relativePath(folder, file.Path)
		changed[i].OldPath = relativePath(folder, file.OldPath)
	}

	return domain.Changes{From: from, To: head, Files: changed}, nil
}

func mergeBase(ctx context.Context, dir, base, head string) (string, error) {
	out, err := output(dir, readCommand(ctx, "merge-base", "--end-of-options", base, head))
	if err == nil {
		return string(bytes.TrimSpace(out)), nil
	}

	// merge-base は、共通の祖先がないときだけ 1 で終わる
	if exit := (*exec.ExitError)(nil); !errors.As(err, &exit) || exit.ExitCode() != 1 {
		return "", err
	}

	shallow, err := output(dir, readCommand(ctx, "rev-parse", "--is-shallow-repository"))
	if err != nil {
		return "", err
	}

	if string(bytes.TrimSpace(shallow)) == "true" {
		return "", domain.ErrShallowClone
	}

	return "", domain.ErrNoMergeBase
}

func diffFiles(ctx context.Context, dir, from, to string) ([]diffFile, error) {
	files, err := runDiff(ctx, dir, from, to)
	if err != nil || !slices.ContainsFunc(files, diffFile.isUnreadGo) {
		return files, err
	}

	// .git/info/attributes と、GIT_ATTR_SOURCE を知らない git が読む作業中の .gitattributes は、Go のファイルも差分を出さないものにできる
	texts, err := runDiff(ctx, dir, from, to, "--text")
	if err != nil {
		return nil, err
	}

	for i, file := range files {
		if file.isUnreadGo() {
			files[i] = texts[i]
		}
	}

	return files, nil
}

// runDiff は、git diff-tree を 1 回動かして読む。
// diff-tree は、git diff と違い、利用者の diff.* の設定の多くと、外の差分のプログラムを使わない。使う設定は、ここで git の初めの値に戻す。
// 属性は、Export と同じく使わない。GIT_ATTR_SOURCE は git 2.41 から効く。
// 行だけなら --unified=0 で足りるが、まれに git diff と違う行になるので、git diff の初めの値にそろえる。
func runDiff(ctx context.Context, dir, from, to string, options ...string) ([]diffFile, error) {
	cmd := readCommand(ctx, slices.Concat([]string{
		"-c", "core.attributesFile=" + os.DevNull, "-c", "core.bigFileThreshold=512m", "-c", "diff.default.binary=auto",
		"diff-tree", "-r", "-z", "--raw", "--patch", "--unified=3", "-M50%", "-l1000",
		"--diff-algorithm=myers", "--indent-heuristic", "--ignore-submodules=none",
	}, options, []string{"--end-of-options", from, to})...)
	cmd.Dir = dir

	tree := emptyTree
	if len(to) == len(emptyTreeSHA256) {
		tree = emptyTreeSHA256
	}

	cmd.Env = append(cmd.Env, "GIT_ATTR_SOURCE="+tree, "GIT_ATTR_NOSYSTEM=1", "GIT_DIFF_OPTS=")

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("diff-tree: %w", err)
	}

	if err = cmd.Start(); err != nil {
		return nil, fmt.Errorf("diff-tree: %w", err)
	}

	files, parseErr := readDiff(stdout)
	// 読み残すと、書けずに待つ git が終わらない
	_, copyErr := io.Copy(io.Discard, stdout)

	// git が途中で失敗すると、出力も途中で切れるので、git の失敗を先に返す
	if err = errors.Join(cmd.Wait(), copyErr); err != nil {
		return nil, fmt.Errorf("diff-tree: %w", err)
	}

	return files, parseErr
}

// relativePath は、リポジトリの一番上からの path を、folder からのパスにする。folder は、一番上なら空で、ほかでは / で終わる。
func relativePath(folder, path string) string {
	if path == "" {
		return ""
	}

	up := 0

	for !strings.HasPrefix(path, folder) {
		folder = folder[:strings.LastIndexByte(strings.TrimSuffix(folder, "/"), '/')+1]
		up++
	}

	return strings.Repeat("../", up) + strings.TrimPrefix(path, folder)
}

// isUnreadGo は、Go のファイルなのに、git が文字のファイルでないとして行を出さなかったこと。
func (f diffFile) isUnreadGo() bool {
	return f.Binary && f.isGo()
}

func (f diffFile) isGo() bool {
	return strings.HasSuffix(f.Path, ".go") || strings.HasSuffix(f.OldPath, ".go")
}
