package usecase

import (
	"fmt"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// Tour は、id のプロジェクトの保存した解析結果から、初めて読む人がファイルを読む順番を返す（TUR-01〜TUR-03）。
// 登録していなければ ErrProjectNotFound を、使える解析結果がなければ ErrNotAnalyzed を返す。
func (u *ProjectsUsecase) Tour(id string) ([]domain.TourFile, error) {
	analysis, err := u.savedAnalysis(id)
	if err != nil {
		return nil, fmt.Errorf("read tour of %s: %w", id, err)
	}

	return domain.Tour(analysis), nil
}
