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
	projects, err := u.saved.Projects()
	if err != nil {
		return PackageView{}, fmt.Errorf("read packages of %s: %w", id, err)
	}

	if !slices.ContainsFunc(projects, func(p domain.Project) bool { return p.ID == id }) {
		return PackageView{}, fmt.Errorf("read packages of %s: %w", id, ErrProjectNotFound)
	}

	analysis, err := u.saved.Analysis(id)
	if err != nil {
		return PackageView{}, fmt.Errorf("read packages of %s: %w: %w", id, ErrNotAnalyzed, err)
	}

	view := PackageView{Map: domain.PackageMapOf(analysis)}
	if slices.ContainsFunc(analysis.Packages, func(p domain.Package) bool { return p.Path == selected }) {
		view.Selected = selected
		view.Impacts = domain.ImpactOfPackages(analysis, []string{selected}, 0)
	}

	return view, nil
}
