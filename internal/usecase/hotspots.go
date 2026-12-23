package usecase

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// ChangeCountsFunc は、dir があるリポジトリで、since から tip までにファイルを変えたコミットの数を、dir からのパスごとに返す。
// tip が空なら、HEAD にする。
type ChangeCountsFunc func(ctx context.Context, dir, tip string, since time.Time) (map[string]int, error)

// Hotspots は、id のプロジェクトの保存した解析結果にある、テスト以外のファイルの注意度を、高い順に返す（HOT-01、HOT-06）。
// 変更回数は、since からのプロジェクトのフォルダの履歴で数える（HOT-03）。ブランチを書き出して解析した結果は、そのコミットまでの履歴で数える。注意度が同じファイルは、パスの順にする。
// 登録していなければ ErrProjectNotFound を、使える解析結果がなければ ErrNotAnalyzed を返す。
func (u *ProjectsUsecase) Hotspots(ctx context.Context, id string, since time.Time) ([]domain.Hotspot, error) {
	project, analysis, err := u.savedProject(id)
	if err != nil {
		return nil, fmt.Errorf("read hotspots of %s: %w", id, err)
	}

	var tip string
	if analysis.FromCommit {
		tip = analysis.Commit
	}

	changes, err := u.git.ChangeCounts(ctx, project.Dir, tip, since)
	if err != nil {
		return nil, fmt.Errorf("read hotspots of %s: %w", id, err)
	}

	hotspots := domain.HotspotsOf(analysis, changes)
	slices.SortStableFunc(hotspots, func(a, b domain.Hotspot) int { return cmp.Compare(b.Score(), a.Score()) })

	return hotspots, nil
}
