package domain

import (
	"reflect"
	"testing"
)

// DIF-04、DIF-05。変更した関数を、差分のファイルごとに分ける。数に入らないテストには印を付け、移した関数は、どちらのファイルからもわかるようにする。
func TestChangeReviewListsChangedFunctionsByFile(t *testing.T) {
	t.Parallel()

	before := analysisOf(
		"app a.go 1-9 *T.Old; app a.go 11-13 Gone; app a.go 21-29 Moved; app b.go 1-9 B; app was.go 1-9 W", "")
	after := analysisOf(
		"app a.go 1-9 *T.New; app a.go 20-29 Added; app b.go 1-9 B; app b.go 11-19 Moved; app is.go 1-9 W; "+
			"app a_test.go 1-9 TestA", "")
	changes := Changes{Files: []ChangedFile{
		{Path: "a.go", Status: ChangeModified, Lines: lineChanges(1, 1, 1, 1, 10, 20, 10, 20)},
		{Path: "a_test.go", Status: ChangeAdded, Lines: lineChanges(0, 0, 1, 9)},
		{Path: "b.go", Status: ChangeModified, Lines: lineChanges(9, 0, 10, 10)},
		{Path: "is.go", OldPath: "was.go", Status: ChangeRenamed, Lines: lineChanges(5, 1, 5, 1)},
	}}

	want := []FileFunctions{
		{File: "a.go", Functions: []ChangedFunction{
			{Name: "T.New", OldName: "T.Old", Status: ChangeRenamed, Line: 1, OldLine: 1},
			{ID: 1, Name: "Gone", Status: ChangeDeleted, OldLine: 11},
			{ID: 2, Name: "Added", Status: ChangeAdded, Line: 20},
			{ID: 4, Name: "Moved", Status: ChangeModified, OldLine: 21, OtherFile: "b.go"},
		}},
		{
			File:      "a_test.go",
			Functions: []ChangedFunction{{ID: 3, Name: "TestA", Status: ChangeAdded, Test: true, Line: 1}},
		},
		{File: "b.go", Functions: []ChangedFunction{
			{ID: 4, Name: "Moved", Status: ChangeModified, Line: 11, OtherFile: "a.go"},
		}},
		{File: "is.go", Functions: []ChangedFunction{{ID: 5, Name: "W", Status: ChangeModified, Line: 1, OldLine: 1}}},
	}

	got := ReviewOf(changes, before, after, 0)
	if !reflect.DeepEqual(got.Files, want) {
		t.Errorf("functions by file =\n%+v\nwant\n%+v", got.Files, want)
	}

	if got.Changed != 5 {
		t.Errorf("changed = %d, want 5", got.Changed)
	}
}
