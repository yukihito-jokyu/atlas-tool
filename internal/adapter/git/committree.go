package git

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"io/fs"
	"os/exec"
	"strconv"
	"strings"
	"sync"
)

// CommitTree は、コミットにある普通のファイルを読む。Read と Readlink は、ほかの goroutine と同時に呼んでよい。
type CommitTree struct {
	// files は、dir から数えたパスごとの、ファイル、リンク、サブモジュールの種類と、中身の名前と大きさ。
	files map[string]treeFile

	mu      sync.Mutex
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	objects objectReader
	cancel  context.CancelFunc
}

type treeFile struct {
	// mode は、fs.FileMode の種類のビット。普通のファイルは 0、リンクは fs.ModeSymlink、サブモジュールは fs.ModeIrregular
	mode   fs.FileMode
	object string
	size   int64
}

// OpenCommit は、dir があるリポジトリの commit のファイルを読む CommitTree を返す。使い終えたら Close を呼ぶ。
// 作業中のフォルダ、ブランチ、索引、.git の中は変えない。
func OpenCommit(ctx context.Context, dir, commit string) (*CommitTree, error) {
	prefix, err := output(dir, readCommand(ctx, "rev-parse", "--show-prefix"))
	if err != nil {
		return nil, gitError(ctx, "open commit", err)
	}

	list, err := output(dir, readCommand(ctx,
		"ls-tree", "-r", "-l", "-z", "--full-tree", "--end-of-options", commit+"^{tree}"))
	if err != nil {
		return nil, gitError(ctx, "open commit", err)
	}

	files := treeFiles(list, folderIn(string(bytes.TrimSuffix(prefix, []byte("\n"))), treePaths(list)))

	// Close の後に読み残した中身を書けずに待つ git を止める
	ctx, cancel := context.WithCancel(ctx)

	cmd := readCommand(ctx, "cat-file", "--batch")
	cmd.Dir = dir

	stdin, err := cmd.StdinPipe()
	if err == nil {
		var stdout io.Reader
		if stdout, err = cmd.StdoutPipe(); err == nil {
			if err = cmd.Start(); err == nil {
				return &CommitTree{
					files: files, cmd: cmd, stdin: stdin, objects: objectReader{stdin, bufio.NewReader(stdout)},
					cancel: cancel,
				}, nil
			}
		}
	}

	cancel()

	return nil, fmt.Errorf("open commit: cat-file: %w", err)
}

// ls-tree -l -z は、ファイルごとに「モード 種類 名前 大きさ」、タブ、パスを返す。大きさの前は、桁をそろえる空白が続く。
// サブモジュールの大きさは - になる
func treeFiles(list []byte, prefix string) map[string]treeFile {
	files := map[string]treeFile{}

	for line := range bytes.SplitSeq(bytes.TrimSuffix(list, []byte{0}), []byte{0}) {
		info, path, _ := bytes.Cut(line, []byte("\t"))
		fields := strings.Fields(string(info))
		rest, inside := strings.CutPrefix(string(path), prefix)

		if len(fields) != 4 || !inside {
			continue
		}

		file := treeFile{object: fields[2]}

		switch fields[0] {
		case "100644", "100755":
		case linkMode:
			file.mode = fs.ModeSymlink
		case submoduleMode:
			file.mode = fs.ModeIrregular
		default:
			continue
		}

		if size, err := strconv.ParseInt(fields[3], 10, 64); err == nil {
			file.size = size
		} else if file.mode != fs.ModeIrregular {
			continue
		}

		files[rest] = file
	}

	return files
}

// Size は、path がコミットにある普通のファイルなら、その大きさを返す。
// リンクは読まない。作業中のフォルダと違い、根の中を指すリンクも、先を探さない
func (t *CommitTree) Size(path string) (int64, bool) {
	f, ok := t.files[path]

	return f.size, ok && f.mode == 0
}

// Read は、path の普通のファイルの中身を返す。
func (t *CommitTree) Read(path string) ([]byte, error) {
	f, ok := t.files[path]
	if !ok || f.mode != 0 {
		return nil, fmt.Errorf("read %s: %w", path, errBadObject)
	}

	return t.readObject(f.object)
}

// Type は、path の種類を、リンクをたどらずに返す。普通のファイルは 0、フォルダは fs.ModeDir、
// リンクは fs.ModeSymlink、サブモジュールは fs.ModeIrregular にする。なければ fs.ErrNotExist を返す。
// コミットはフォルダを持たないので、下にファイルのあるパスをフォルダとする。
func (t *CommitTree) Type(path string) (fs.FileMode, error) {
	if f, ok := t.files[path]; ok {
		return f.mode, nil
	}

	for p := range t.files {
		if strings.HasPrefix(p, path+"/") {
			return fs.ModeDir, nil
		}
	}

	return 0, fmt.Errorf("type of %s: %w", path, fs.ErrNotExist)
}

// Readlink は、path のリンクが指す先を返す。
func (t *CommitTree) Readlink(path string) (string, error) {
	f, ok := t.files[path]
	if !ok || f.mode != fs.ModeSymlink {
		return "", fmt.Errorf("read link %s: %w", path, errBadObject)
	}

	target, err := t.readObject(f.object)

	return string(target), err
}

// Close は、読むのに使う git を終える。
func (t *CommitTree) Close() error {
	t.stdin.Close()

	err := t.cmd.Wait()
	t.cancel()

	if err != nil {
		return fmt.Errorf("close commit: %w", err)
	}

	return nil
}

func (t *CommitTree) readObject(object string) ([]byte, error) {
	t.mu.Lock()
	defer t.mu.Unlock()

	return t.objects.read(object)
}
