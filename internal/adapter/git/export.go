package git

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"iter"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

const (
	fileMode       = 0o644
	executableMode = 0o755
	folderMode     = 0o755
)

var errBadObject = errors.New("unexpected output of git cat-file")

// BranchCommit は、dir があるリポジトリの branch のコミットを返す。branch が今いるブランチなら、空を返す。
// ローカルのブランチがなければ、origin の同じ名前のブランチを使う。どちらもなければ ErrBranchNotFound を包んで返す。
// 大文字と小文字だけが違う名前のブランチは使わない。
// 作業中のフォルダ、ブランチ、索引は変えない。
func BranchCommit(ctx context.Context, dir, branch string) (string, error) {
	head, err := output(dir, command(ctx, "--no-optional-locks", "symbolic-ref", "-q", "HEAD"))
	if ctx.Err() != nil {
		return "", fmt.Errorf("branch %s: %w", branch, ctx.Err())
	}

	if errors.Is(err, exec.ErrNotFound) {
		return "", fmt.Errorf("branch %s: %w", branch, domain.ErrNoGit)
	}

	// symbolic-ref -q は、HEAD がブランチでないときだけ 1 で終わる。フォルダがないか、リポジトリでなければ、ブランチがあるかわからない
	if exit := (*exec.ExitError)(nil); err != nil && (!errors.As(err, &exit) || exit.ExitCode() != 1) {
		return "", fmt.Errorf("branch %s: %w", branch, err)
	}

	if err == nil && string(bytes.TrimSpace(head)) == "refs/heads/"+branch {
		return "", nil
	}

	// origin の HEAD は、ブランチでなく、origin の既定のブランチを指す名前
	if branch == "HEAD" {
		return "", fmt.Errorf("branch %s: %w", branch, domain.ErrBranchNotFound)
	}

	return findExact(ctx, dir, branch)
}

// Export は、dir があるリポジトリの commit（Worktrees では、写した中身のツリー）のファイルを、空のフォルダ into に書き出し、into の中で dir に当たるフォルダを返す。
// コミットのオブジェクトをそのまま書くので、.gitattributes のフィルター、改行の変換、export-ignore は使わない。
// サブモジュールは、初期化していないときと同じく、空のフォルダにする。
// 作業中のフォルダ、ブランチ、索引、.git の中は変えない。
func Export(ctx context.Context, dir, commit, into string) (string, error) {
	prefix, err := output(dir, readCommand(ctx, "rev-parse", "--show-prefix"))
	if err != nil {
		return "", gitError(ctx, "export", err)
	}

	tree, err := output(dir, readCommand(ctx,
		"ls-tree", "-r", "-z", "--full-tree", "--end-of-options", commit+"^{tree}"))
	if err != nil {
		// commit は BranchCommit が返したものなので、部分 clone で読めないのは、手元にないツリーのため
		if isPartialClone(ctx, dir) {
			return "", fmt.Errorf("ls-tree %s: %w", commit, domain.ErrPartialClone)
		}

		return "", gitError(ctx, "export", err)
	}

	// リポジトリのファイルの名前とリンクが、into の外を指していても、外には書かない
	root, err := os.OpenRoot(into)
	if err != nil {
		return "", fmt.Errorf("export: %w", err)
	}
	defer root.Close()

	if err := writeTree(ctx, dir, root, tree); err != nil {
		return "", gitError(ctx, "export", err)
	}

	folder := folderIn(string(bytes.TrimSuffix(prefix, []byte("\n"))), treePaths(tree))

	return filepath.Join(into, filepath.FromSlash(folder)), nil
}

// folderIn は、作業中のフォルダで dir のある場所 prefix に当たる、コミットのフォルダを、paths のどれかの頭から返す。
// 大文字と小文字を区別しないファイルシステムでは、ブランチで名前の大文字と小文字だけを変えたフォルダも、同じフォルダとして開けるので、
// 名前がちょうど同じフォルダがなく、大文字と小文字だけが違うフォルダが 1 つだけあれば、それを返す。どちらでもなければ prefix を返す。
// 書き出して解析するときも、コミットから読むときも、この場所を使い、解析したファイルとコードの欄、検索、変更の回数を合わせる。
func folderIn(prefix string, paths iter.Seq[string]) string {
	if prefix == "" {
		return ""
	}

	folders := map[string]bool{}

	for path := range paths {
		if len(path) <= len(prefix) || !strings.EqualFold(path[:len(prefix)], prefix) {
			continue
		}

		if path[:len(prefix)] == prefix {
			return prefix
		}

		folders[path[:len(prefix)]] = true
	}

	if len(folders) != 1 {
		return prefix
	}

	for folder := range folders {
		return folder
	}

	return prefix
}

