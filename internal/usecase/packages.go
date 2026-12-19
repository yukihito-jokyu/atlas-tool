package usecase

import (
	"fmt"
	"slices"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// PackageView は、パッケージの図と、選んだパッケージを直すと影響を受けるパッケージ。
type PackageView struct {
	Map domain.PackageMap
	// Selected は、選んでいるパッケージの Path。選んでいないときと、解析結果にないパッケージを選んだときは空にする。
	Selected string
	// Impacts は、Selected を import している側へ、段の上限なくたどったもの。
	Impacts []domain.Impact[domain.Package, domain.Import]
}

// Packages は、id のプロジェクトの保存した解析結果から、パッケージの図を返す。selected は、選んだパッケージの Path。
// 登録していなければ ErrProjectNotFound を、使える解析結果がなければ ErrNotAnalyzed を返す。
func (u *ProjectsUsecase) Packages(id, selected string) (PackageView, error) {
	analysis, err := u.savedAnalysis(id)
	if err != nil {
		return PackageView{}, fmt.Errorf("read packages of %s: %w", id, err)
	}

	view := PackageView{Map: domain.PackageMapOf(analysis)}
	if slices.ContainsFunc(analysis.Packages, func(p domain.Package) bool { return p.Path == selected }) {
		view.Selected = selected
		view.Impacts = domain.ImpactOfPackages(analysis, []string{selected}, 0)
	}

	return view, nil
}

// Files は、id のプロジェクトの保存した解析結果から、フォルダとファイルの木に出すファイルを、Path の順に返す（DIR-02）。
// 登録していなければ ErrProjectNotFound を、使える解析結果がなければ ErrNotAnalyzed を返す。
func (u *ProjectsUsecase) Files(id string) ([]domain.FileSize, error) {
	analysis, err := u.savedAnalysis(id)
	if err != nil {
		return nil, fmt.Errorf("read files of %s: %w", id, err)
	}

	return domain.FileSizesOf(analysis), nil
}

// widePackages は、直すと影響が広いパッケージを出す数（DIR-04）。
const widePackages = 5

// Overview は、リポジトリの全体の数と、循環する依存と、直すと影響が広いパッケージ（DIR-03、DIR-04）。
type Overview struct {
	Totals domain.Totals
	// Cycles は、domain.FolderCycles の経路。
	Cycles [][]string
	// WidePackages は、届くパッケージの数が多い順に、widePackages 件まで。
	WidePackages []domain.WidePackage
}

// Overview は、id のプロジェクトの保存した解析結果から、全体の数と、直すと影響が広いパッケージを返す。
// 登録していなければ ErrProjectNotFound を、使える解析結果がなければ ErrNotAnalyzed を返す。
func (u *ProjectsUsecase) Overview(id string) (Overview, error) {
	analysis, err := u.savedAnalysis(id)
	if err != nil {
		return Overview{}, fmt.Errorf("read overview of %s: %w", id, err)
	}

	return Overview{
		Totals:       domain.TotalsOf(analysis),
		Cycles:       domain.FolderCycles(analysis),
		WidePackages: domain.WidePackagesOf(analysis, widePackages),
	}, nil
}

// savedAnalysis は、登録していなければ ErrProjectNotFound を、使える解析結果がなければ ErrNotAnalyzed を返す。
func (u *ProjectsUsecase) savedAnalysis(id string) (*domain.Analysis, error) {
	_, analysis, err := u.savedProject(id)
	if err != nil {
		return nil, err
	}

	return analysis, nil
}

// savedProject は、savedAnalysis と同じく解析結果を読み、プロジェクトも返す。
func (u *ProjectsUsecase) savedProject(id string) (domain.Project, *domain.Analysis, error) {
	projects, err := u.saved.Projects()
	if err != nil {
		return domain.Project{}, nil, fmt.Errorf("read projects: %w", err)
	}

	i := slices.IndexFunc(projects, func(p domain.Project) bool { return p.ID == id })
	if i < 0 {
		return domain.Project{}, nil, ErrProjectNotFound
	}

	analysis, err := u.saved.Analysis(id)
	if err != nil {
		return domain.Project{}, nil, fmt.Errorf("%w: %w", ErrNotAnalyzed, err)
	}

	return projects[i], analysis, nil
}
