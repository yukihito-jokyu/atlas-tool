package usecase

import (
	"errors"
	"fmt"
	"io"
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

// Code は、id のプロジェクトの保存した解析結果にある path のファイルを、プロジェクトのフォルダから読む。
// 登録していなければ ErrProjectNotFound を、使える解析結果がなければ ErrNotAnalyzed を返す。
// path が解析の結果になければ ErrCodeNotAnalyzed を、読めなければ ErrCodeUnreadable を、
// 大きすぎれば ErrCodeTooLarge を返す。
func (u *ProjectsUsecase) Code(id, path string) (Code, error) {
	project, analysis, err := u.savedProject(id)
	if err != nil {
		return Code{}, fmt.Errorf("read code of %s: %w", id, err)
	}

	// 解析の結果のパスは、.. も絶対パスも含まないので、一致するものだけを読めば、パスでフォルダの外へ出られない
	if !slices.ContainsFunc(analysis.Files, func(f domain.File) bool { return f.Path == path }) {
		return Code{}, ErrCodeNotAnalyzed
	}

	src, modified, err := readCode(project.Dir, path)
	if err != nil {
		return Code{}, fmt.Errorf("read code of %s in %s: %w", path, id, err)
	}

	return Code{Code: domain.CodeOf(analysis, path, src), Changed: modified.After(analysis.Finished)}, nil
}

// readCode は、dir を根にして path を読む。リンクは、dir の中を指すものだけをたどる。
func readCode(dir, path string) ([]byte, time.Time, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, time.Time{}, fmt.Errorf("%w: %w", ErrCodeUnreadable, err)
	}
	defer root.Close()

	file, err := root.Open(filepath.FromSlash(path))
	if err != nil {
		return nil, time.Time{}, fmt.Errorf("%w: %w", ErrCodeUnreadable, err)
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		return nil, time.Time{}, fmt.Errorf("%w: %w", ErrCodeUnreadable, err)
	}

	if !info.Mode().IsRegular() {
		return nil, time.Time{}, ErrCodeUnreadable
	}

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
