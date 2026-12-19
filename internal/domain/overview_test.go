package domain

import (
	"cmp"
	"fmt"
	"path"
	"reflect"
	"slices"
	"testing"
)

func TestTotalsOf(t *testing.T) {
	t.Parallel()

	a := &Analysis{
		Packages: []Package{{Path: "m/a", Dir: "a"}, {Path: "m/b", Dir: "b"}, {Path: "m/t", Dir: "t"}},
		Files: []File{
			{Path: "a/a.go", Package: "m/a"},
			{Path: "a/a_test.go", Package: "m/a"},
			{Path: "b/b.go", Package: "m/b"},
			{Path: "t/t_test.go", Package: "m/t"},
		},
		Functions: []Function{
			{FullName: "m/a.A", File: "a/a.go"},
			{FullName: "m/a.TestA", File: "a/a_test.go"},
			{FullName: "m/b.B", File: "b/b.go"},
			{FullName: "m/b.C", File: "b/b.go"},
			{FullName: "m/t.TestT", File: "t/t_test.go"},
		},
	}

	if got, want := TotalsOf(a), (Totals{Packages: 3, Files: 4, Functions: 3}); got != want {
		t.Errorf("TotalsOf() = %+v, want %+v", got, want)
	}
}

func TestWidePackagesOf(t *testing.T) {
	t.Parallel()

	a := packagesImporting([]string{
		"b/b.go > a",
		"c/c.go > a",
		"c/c.go > fmt",
		"d/d.go > b",
		"d/d.go > c",
		"d/more.go > c",
		"e/e_test.go > d",
	})

	tests := []struct {
		name  string
		limit int
		want  []string
	}{
		{"すべて", 0, []string{"a 3", "b 1", "c 1"}},
		{"上限", 2, []string{"a 3", "b 1"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var got []string
			for _, wide := range WidePackagesOf(a, tc.limit) {
				got = append(got, fmt.Sprintf("%s %d", wide.Package.Dir, len(wide.Impacts)))
			}

			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("WidePackagesOf() = %q, want %q", got, tc.want)
			}
		})
	}
}

// DIR-04 の「届くパッケージ」は、ImpactOfPackages で段の上限なくたどったものと同じにする
func TestWidePackagesOfMatchesImpact(t *testing.T) {
	t.Parallel()

	a := packagesImporting([]string{
		"b/b.go > a", "c/c.go > b", "d/d.go > c", "d/d.go > a", "e/e_test.go > a", "a/a_test.go > c", "f/f.go > c",
	})

	got := map[string][]Impact[Package, Import]{}
	for _, wide := range WidePackagesOf(a, 0) {
		got[wide.Package.Path] = wide.Impacts
	}

	for _, pkg := range a.Packages {
		if want := ImpactOfPackages(a, []string{pkg.Path}, 0); !reflect.DeepEqual(got[pkg.Path], want) {
			t.Errorf("%s: WidePackagesOf() = %v, want %v", pkg.Path, got[pkg.Path], want)
		}
	}
}

// packagesImporting は、importing と同じ形の行から、パッケージを 1 回ずつにし、ファイルを持たせた解析結果を作る。
func packagesImporting(lines []string) *Analysis {
	a := importing(lines)

	slices.SortFunc(a.Packages, func(x, y Package) int { return cmp.Compare(x.Path, y.Path) })

	a.Packages = slices.Compact(a.Packages)

	for _, imp := range a.Imports {
		a.Files = append(a.Files, File{Path: imp.File, Package: path.Join("example.com/app", path.Dir(imp.File))})
	}

	slices.SortFunc(a.Files, func(x, y File) int { return cmp.Compare(x.Path, y.Path) })

	a.Files = slices.Compact(a.Files)

	return a
}
