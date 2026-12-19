package domain

import (
	"reflect"
	"testing"
)

func TestFileMapOf(t *testing.T) {
	t.Parallel()

	a := calling([]string{"b.B > a.A", "a.A > c.C", "a.A > b.helper"})
	a.Files = append(a.Files, File{Path: "t.go"}, File{Path: "a_test.go"})
	a.Uses = []Use{
		{File: "b.go", UsedFile: "a.go"},
		// b.go は a.go を呼ぶので、使われる側には出さない
		{File: "a.go", UsedFile: "b.go"},
		{File: "a.go", UsedFile: "t.go"},
		{File: "a.go", UsedFile: "c.go"},
		{File: "c.go", UsedFile: "t.go"},
		{File: "a_test.go", UsedFile: "a.go"},
	}

	got := FileMapOf(a, "a.go")

	var users []string
	for _, impact := range got.Users {
		users = append(users, impact.File.Path)
	}

	if want := []string{"b.go"}; !reflect.DeepEqual(users, want) {
		t.Errorf("FileMapOf().Users = %q, want %q", users, want)
	}

	if want := []File{{Path: "c.go"}, {Path: "t.go"}}; !reflect.DeepEqual(got.Used, want) {
		t.Errorf("FileMapOf().Used = %v, want %v", got.Used, want)
	}

	if got := FileMapOf(a, "x.go"); got.Users != nil || got.Used != nil {
		t.Errorf("FileMapOf() of an unknown file = %+v, want empty", got)
	}
}
