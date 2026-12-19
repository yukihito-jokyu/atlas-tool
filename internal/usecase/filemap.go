package usecase

import (
	"fmt"
	"slices"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// FileView は、ファイルの図に描く、選んだファイルの前後（MAP-06）。
type FileView struct {
	// Selected は、選んでいるファイル。解析結果にないファイルを選んだときは、空にする。
	Selected domain.File
	Map      domain.FileMap
}

// FileMap は、id のプロジェクトの保存した解析結果から、path のファイルの前後を返す。
// 登録していなければ ErrProjectNotFound を、使える解析結果がなければ ErrNotAnalyzed を返す。
func (u *ProjectsUsecase) FileMap(id, path string) (FileView, error) {
	analysis, err := u.savedAnalysis(id)
	if err != nil {
		return FileView{}, fmt.Errorf("read file map of %s: %w", id, err)
	}

	i := slices.IndexFunc(analysis.Files, func(f domain.File) bool { return f.Path == path })
	if i < 0 {
		return FileView{}, nil
	}

	return FileView{Selected: analysis.Files[i], Map: domain.FileMapOf(analysis, path)}, nil
}
