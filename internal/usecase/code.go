package usecase

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// コードを読めない理由。
var (
	// ErrCodeNotAnalyzed は、解析の結果にないファイルを読もうとしたこと。
	ErrCodeNotAnalyzed = errors.New("file not in the analysis")
	// ErrCodeUnreadable は、解析の後に消えたか、リポジトリの外を指すリンクなどで、ファイルを読めないこと。
	ErrCodeUnreadable = errors.New("file not readable")
	// ErrCodeTooLarge は、ファイルが maxCodeSize より大きいこと。
	ErrCodeTooLarge = errors.New("file too large")
)

// Go の std と cmd で最も大きい cmd/compile/internal/ssa/opGen.go（約 3.8MiB、11 万 7 千行）まで出せる大きさ
const maxCodeSize = 4 << 20

// Code は、画面に出す 1 つのファイルのコード（MAP-11、MAP-12）。
type Code struct {
	domain.Code

	// Changed は、ファイルを解析の後に書き換えたこと。行が、解析の結果の関数とずれていることがある。
	Changed bool
}

// CommitFiles は、コミットにある普通のファイルを読む。Read は、ほかの goroutine と同時に呼んでよい。
type CommitFiles interface {
	// Size は、path がコミットにある普通のファイルなら、その大きさを返す。
	Size(path string) (int64, bool)
	Read(path string) ([]byte, error)
	// Type は、path の種類を、リンクをたどらずに fs.FileMode の種類のビットで返す。
	// 普通のファイルは 0、フォルダは fs.ModeDir、リンクは fs.ModeSymlink、サブモジュールは fs.ModeIrregular にする。
	// なければ fs.ErrNotExist を返す。
	Type(path string) (fs.FileMode, error)
	// Readlink は、path のリンクが指す先を返す。
	Readlink(path string) (string, error)
	Close() error
}

// OpenCommitFunc は、dir があるリポジトリの commit のファイルを読む CommitFiles を返す。パスは dir から数える。
type OpenCommitFunc func(ctx context.Context, dir, commit string) (CommitFiles, error)

// codeSource は、解析した中身のファイルを読む。ブランチを書き出して解析した結果は、作業中のフォルダが別のブランチなので、そのコミットから読む。
type codeSource struct {
	root   *os.Root
	commit CommitFiles
}

func (u *ProjectsUsecase) openSource(
	ctx context.Context, project domain.Project, analysis *domain.Analysis,
) (codeSource, error) {
	if analysis.FromCommit {
		commit, err := u.git.OpenCommit(ctx, project.Dir, analysis.Commit)
		if err != nil {
			if ctx.Err() != nil {
				return codeSource{}, fmt.Errorf("open commit: %w", ctx.Err())
			}

			return codeSource{}, fmt.Errorf("%w: %w", ErrCodeUnreadable, err)
		}

		return codeSource{commit: commit}, nil
	}

	root, err := os.OpenRoot(project.Dir)
	if err != nil {
		return codeSource{}, fmt.Errorf("%w: %w", ErrCodeUnreadable, err)
	}

	return codeSource{root: root}, nil
}

// read は、path の中身と、書き換えた時刻を返す。コミットの中身は書き換わらないので、時刻を空にする。
func (s codeSource) read(path string) ([]byte, time.Time, error) {
	if s.commit == nil {
		return readCode(s.root, path)
	}

	size, ok := s.commit.Size(path)

	switch {
	case !ok:
		return nil, time.Time{}, fmt.Errorf("%w: %w", ErrCodeUnreadable, fs.ErrNotExist)
	case size > maxCodeSize:
		return nil, time.Time{}, ErrCodeTooLarge
	}

	src, err := s.commit.Read(path)
	if err != nil {
		return nil, time.Time{}, fmt.Errorf("%w: %w", ErrCodeUnreadable, err)
	}

	return src, time.Time{}, nil
}

// canOpen は、read が path を読めるかを返す。
func (s codeSource) canOpen(path string) bool {
	if s.commit == nil {
		return canOpenCode(s.root, path)
	}

	size, ok := s.commit.Size(path)

	return ok && size <= maxCodeSize
}

