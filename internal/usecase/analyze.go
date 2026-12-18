// Package usecase は、保存、解析、git を interface 越しに使い、利用者の操作を進める。
package usecase

import (
	"context"
	"fmt"
	"time"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// AnalysisStore は、プロジェクトごとの解析結果を保存する。
type AnalysisStore interface {
	// Analysis は、保存した解析結果を返す。保存していないときと、読めないときは、エラーを返す。
	Analysis(id string) (*domain.Analysis, error)
	SaveAnalysis(id string, analysis *domain.Analysis) error
}

// LoadFunc は、dir のリポジトリを、skip のフォルダを除いて解析する。
type LoadFunc func(ctx context.Context, dir string, skip []string) (*domain.Analysis, error)

// CommitFunc は、dir の今のコミットを返す。中身がコミットと同じと言えなければ、空を返す。
type CommitFunc func(ctx context.Context, dir string) string

// AnalyzeUsecase は、プロジェクトの解析結果を用意する。
type AnalyzeUsecase struct {
	store    AnalysisStore
	load     LoadFunc
	commit   CommitFunc
	analyzer string
	now      func() time.Time
}

// NewAnalyzeUsecase は、AnalyzeUsecase を返す。analyzer は、解析するプログラムを見分ける値で、空なら保存した結果を使わない。
func NewAnalyzeUsecase(
	store AnalysisStore, load LoadFunc, commit CommitFunc, analyzer string, now func() time.Time,
) *AnalyzeUsecase {
	return &AnalyzeUsecase{store: store, load: load, commit: commit, analyzer: analyzer, now: now}
}

// Open は、project の解析結果を返す。保存した結果が今のコミットと条件のものなら、解析せずにそれを返す。
// そうでなければ解析し、結果を保存する。解析に失敗したら、保存した結果を残して、エラーを返す。
func (u *AnalyzeUsecase) Open(ctx context.Context, project domain.Project) (*domain.Analysis, error) {
	commit := u.commit(ctx, project.Dir)
	condition := domain.Condition{Skip: project.Skip, Analyzer: u.analyzer}

	if saved, err := u.store.Analysis(project.ID); err == nil && saved.Reusable(commit, condition) {
		return saved, nil
	}

	analysis, err := u.load(ctx, project.Dir, project.Skip)
	if err != nil {
		return nil, fmt.Errorf("analyze %s: %w", project.ID, err)
	}

	// 解析の間にコミットか変更が変わると、どちらの中身を解析したかわからない。
	if u.commit(ctx, project.Dir) != commit {
		commit = ""
	}

	analysis.Commit = commit
	analysis.Condition = condition
	analysis.Finished = u.now()

	if err := u.store.SaveAnalysis(project.ID, analysis); err != nil {
		return nil, fmt.Errorf("save analysis of %s: %w", project.ID, err)
	}

	return analysis, nil
}
