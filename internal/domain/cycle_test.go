package domain

import (
	"path"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestFolderCycles(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		imports []string
		want    [][]string
	}{
		{
			"循環なし",
			[]string{"a/x/x.go > b/y", "b/y/y.go > c", "a/x/x.go > c", "a/x/x.go > a/z", "c/c.go > fmt"},
			nil,
		},
		{
			"2 つのフォルダ",
			[]string{"b/x/x.go > a/y", "a/z/z.go > b/w", "b/v/v.go > a/y"},
			[][]string{{"a", "b", "a"}},
		},
		{
			"4 つのフォルダ",
			[]string{"a/x/x.go > d/y", "d/z/z.go > b", "b/b.go > c/y", "c/z/z.go > a/y"},
			[][]string{{"a", "d", "b", "c", "a"}},
		},
		{
			"深い階層",
			[]string{"in/app/a/x/x.go > in/app/b/y", "in/app/b/z/z.go > in/app/a/w"},
			[][]string{{"in/app/a", "in/app/b", "in/app/a"}},
		},
		{
			"別の階層に 2 つ",
			[]string{"b/x/x.go > c/y", "c/z/z.go > b/w", "a/m/x/x.go > a/n/y", "a/n/z/z.go > a/m/w"},
			[][]string{{"a/m", "a/n", "a/m"}, {"b", "c", "b"}},
		},
		{
			"同じフォルダを通る 2 つ",
			[]string{"a/x/x.go > b/x", "b/y/y.go > a/y", "b/y/y.go > c/x", "c/y/y.go > b/x"},
			[][]string{{"a", "b", "a"}, {"b", "c", "b"}},
		},
		{
			"逆回り",
			[]string{
				"a/1/a.go > b/2",
				"b/1/b.go > c/2",
				"c/1/c.go > a/2",
				"a/3/a.go > c/4",
				"c/3/c.go > b/4",
				"b/3/b.go > a/4",
			},
			[][]string{{"a", "b", "a"}, {"a", "c", "a"}, {"b", "c", "b"}},
		},
		{
			"テストのファイルの import だけで循環する",
			[]string{"a/x/x.go > b/y", "b/y/y_test.go > a/x", "b/y/y_test.go > b/y"},
			nil,
		},
		{
			"子のフォルダと並ぶパッケージ",
			[]string{"a/a.go > a/b/x", "a/b/y/y.go > a", "root.go > c/x", "c/y/y.go > ."},
			[][]string{{".", "c", "."}, {"a", "a/b", "a"}},
		},
		{
			"子のフォルダと並ぶパッケージは、子のフォルダと別に数える",
			[]string{"a/a.go > a/b", "a/c/c.go > a"},
			nil,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			a := importing(tc.imports)

			for range 20 {
				if got := FolderCycles(a); !reflect.DeepEqual(got, tc.want) {
					t.Fatalf("FolderCycles() = %v, want %v", got, tc.want)
				}

				slices.Reverse(a.Imports)
			}
		})
	}
}

func importing(lines []string) *Analysis {
	a := &Analysis{}

	for _, line := range lines {
		file, dir, _ := strings.Cut(line, " > ")
		a.Imports = append(a.Imports, Import{File: file, Package: path.Join("example.com/app", dir)})

		for _, dir := range []string{path.Dir(file), dir} {
			if dir != "fmt" {
				a.Packages = append(a.Packages, Package{Path: path.Join("example.com/app", dir), Dir: dir})
			}
		}
	}

	return a
}
