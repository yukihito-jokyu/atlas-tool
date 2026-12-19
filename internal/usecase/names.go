package usecase

import (
	"fmt"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// Names は、検索欄で探す、解析したすべてのファイルと関数（SCH-01）。
type Names struct {
	Files     []domain.File
	Functions []domain.Function
}

// Names は、id のプロジェクトの保存した解析結果から、検索欄で探すファイルと関数を返す。
// 登録していなければ ErrProjectNotFound を、使える解析結果がなければ ErrNotAnalyzed を返す。
func (u *ProjectsUsecase) Names(id string) (Names, error) {
	analysis, err := u.savedAnalysis(id)
	if err != nil {
		return Names{}, fmt.Errorf("read names of %s: %w", id, err)
	}

	return Names{Files: analysis.Files, Functions: analysis.Functions}, nil
}
