package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

const (
	objectsFolder = "objects"
	// noMode は、ファイルがないことを表すモード。
	noMode = "000000"
	// emptyVariable は、フィルターのコマンドを空にするのに使う、中身のない環境変数の名前。
	emptyVariable = "ATLAS_EMPTY"
)

var (
	errBadStatus = errors.New("unexpected output of git status")
	// errEdited は、写している間に、作業中のフォルダが変わったことを表す。
	errEdited = errors.New("working tree changed while copying")
)

// worktreeState は、今いるコミットと違うファイルと、そのときの大きさや時刻。
type worktreeState struct {
	// top は、作業中のフォルダの一番上。
	top  string
	head string
	// settings は、リポジトリの設定にあるフィルターのコマンドを動かさないための、git の引数。
	settings []string
	// status は、git status の出力のうち、読んだもの。
	status bytes.Buffer
	// staged は、update-index --index-info に渡す、索引の中身と、消したファイル。
	staged bytes.Buffer
	// blobs は、索引の中身のうち、変えたファイルの前の中身。改行をそろえるかどうかを、git がこれで決める。
	blobs bytes.Buffer
	// edited は、作業中の中身を読むファイルの、top からのパス。infos は、その大きさや時刻で、読めなければ nil にする。
	edited []string
	infos  []fs.FileInfo
	// settled は、status と infos が同じなら、中身も同じといえること。
	settled bool
}

// readState は、git status で、今いるコミットと違うファイルを調べる。新しいファイルも入れ、git が無視するものは入れない。
// サブモジュールは、指すコミットが違うものだけを入れる。中を調べると、その設定のコマンドが動く。
// own は atlas の保存先で、リポジトリの中にあれば、その下の新しいファイルを入れない。入れると、写しが前の写しを取り込む。
func readState(ctx context.Context, dir, own string) (*worktreeState, error) {
	top, err := output(dir, readCommand(ctx, "rev-parse", "--show-toplevel"))
	if err != nil {
		return nil, fmt.Errorf("find work tree: %w", err)
	}

	state := &worktreeState{top: string(bytes.TrimSuffix(top, []byte("\n")))}
	if state.settings, err = withoutFilters(ctx, state.top); err != nil {
		return nil, err
	}

	cmd := state.command(ctx, "status", "--porcelain=v2", "--branch", "--no-ahead-behind", "-z",
		"--untracked-files=all", "--ignore-submodules=dirty", "--no-renames")

	restore, err := keepSharedIndexes(ctx, state.top)
	if err != nil {
		return nil, err
	}

	status, err := output(state.top, cmd)
	if err = errors.Join(err, restore()); err != nil {
		return nil, fmt.Errorf("status: %w", err)
	}

	now := time.Now()
	state.settled = true

	for record := range bytes.SplitSeq(bytes.TrimSuffix(status, []byte{0}), []byte{0}) {
		if path, ok := strings.CutPrefix(string(record), "? "); ok && isInside(state.top, own, path) {
			continue
		}

		state.status.Write(append(record, 0))

		if err := state.add(string(record)); err != nil {
			return nil, err
		}
	}

	if state.head == "" {
		return nil, fmt.Errorf("status: %w", domain.ErrBranchNotFound)
	}

	for _, path := range state.edited {
		info, err := os.Lstat(filepath.Join(state.top, filepath.FromSlash(path)))
		if err != nil {
			info = nil
		}

		state.infos = append(state.infos, info)
		state.settled = state.settled && info != nil && now.Sub(info.ModTime()).Abs() > racyTime
	}

	return state, nil
}

// isInside は、top の中に folder があり、top からの path がその下にあるかを返す。
func isInside(top, folder, path string) bool {
	inside, err := filepath.Rel(top, folder)

	return err == nil && filepath.IsLocal(inside) && inside != "." &&
		strings.HasPrefix(path, filepath.ToSlash(inside)+"/")
}

// keepSharedIndexes は、分けた索引（split index）の共有の側の更新時刻を覚え、元に戻すものを返す。
// git は、索引を読むだけでも、この時刻を今にする。止める設定はない。
func keepSharedIndexes(ctx context.Context, top string) (func() error, error) {
	dir, err := output(top, readCommand(ctx, "rev-parse", "--absolute-git-dir"))
	if err != nil {
		return nil, fmt.Errorf("find git folder: %w", err)
	}

	own := string(bytes.TrimSuffix(dir, []byte("\n")))

	entries, err := os.ReadDir(own)
	if err != nil {
		return nil, fmt.Errorf("read git folder: %w", err)
	}

	times := map[string]time.Time{}

	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), "sharedindex.") {
			continue
		}

		if info, err := e.Info(); err == nil {
			times[filepath.Join(own, e.Name())] = info.ModTime()
		}
	}

	return func() error { return restoreTimes(times) }, nil
}

