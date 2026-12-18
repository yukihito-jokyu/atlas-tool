// Package usecase は、保存、解析、git を interface 越しに使い、利用者の操作を進める。
package usecase

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

const tempMode = 0o700

// AnalysisStore は、プロジェクトごとの解析結果を保存する。
type AnalysisStore interface {
	// Analysis は、保存した解析結果を返す。保存していないときと、読めないときは、エラーを返す。
	Analysis(id string) (*domain.Analysis, error)
	SaveAnalysis(id string, analysis *domain.Analysis) error
	// TempDir は、解析の間だけブランチのファイルを書き出すフォルダを置く場所を返す。まだ作っていないこともある。
	TempDir() string
}

// LoadFunc は、dir のリポジトリを、skip のフォルダを除いて解析する。
type LoadFunc func(ctx context.Context, dir string, skip []string) (*domain.Analysis, error)

// CommitFunc は、dir の今のコミットを返す。中身がコミットと同じと言えなければ、空を返す。
type CommitFunc func(ctx context.Context, dir string) string

// BranchFunc は、dir があるリポジトリの branch のコミットを返す。branch が今いるブランチなら、空を返す。
type BranchFunc func(ctx context.Context, dir, branch string) (string, error)

// ExportFunc は、dir があるリポジトリの commit のファイルを、空のフォルダ into に書き出し、into の中で dir に当たるフォルダを返す。
type ExportFunc func(ctx context.Context, dir, commit, into string) (string, error)

// Git は、端末の git でリポジトリを読む。どれも、作業中のフォルダ、索引、ブランチ、HEAD、stash を変えない。
type Git struct {
	Commit CommitFunc
	Branch BranchFunc
	Export ExportFunc
}

// AnalyzeUsecase は、プロジェクトの解析結果を用意する。
type AnalyzeUsecase struct {
	store    AnalysisStore
	load     LoadFunc
	git      Git
	analyzer string
	now      func() time.Time
}

// NewAnalyzeUsecase は、AnalyzeUsecase を返す。analyzer は、解析するプログラムを見分ける値で、空なら保存した結果を使わない。
func NewAnalyzeUsecase(
	store AnalysisStore, load LoadFunc, git Git, analyzer string, now func() time.Time,
) *AnalyzeUsecase {
	return &AnalyzeUsecase{store: store, load: load, git: git, analyzer: analyzer, now: now}
}

// Open は、project の解析結果を返す。保存した結果が今のコミットと条件のものなら、解析せずにそれを返す。
// そうでなければ解析し、結果を保存する。解析に失敗したら、保存した結果を残して、エラーを返す。
// project の Branch が今いるブランチと違えば、そのコミットを一時のフォルダに書き出して解析し、解析が終われば消す。
// そうでなければ、未コミットの変更も含めて、作業中のフォルダを解析する。
func (u *AnalyzeUsecase) Open(ctx context.Context, project domain.Project) (*domain.Analysis, error) {
	var commit string

	if project.Branch != "" {
		var err error
		if commit, err = u.git.Branch(ctx, project.Dir, project.Branch); err != nil {
			return nil, fmt.Errorf("analyze %s: %w", project.ID, err)
		}
	}

	exported := commit != ""
	if !exported {
		commit = u.git.Commit(ctx, project.Dir)
	}

	condition := domain.Condition{Skip: project.Skip, Analyzer: u.analyzer}

	if saved, err := u.store.Analysis(project.ID); err == nil && saved.Reusable(commit, condition) {
		return saved, nil
	}

	var (
		analysis *domain.Analysis
		err      error
	)

	if exported {
		analysis, err = u.loadCommit(ctx, project, commit)
	} else {
		analysis, err = u.load(ctx, project.Dir, project.Skip)
	}

	if err != nil {
		return nil, fmt.Errorf("analyze %s: %w", project.ID, err)
	}

	// 解析の間にコミットか変更が変わると、どちらの中身を解析したかわからない。
	if !exported && u.git.Commit(ctx, project.Dir) != commit {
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

func (u *AnalyzeUsecase) loadCommit(
	ctx context.Context,
	project domain.Project,
	commit string,
) (*domain.Analysis, error) {
	if err := os.MkdirAll(u.store.TempDir(), tempMode); err != nil {
		return nil, fmt.Errorf("write out %s: %w", project.Branch, err)
	}

	into, err := os.MkdirTemp(u.store.TempDir(), "export-*")
	if err != nil {
		return nil, fmt.Errorf("write out %s: %w", project.Branch, err)
	}
	defer os.RemoveAll(into)

	dir, err := u.git.Export(ctx, project.Dir, commit, into)
	if err != nil {
		return nil, fmt.Errorf("write out %s: %w", project.Branch, err)
	}

	return u.load(ctx, dir, project.Skip)
}