// typeOf は、path の種類を、リンクをたどらずに返す。なければ fs.ErrNotExist を返す。
func (s codeSource) typeOf(path string) (fs.FileMode, error) {
	if s.commit != nil {
		mode, err := s.commit.Type(path)
		if err != nil {
			return 0, fmt.Errorf("type of %s: %w", path, err)
		}

		return mode, nil
	}

	info, err := s.root.Lstat(filepath.FromSlash(path))
	if err != nil {
		return 0, fmt.Errorf("type of %s: %w", path, err)
	}

	return info.Mode().Type(), nil
}

// readlink は、path のリンクが指す先を、/ で区切って返す。
func (s codeSource) readlink(path string) (string, error) {
	var (
		target string
		err    error
	)

	if s.commit != nil {
		target, err = s.commit.Readlink(path)
	} else {
		target, err = s.root.Readlink(filepath.FromSlash(path))
	}

	if err != nil {
		return "", fmt.Errorf("read link %s: %w", path, err)
	}

	return filepath.ToSlash(target), nil
}

func (s codeSource) close() {
	if s.commit != nil {
		_ = s.commit.Close()

		return
	}

	_ = s.root.Close()
}

// Code は、id のプロジェクトの保存した解析結果にある path のファイルを、プロジェクトのフォルダか、解析したコミットから読む。
// 登録していなければ ErrProjectNotFound を、使える解析結果がなければ ErrNotAnalyzed を返す。
// path が解析の結果になければ ErrCodeNotAnalyzed を、読めなければ ErrCodeUnreadable を、
// 大きすぎれば ErrCodeTooLarge を返す。
func (u *ProjectsUsecase) Code(ctx context.Context, id, path string) (Code, error) {
	project, analysis, err := u.savedProject(id)
	if err != nil {
		return Code{}, fmt.Errorf("read code of %s: %w", id, err)
	}

	// 解析の結果のパスは、.. も絶対パスも含まないので、一致するものだけを読めば、パスでフォルダの外へ出られない
	if !slices.ContainsFunc(analysis.Files, func(f domain.File) bool { return f.Path == path }) {
		return Code{}, ErrCodeNotAnalyzed
	}

	source, err := u.openSource(ctx, project, analysis)
	if err != nil {
		return Code{}, fmt.Errorf("read code of %s in %s: %w", path, id, err)
	}
	defer source.close()

	src, modified, err := source.read(path)
	if err != nil {
		return Code{}, fmt.Errorf("read code of %s in %s: %w", path, id, err)
	}

	code := domain.CodeOf(analysis, path, src, source.canOpen)

	return Code{Code: code, Changed: modified.After(analysis.Finished)}, nil
}

// readCode は、root の path を読む。
func readCode(root *os.Root, path string) ([]byte, time.Time, error) {
	file, info, err := openCode(root, path)
	if err != nil {
		return nil, time.Time{}, err
	}
	defer file.Close()

	// 開いた後に伸びたときも、上限より先は読まない
	src, err := io.ReadAll(io.LimitReader(file, maxCodeSize+1))
	if err != nil {
		return nil, time.Time{}, fmt.Errorf("%w: %w", ErrCodeUnreadable, err)
	}

	if len(src) > maxCodeSize {
		return nil, time.Time{}, ErrCodeTooLarge
	}

	return src, info.ModTime(), nil
}

// canOpenCode は、readCode が root の path を開けるかを返す。
func canOpenCode(root *os.Root, path string) bool {
	file, _, err := openCode(root, path)
	if err != nil {
		return false
	}

	_ = file.Close()

	return true
}

// openCode は、root の path を開く。リンクは、root の中を指すものだけをたどる。
func openCode(root *os.Root, path string) (*os.File, os.FileInfo, error) {
	file, err := root.Open(filepath.FromSlash(path))
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %w", ErrCodeUnreadable, err)
	}

	info, err := file.Stat()

	switch {
	case err != nil:
		err = fmt.Errorf("%w: %w", ErrCodeUnreadable, err)
	case !info.Mode().IsRegular():
		err = ErrCodeUnreadable
	case info.Size() > maxCodeSize:
		err = ErrCodeTooLarge
	}

	if err != nil {
		_ = file.Close()

		return nil, nil, err
	}

	return file, info, nil
}