// treePaths は、ls-tree -z の出力のパス。
func treePaths(list []byte) iter.Seq[string] {
	return func(yield func(string) bool) {
		for line := range bytes.SplitSeq(bytes.TrimSuffix(list, []byte{0}), []byte{0}) {
			if _, path, ok := bytes.Cut(line, []byte("\t")); ok && !yield(string(path)) {
				return
			}
		}
	}
}

// findRef は、prefixes の順に探した branch のコミットを返す。
func findRef(ctx context.Context, dir, branch string, prefixes ...string) (string, error) {
	// show-ref は名前をそのまま比べるので、branch が - で始まっても、tree~1 のような書き方でも、別のものに当たらない
	for _, prefix := range prefixes {
		commit, err := output(dir, command(ctx, "--no-optional-locks",
			"show-ref", "--verify", "--hash", prefix+branch))
		if ctx.Err() != nil {
			return "", fmt.Errorf("branch %s: %w", branch, ctx.Err())
		}

		if err == nil {
			return string(bytes.TrimSpace(commit)), nil
		}
	}

	return "", fmt.Errorf("branch %s: %w", branch, domain.ErrBranchNotFound)
}

// findExact は、ローカル、origin の順に探した、名前が branch と同じブランチのコミットを返す。
// show-ref は、大文字と小文字を区別しないファイルシステムでは、大文字と小文字だけが違う別のブランチも返す。
func findExact(ctx context.Context, dir, branch string) (string, error) {
	return findExactRef(ctx, dir, branch, headsPrefix, originPrefix)
}

// findExactRef は、prefixes の順に探した、名前がちょうど branch のブランチのコミットを返す。
func findExactRef(ctx context.Context, dir, branch string, prefixes ...string) (string, error) {
	refs := make([]string, len(prefixes))
	for i, prefix := range prefixes {
		refs[i] = prefix + branch
	}

	// パターンとして読まれてほかのものにも当たるので、名前を比べ直す
	list, err := output(dir, readCommand(ctx,
		append([]string{"for-each-ref", "--format=%(refname)"}, refs...)...))
	if err != nil {
		return "", gitError(ctx, "branch "+branch, err)
	}

	names := map[string]bool{}
	for line := range strings.Lines(string(list)) {
		names[strings.TrimSuffix(line, "\n")] = true
	}

	for _, prefix := range prefixes {
		// 大文字と小文字を区別しないファイルシステムでは、大文字と小文字だけが違う名前のフォルダに書かれた新しいコミットを、
		// for-each-ref はそのフォルダの名前で返し、この名前には packed-refs の古いコミットを返す。
		// コミットは、取得が書いたときと同じく、名前からファイルを開いて読む
		if names[prefix+branch] {
			return findRef(ctx, dir, branch, prefix)
		}
	}

	return "", fmt.Errorf("branch %s: %w", branch, domain.ErrBranchNotFound)
}

// isPartialClone は、git の版によって extensions.partialclone か remote.<名前>.promisor のどちらかにある、部分 clone の目印を探す。
func isPartialClone(ctx context.Context, dir string) bool {
	_, err := output(dir, readCommand(ctx,
		"config", "--get-regexp", `^(extensions\.partialclone|remote\..*\.promisor)$`))

	return err == nil
}

func writeTree(ctx context.Context, dir string, root *os.Root, tree []byte) error {
	// 途中で失敗したら、読み残した中身を書けずに待つ git を止める
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	cmd := readCommand(ctx, "cat-file", "--batch")
	cmd.Dir = dir

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return fmt.Errorf("cat-file: %w", err)
	}

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("cat-file: %w", err)
	}

	if err = cmd.Start(); err != nil {
		return fmt.Errorf("cat-file: %w", err)
	}

	objects := objectReader{stdin, bufio.NewReader(stdout)}

	// ls-tree -z は、ファイルごとに「モード 種類 名前」、タブ、パスを返す
	for line := range bytes.SplitSeq(bytes.TrimSuffix(tree, []byte{0}), []byte{0}) {
		if len(line) == 0 {
			break
		}

		info, path, _ := bytes.Cut(line, []byte("\t"))
		mode, _, _ := bytes.Cut(info, []byte(" "))
		object := info[bytes.LastIndexByte(info, ' ')+1:]

		if err = writeEntry(root, objects, string(mode), string(object), filepath.FromSlash(string(path))); err != nil {
			cancel()

			break
		}
	}

	stdin.Close()

	if waitErr := cmd.Wait(); err == nil && waitErr != nil {
		err = fmt.Errorf("cat-file: %w", waitErr)
	}

	return err
}

