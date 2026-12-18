package usecase

import (
	"errors"
	"reflect"
	"testing"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

func TestPackagesReturnsTheMapAndTheImpactOfTheSelectedPackage(t *testing.T) {
	t.Parallel()

	got, err := newProjects(packagesSaved(), home).Packages("shop-api", "m/model")
	if err != nil {
		t.Fatal(err)
	}

	if paths := packagePaths(got.Map.Packages); !reflect.DeepEqual(paths, []string{"m/api", "m/model", "m/order"}) {
		t.Errorf("packages = %v, want every package by path", paths)
	}

	if got.Selected != "m/model" {
		t.Errorf("Selected = %q, want m/model", got.Selected)
	}

	want := map[string]int{"m/order": 1, "m/api": 2}
	if depths := impactDepths(got.Impacts); !reflect.DeepEqual(depths, want) {
		t.Errorf("impacts = %v, want %v", depths, want)
	}
}

// NAV-03。URL の値が壊れていても、選ばずに図を出す
func TestPackagesWithoutAKnownSelectionHasNoImpact(t *testing.T) {
	t.Parallel()

	for _, selected := range []string{"", "m/missing"} {
		got, err := newProjects(packagesSaved(), home).Packages("shop-api", selected)
		if err != nil {
			t.Fatal(err)
		}

		if got.Selected != "" || len(got.Impacts) != 0 || len(got.Map.Packages) != 3 {
			t.Errorf("Packages(%q) = %+v, want the map without a selection", selected, got)
		}
	}
}

func TestPackagesOfAnUnknownProjectIsNotFound(t *testing.T) {
	t.Parallel()

	if _, err := newProjects(packagesSaved(), home).Packages("nope", ""); !errors.Is(err, ErrProjectNotFound) {
		t.Errorf("Packages() error = %v, want %v", err, ErrProjectNotFound)
	}
}

// 読めない結果は、一覧と同じく未解析とする
func TestPackagesWithoutAReadableAnalysisIsNotAnalyzed(t *testing.T) {
	t.Parallel()

	for _, id := range []string{"old-api", "new-api"} {
		_, err := newProjects(packagesSaved(), home).Packages(id, "")
		if !errors.Is(err, ErrNotAnalyzed) {
			t.Errorf("Packages(%q) error = %v, want %v", id, err, ErrNotAnalyzed)
		}
	}
}

func packagePaths(sizes []domain.PackageSize) []string {
	var paths []string
	for _, size := range sizes {
		paths = append(paths, size.Package.Path)
	}

	return paths
}

func impactDepths(impacts []domain.Impact[domain.Package, domain.Import]) map[string]int {
	depths := map[string]int{}
	for _, impact := range impacts {
		depths[impact.Target.Path] = impact.Depth
	}

	return depths
}

func packagesSaved() *savedProjects {
	return &savedProjects{
		projects: []domain.Project{{ID: "shop-api"}, {ID: "old-api"}, {ID: "new-api"}},
		analyses: map[string]*domain.Analysis{
			"shop-api": {
				Packages: []domain.Package{
					{Path: "m/model", Dir: "model"}, {Path: "m/order", Dir: "order"}, {Path: "m/api", Dir: "api"},
				},
				Files: []domain.File{
					{Path: "model/model.go", Package: "m/model"},
					{Path: "order/order.go", Package: "m/order"},
					{Path: "api/api.go", Package: "m/api"},
				},
				Imports: []domain.Import{
					{File: "order/order.go", Package: "m/model", Line: 3},
					{File: "api/api.go", Package: "m/order", Line: 4},
				},
			},
		},
		errs: map[string]error{"old-api": domain.ErrOutdatedAnalysis},
	}
}
