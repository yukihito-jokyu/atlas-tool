package usecase

import (
	"errors"
	"fmt"
	"reflect"
	"testing"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

func TestOverviewCountsAndListsTheWidestPackages(t *testing.T) {
	t.Parallel()

	got, err := newProjects(overviewSaved(), home).Overview("shop-api")
	if err != nil {
		t.Fatal(err)
	}

	if want := (domain.Totals{Packages: 11, Files: 11, Functions: 11}); got.Totals != want {
		t.Errorf("Totals = %+v, want %+v", got.Totals, want)
	}

	if want := [][]string{{"a", "b", "a"}}; !reflect.DeepEqual(got.Cycles, want) {
		t.Errorf("Cycles = %v, want %v", got.Cycles, want)
	}

	var wide []string
	for _, w := range got.WidePackages {
		wide = append(wide, fmt.Sprintf("%s %d", w.Package.Dir, len(w.Impacts)))
	}

	if want := []string{"p0 6", "p1 5", "p2 4", "p3 3", "p4 2"}; !reflect.DeepEqual(wide, want) {
		t.Errorf("WidePackages = %v, want %v", wide, want)
	}
}

func TestOverviewOfAnUnknownProjectIsNotFound(t *testing.T) {
	t.Parallel()

	if _, err := newProjects(packagesSaved(), home).Overview("nope"); !errors.Is(err, ErrProjectNotFound) {
		t.Errorf("Overview() error = %v, want %v", err, ErrProjectNotFound)
	}
}

func TestOverviewWithoutAReadableAnalysisIsNotAnalyzed(t *testing.T) {
	t.Parallel()

	for _, id := range []string{"old-api", "new-api"} {
		if _, err := newProjects(packagesSaved(), home).Overview(id); !errors.Is(err, ErrNotAnalyzed) {
			t.Errorf("Overview(%q) error = %v, want %v", id, err, ErrNotAnalyzed)
		}
	}
}

// DIR-03、DIR-04。p0 を p1 が、p1 を p2 が import するように 7 つをつなぎ、別に a と b のフォルダで循環させる
func overviewSaved() *savedProjects {
	a := &domain.Analysis{}

	add := func(dir string, imports ...string) {
		file := dir + "/f.go"
		a.Packages = append(a.Packages, domain.Package{Path: "m/" + dir, Dir: dir})
		a.Files = append(a.Files, domain.File{Path: file, Package: "m/" + dir})

		a.Functions = append(a.Functions, domain.Function{FullName: "m/" + dir + ".F", File: file})
		for _, to := range imports {
			a.Imports = append(a.Imports, domain.Import{File: file, Package: "m/" + to})
		}
	}

	add("p0")

	for i := 1; i < 7; i++ {
		add(fmt.Sprintf("p%d", i), fmt.Sprintf("p%d", i-1))
	}

	add("a/x", "b/y")
	add("a/w")
	add("b/y")
	add("b/z", "a/w")

	return &savedProjects{
		projects: []domain.Project{{ID: "shop-api"}},
		analyses: map[string]*domain.Analysis{"shop-api": a},
	}
}