func writeEntry(root *os.Root, objects objectReader, mode, object, path string) error {
	if err := root.MkdirAll(filepath.Dir(path), folderMode); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}

	// サブモジュールの中身は、このリポジトリのオブジェクトにはない
	if mode == submoduleMode {
		if err := root.Mkdir(path, folderMode); err != nil {
			return fmt.Errorf("write %s: %w", path, err)
		}

		return nil
	}

	content, err := objects.read(object)
	if err != nil {
		return err
	}

	switch mode {
	case linkMode:
		err = root.Symlink(string(content), path)
	case "100755":
		err = root.WriteFile(path, content, executableMode)
	default:
		err = root.WriteFile(path, content, fileMode)
	}

	if err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}

	return nil
}

// objectReader は、git cat-file --batch に名前を送り、オブジェクトの中身を受け取る。
type objectReader struct {
	stdin  io.Writer
	stdout *bufio.Reader
}

// cat-file --batch は、オブジェクトごとに「名前 種類 大きさ」の行、中身、改行を返す。
func (r objectReader) read(object string) ([]byte, error) {
	if _, err := io.WriteString(r.stdin, object+"\n"); err != nil {
		return nil, fmt.Errorf("cat-file: %w", err)
	}

	header, err := r.stdout.ReadBytes('\n')
	if err != nil {
		return nil, fmt.Errorf("cat-file: %w", err)
	}

	fields := bytes.Fields(header)
	if len(fields) == 2 && string(fields[1]) == "missing" {
		return nil, fmt.Errorf("cat-file %s: %w", object, domain.ErrPartialClone)
	}

	if len(fields) != 3 { //nolint:mnd // 名前、種類、大きさ
		return nil, fmt.Errorf("cat-file %s: %w", object, errBadObject)
	}

	size, err := strconv.Atoi(string(fields[2]))
	if err != nil {
		return nil, fmt.Errorf("cat-file %s: %w", object, errBadObject)
	}

	content := make([]byte, size+1)
	if _, err := io.ReadFull(r.stdout, content); err != nil {
		return nil, fmt.Errorf("cat-file: %w", err)
	}

	return content[:size], nil
}

// readCommand は、読むだけの git を作る。
// 部分 clone で足りない中身を取得元から取りに行くと .git に書き込み、資格情報を尋ねるおそれもあるので、取りに行かせない。
// GIT_NO_LAZY_FETCH は git 2.45 から効く。それより古い git は取りに行くが、尋ねはしない。
// リポジトリの core.fsmonitor のフックは、遅いと止めた後も残るので、動かさない。
func readCommand(ctx context.Context, args ...string) *exec.Cmd {
	cmd := command(ctx, append([]string{"--no-optional-locks", "-c", "core.fsmonitor=false"}, args...)...)
	cmd.Env = append(cmd.Env,
		"GIT_NO_LAZY_FETCH=1",
		"GIT_TERMINAL_PROMPT=0",
		"GIT_ASKPASS=",
		"SSH_ASKPASS_REQUIRE=never",
		"GCM_INTERACTIVE=never",
	)
	detach(cmd)

	return cmd
}

// repositoryVariables は、git rev-parse --local-env-vars のうち、どのリポジトリを読むかを決める変数。
// 利用者の設定を渡す GIT_CONFIG_* は残す。
var repositoryVariables = []string{
	"GIT_DIR", "GIT_WORK_TREE", "GIT_IMPLICIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_INDEX_FILE",
	"GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_PREFIX", "GIT_SHALLOW_FILE",
	"GIT_GRAFT_FILE", "GIT_NO_REPLACE_OBJECTS", "GIT_REPLACE_REF_BASE",
}

// command は、git を作る。git の中から起動されたときなどに、atlas を起動した環境のリポジトリを読み書きさせないため、
// リポジトリを指す変数を受け継がない。
// 解析の後に git replace で置き換えても、保存したコミットの名前が同じ中身を指すよう、置き換えを使わない。
func command(ctx context.Context, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Env = append(slices.DeleteFunc(cmd.Environ(), func(v string) bool {
		name, _, _ := strings.Cut(v, "=")

		return slices.Contains(repositoryVariables, name)
	}), "GIT_NO_REPLACE_OBJECTS=1")

	if objects, ok := ctx.Value(copiedObjects{}).(string); ok {
		cmd.Env = append(cmd.Env, "GIT_ALTERNATE_OBJECT_DIRECTORIES="+quotePath(objects))
	}

	return cmd
}

func gitError(ctx context.Context, op string, err error) error {
	switch {
	case ctx.Err() != nil:
		return fmt.Errorf("%s: %w", op, ctx.Err())
	case errors.Is(err, exec.ErrNotFound):
		return fmt.Errorf("%s: %w", op, domain.ErrNoGit)
	}

	return fmt.Errorf("%s: %w", op, err)
}
