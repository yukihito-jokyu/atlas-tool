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
		Functions: []Function{
			{FullName: "m/a.A", File: "a/a.go"},
			{FullName: "m/a.B", File: "a/a.go"},
			{FullName: "m/a.TestA", File: "a/a_test.go"},
			{FullName: "m/b.B", File: "b/b.go"},
		},
	}

	want := []FileSize{
		{File: File{Path: "a/a.go", Package: "m/a"}, Functions: 2},
		{File: File{Path: "a/a_test.go", Package: "m/a"}, Functions: 1},
		{File: File{Path: "a/types.go", Package: "m/a"}, Functions: 0},
		{File: File{Path: "b/b.go", Package: "m/b"}, Functions: 1},
	}

	if got := FileSizesOf(a); !reflect.DeepEqual(got, want) {
		t.Errorf("FileSizesOf() = %+v, want %+v", got, want)
	}
}
