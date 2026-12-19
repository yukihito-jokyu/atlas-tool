package domain

import (
	"reflect"
	"testing"
)

func TestFileSizesOf(t *testing.T) {
	t.Parallel()

	a := &Analysis{
		Files: []File{
			{Path: "b/b.go", Package: "m/b"},
			{Path: "a/a_test.go", Package: "m/a"},
			{Path: "a/a.go", Package: "m/a"},
			{Path: "a/types.go", Package: "m/a"},
		},
		Uses: []Use{
			{File: "b/b.go", UsedFile: "a/a.go"},
			{File: "a/a_test.go", UsedFile: "a/a.go"},
			{File: "a/a_test.go", UsedFile: "a/types.go"},
		},
		Functions: []Function{
			{FullName: "m/a.A", File: "a/a.go"},
			{FullName: "m/a.B", File: "a/a.go"},
			{FullName: "m/a.TestA", File: "a/a_test.go"},
			{FullName: "m/b.B", File: "b/b.go"},
		},
	}

	want := []FileSize{
		{File: File{Path: "a/a.go", Package: "m/a"}, Functions: 2, Users: 1},
		{File: File{Path: "a/a_test.go", Package: "m/a"}, Functions: 1},
		{File: File{Path: "a/types.go", Package: "m/a"}, Functions: 0},
		{File: File{Path: "b/b.go", Package: "m/b"}, Functions: 1},
	}

	if got := FileSizesOf(a); !reflect.DeepEqual(got, want) {
		t.Errorf("FileSizesOf() = %+v, want %+v", got, want)
	}
}

// MAP-14。テスト以外の別のファイルから使われている数が最も多いファイル。同じ数ならパスの順で先のもの
func TestMostUsedFile(t *testing.T) {
	t.Parallel()

	sizes := func(users ...int) []FileSize {
		var got []FileSize
		for i, n := range users {
			got = append(got, FileSize{File: File{Path: string(rune('a'+i)) + ".go"}, Users: n})
		}

		return got
	}

	cases := []struct {
		name  string
		sizes []FileSize
		want  string
	}{
		{"most", sizes(1, 3, 2), "b.go"},
		{"same count", sizes(0, 2, 2), "b.go"},
		{"used by nothing", sizes(0, 0), ""},
		{"no files", nil, ""},
	}

	for _, c := range cases {
		if got := MostUsedFile(c.sizes); got != c.want {
			t.Errorf("%s: MostUsedFile() = %q, want %q", c.name, got, c.want)
		}
	}
}
