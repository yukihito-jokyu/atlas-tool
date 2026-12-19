package domain

import (
	"reflect"
	"testing"
)

func TestPackageMapOf(t *testing.T) {
	t.Parallel()

	a := &Analysis{
		Packages: []Package{
			{Path: "m/b", Dir: "b"},
			{Path: "m/a", Dir: "a"},
			{Path: "m/c", Dir: "c"},
			{Path: "m/d", Dir: "d"},
		},
		Files: []File{
			{Path: "a/a.go", Package: "m/a"},
			{Path: "a/more.go", Package: "m/a"},
			{Path: "a/a_test.go", Package: "m/a"},
			{Path: "b/b.go", Package: "m/b"},
			{Path: "c/c.go", Package: "m/c"},
			{Path: "d/d_test.go", Package: "m/d"},
		},
		Functions: []Function{
			{FullName: "m/a.A", File: "a/a.go"},
			{FullName: "m/a.More", File: "a/more.go"},
			{FullName: "m/a_test.TestA", File: "a/a_test.go"},
			{FullName: "m/b.B", File: "b/b.go"},
		},
		Imports: []Import{
			{File: "a/a.go", Package: "m/b"},
			{File: "a/more.go", Package: "m/b"},
			{File: "a/a.go", Package: "fmt"},
			{File: "a/a_test.go", Package: "m/c"},
			{File: "a/a_test.go", Package: "m/a"},
			{File: "c/c.go", Package: "m/b"},
			{File: "d/d_test.go", Package: "m/b"},
			{File: "d/d_test.go", Package: "testing"},
		},
	}

	want := PackageMap{
		Packages: []PackageSize{
			{
				Package:     Package{Path: "m/a", Dir: "a"},
				Files:       3,
				Functions:   2,
				TestFiles:   1,
				TestImports: []string{"m/c"},
			},
			{Package: Package{Path: "m/b", Dir: "b"}, Files: 1, Functions: 1},
			{Package: Package{Path: "m/c", Dir: "c"}, Files: 1, Functions: 0},
			{
				Package:     Package{Path: "m/d", Dir: "d"},
				Files:       1,
				Functions:   0,
				TestFiles:   1,
				TestImports: []string{"m/b"},
			},
		},
		Imports: []PackageImport{{From: "m/a", To: "m/b"}, {From: "m/c", To: "m/b"}},
	}

	if got := PackageMapOf(a); !reflect.DeepEqual(got, want) {
		t.Errorf("PackageMapOf() = %+v, want %+v", got, want)
	}
}