func restoreTimes(times map[string]time.Time) error {
	for path, at := range times {
		info, err := os.Stat(path)
		if err != nil || info.ModTime().Equal(at) {
			continue
		}

		if err = os.Chtimes(path, time.Time{}, at); err != nil {
			return fmt.Errorf("restore time: %w", err)
		}
	}

	return nil
}

// withoutFilters は、リポジトリと利用者の設定にある clean のフィルターを、動かさない引数を返す。
// 名前に = が入っていても取り違えないように、-c でなく --config-env で渡す。空の required は、フィルターがなくてもよいことを表す。
func withoutFilters(ctx context.Context, dir string) ([]string, error) {
	names, err := output(dir, readCommand(ctx,
		"config", "--name-only", "-z", "--get-regexp", `^filter\..*\.(clean|process|required)$`))
	// config は、当てはまるものがないときだけ 1 で終わる
	if exit := (*exec.ExitError)(nil); err != nil && (!errors.As(err, &exit) || exit.ExitCode() != 1) {
		return nil, fmt.Errorf("read filters: %w", err)
	}

	var settings []string

	for name := range strings.SplitSeq(string(names), "\x00") {
		if name != "" {
			settings = append(settings, "--config-env="+name+"="+emptyVariable)
		}
	}

	return settings, nil
}

// command は、リポジトリの設定が頼む外のコマンドを動かさない git を作る。索引を書くと動くフックもある。
func (s *worktreeState) command(ctx context.Context, args ...string) *exec.Cmd {
	cmd := readCommand(ctx, slices.Concat(s.settings, []string{
		"-c", "core.hooksPath=" + os.DevNull, "-c", "core.safecrlf=false", "-c", "core.splitIndex=false",
		"-c", "core.looseCompression=0", "-c", "pack.compression=0",
	}, args)...)
	cmd.Env = append(cmd.Env, emptyVariable+"=")

	return cmd
}

// add は、git status --porcelain=v2 -z の 1 件を読む。
func (s *worktreeState) add(record string) error {
	kind, rest, _ := strings.Cut(record, " ")

	switch kind {
	case "#":
		if head, ok := strings.CutPrefix(rest, "branch.oid "); ok && head != "(initial)" {
			s.head = head
		}

	case "?":
		// / で終わるのは、中にあるほかのリポジトリ
		if !strings.HasSuffix(rest, "/") {
			s.edited = append(s.edited, rest)
		}

	case "1": // 状態、サブモジュール、コミットと索引と作業中のモード、コミットと索引の中身、パス
		fields := strings.SplitN(rest, " ", 8) //nolint:mnd // 上の 8 つ
		if len(fields) != 8 {                  //nolint:mnd // 同じ
			return errBadStatus
		}

		s.noteSubmodule(fields[1])
		s.change(fields)

	case "u": // 状態、サブモジュール、共通の祖先と両側と作業中のモード、3 つの中身、パス
		fields := strings.SplitN(rest, " ", 10) //nolint:mnd // 上の 10 個
		if len(fields) != 10 {                  //nolint:mnd // 同じ
			return errBadStatus
		}

		s.noteSubmodule(fields[1])

		s.edited = append(s.edited, fields[9])
		// 衝突したファイルの改行は、git と同じく、今のブランチの側に合わせる
		s.needBlob(fields[3], fields[7])

	default:
		return errBadStatus
	}

	return nil
}

// noteSubmodule は、指すコミットの違うサブモジュールを見分ける。今のコミットは、git status にも、フォルダの時刻にも出ない。
func (s *worktreeState) noteSubmodule(state string) {
	if strings.HasPrefix(state, "SC") {
		s.settled = false
	}
}

func (s *worktreeState) change(fields []string) {
	state, staged, current, blob, path := fields[0], fields[3], fields[4], fields[6], fields[7]
	isSame := strings.HasSuffix(state, ".")

	if isSame {
		current = staged
	}

	if current == noMode {
		staged = noMode
	}

	// git add -N したファイルは、索引に中身がない
	if staged != noMode || current == noMode {
		fmt.Fprintf(&s.staged, "%s %s\t%s\x00", staged, blob, path)
	}

	if !isSame && current != noMode {
		s.edited = append(s.edited, path)
		s.needBlob(staged, blob)
	}
}

func (s *worktreeState) needBlob(mode, blob string) {
	if strings.HasPrefix(mode, regularPrefix) {
		s.blobs.WriteString(blob + "\n")
	}
}

// isSame は、s を写したものを、other を写す代わりに使えるかを返す。
func (s *worktreeState) isSame(other *worktreeState) bool {
	return s.settled && other.settled && s.looksSame(other)
}

// looksSame は、git status と、ファイルの大きさや時刻が、other と同じかを返す。
func (s *worktreeState) looksSame(other *worktreeState) bool {
	return bytes.Equal(s.status.Bytes(), other.status.Bytes()) &&
		slices.EqualFunc(s.infos, other.infos, func(a, b fs.FileInfo) bool {
			if a == nil || b == nil {
				return a == nil && b == nil
			}

			return os.SameFile(a, b) && a.Size() == b.Size() && a.Mode() == b.Mode() && a.ModTime().Equal(b.ModTime())
		})
}

// treeWriter は、state の中身のツリーを、root の下に作る。リポジトリの索引は使わない。
type treeWriter struct {
	state *worktreeState
	root  string
}

// copyInto は、作業中の中身のツリーを、root の下のオブジェクトの置き場所に作る。
//
// git は、書こうとしたものと同じ中身のオブジェクトが、読める所のどこかにあれば、書かずに、そのファイルの更新時刻を今にする。
// .git の中の時刻を変えないように、書く git には、リポジトリのオブジェクトを読ませない。
func (s *worktreeState) copyInto(ctx context.Context, root string) (domain.Snapshot, error) {
	w := treeWriter{s, root}
	written := "GIT_OBJECT_DIRECTORY=" + w.objects()

	if err := os.MkdirAll(filepath.Join(w.objects(), "pack"), tempMode); err != nil {
		return domain.Snapshot{}, fmt.Errorf("make folder: %w", err)
	}

	if err := w.stage(ctx); err != nil {
		return domain.Snapshot{}, err
	}

	if len(s.edited) > 0 {
		paths := strings.Join(s.edited, "\x00") + "\x00"

		_, err := w.run(
			ctx,
			paths,
			[]string{written},
			"update-index",
			"-z",
			"--add",
			"--remove",
			"--replace",
			"--stdin",
		)
		if err != nil {
			return domain.Snapshot{}, fmt.Errorf("%w: %w", domain.ErrWorktreeUnreadable, err)
		}
	}

	tree, err := w.run(ctx, "", []string{written}, "write-tree", "--missing-ok")
	if err != nil {
		return domain.Snapshot{}, err
	}

	// 大きいリポジトリでは索引も大きく、もう使わない
	if err := os.Remove(w.index()); err != nil {
		return domain.Snapshot{}, fmt.Errorf("remove index: %w", err)
	}

	return domain.Snapshot{Head: s.head, Tree: tree}, nil
}

// stage は、今いるコミットに、索引にだけある変更と、消したファイルを合わせた索引を作り、変えたファイルの前の中身を写す。
func (w treeWriter) stage(ctx context.Context) error {
	if _, err := w.run(ctx, "", nil, "read-tree", w.state.head); err != nil {
		return err
	}

	_, err := w.run(ctx, w.state.staged.String(), nil, "update-index", "-z", "--replace", "--index-info")
	if err != nil || w.state.blobs.Len() == 0 {
		return err
	}

	own, err := w.run(ctx, "", nil, "rev-parse", "--git-path", objectsFolder)
	if err != nil {
		return err
	}

	if !filepath.IsAbs(own) {
		own = filepath.Join(w.state.top, own)
	}

	// pack-objects は、途中のファイルを GIT_OBJECT_DIRECTORY の下に作る
	_, err = w.run(ctx, w.state.blobs.String(), []string{
		"GIT_OBJECT_DIRECTORY=" + w.objects(), "GIT_ALTERNATE_OBJECT_DIRECTORIES=" + quotePath(own),
	}, "pack-objects", "-q", "--window=0", filepath.Join(w.objects(), "pack", "pack"))

	return err
}

func (w treeWriter) run(ctx context.Context, stdin string, env []string, args ...string) (string, error) {
	cmd := w.state.command(ctx, args...)
	cmd.Env = slices.Concat(cmd.Env, []string{"GIT_INDEX_FILE=" + w.index()}, env)
	cmd.Stdin = strings.NewReader(stdin)

	out, err := output(w.state.top, cmd)
	if err != nil {
		return "", fmt.Errorf("%s: %w", args[0], err)
	}

	return string(bytes.TrimSuffix(out, []byte("\n"))), nil
}

func (w treeWriter) objects() string {
	return filepath.Join(w.root, objectsFolder)
}

func (w treeWriter) index() string {
	return filepath.Join(w.root, "index")
}
