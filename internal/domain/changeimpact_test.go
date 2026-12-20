package domain

import (
	"reflect"
	"strings"
	"testing"
)

// DIF-06
func TestFunctionChangesImpacts(t *testing.T) {
	t.Parallel()

	deleted := ChangedFile{Path: "gone.go", Status: ChangeDeleted, Lines: lineChanges(1, 9, 0, 0)}
	changed := func(path string) ChangedFile {
		return ChangedFile{Path: path, Status: ChangeModified, Lines: lineChanges(1, 9, 1, 9)}
	}

	cases := map[string]struct {
		files         []ChangedFile
		before, after []string
		limit         int
		want          []string
	}{
		"changed and added functions, and those no longer called": {
			files:  []ChangedFile{changed("a.go"), {Path: "n.go", Status: ChangeAdded, Lines: lineChanges(0, 0, 1, 9)}},
			before: []string{"a.A > x.X", "old.Old > a.A"},
			after:  []string{"a.A > x.X", "b.B > a.A", "c.C > n.N"},
			want:   []string{"1 b.B > a.A", "1 c.C > n.N", "1 old.Old > a.A (before)"},
		},
		"deleted function, in the code before": {
			files:  []ChangedFile{deleted},
			before: []string{"b.B > gone.A interface", "c.C > b.B", "b_test.TestB > b.B"},
			after:  []string{"c.C > b.B", "b_test.TestB > b.B"},
			want:   []string{"1 b.B > gone.A (before)", "2 b_test.TestB > b.B (before)", "2 c.C > b.B (before)"},
		},
		"changed function that the interface no longer reaches": {
			files:  []ChangedFile{changed("a.go")},
			before: []string{"b.B > a.A interface", "c.C > b.B"},
			after:  []string{"a.A > x.X", "c.C > b.B"},
			want:   []string{"1 b.B > a.A (before)", "2 c.C > b.B (before)"},
		},
		"changed functions are not impacted": {
			files:  []ChangedFile{deleted, changed("b.go")},
			before: []string{"b.B > gone.A", "c.C > b.B"},
			after:  []string{"b.B > x.X", "c.C > b.B"},
			want:   []string{"1 c.C > b.B"},
		},
		"the nearer one, and the code after when the same": {
			files:  []ChangedFile{deleted, changed("a.go")},
			before: []string{"b.B > gone.A", "c.C > gone.A", "b.B > m.M", "m.M > a.A", "c.C > a.A"},
			after:  []string{"b.B > m.M", "m.M > a.A", "c.C > a.A"},
			want:   []string{"1 b.B > gone.A (before)", "1 c.C > a.A", "1 m.M > a.A"},
		},
		"limit": {
			files:  []ChangedFile{deleted, changed("a.go")},
			before: []string{"b.B > gone.A", "c.C > b.B", "d.D > a.A", "e.E > d.D"},
			after:  []string{"c.C > b.B", "d.D > a.A", "e.E > d.D"},
			limit:  1,
			want:   []string{"1 b.B > gone.A (before)", "1 d.D > a.A"},
		},
		"caller that cannot be read any more": {
			files:  []ChangedFile{deleted},
			before: []string{"b.B > gone.A"},
			want:   []string{"1 b.B > gone.A (before)"},
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			before, after := calling(c.before), calling(c.after)
			got := FunctionChangesOf(Changes{Files: c.files}, before, after, c.limit)

			if found := describeImpacts(got.Impacts); !reflect.DeepEqual(found, c.want) {
				t.Errorf("impacts = %q, want %q", found, c.want)
			}
		})
	}
}

// 名前を変えたときも、前の名前のまま呼んでいる所が残ることがある。埋め込んだ型の同じ名前のメソッドへ、呼ぶ先が黙って移るときなど。
func TestFunctionChangesImpactsOfTheNameBefore(t *testing.T) {
	t.Parallel()

	before := analysisOf("app a.go 3-5 A; app b.go 3-5 B; app c.go 3-5 C", "")
	before.Calls = []Call{{Caller: "app.B", Callee: "app.A", File: "b.go", Line: 4, Kind: CallDirect}}
	after := analysisOf("app a.go 3-5 A2; app b.go 13-15 B; app c.go 3-5 C", "")
	after.Calls = []Call{{Caller: "app.C", Callee: "app.A2", File: "c.go", Line: 4, Kind: CallDirect}}

	files := append(modified("a.go", 3, 1, 3, 1), modified("b.go", 0, 0, 1, 10)...)
	got := FunctionChangesOf(Changes{Files: files}, before, after, 0)

	want := []ChangeImpact{
		{Target: after.Functions[1], Depth: 1, Links: before.Calls, Before: true},
		{Target: after.Functions[2], Depth: 1, Links: after.Calls},
	}
	if !reflect.DeepEqual(got.Impacts, want) {
		t.Errorf("impacts = %+v, want %+v", got.Impacts, want)
	}
}

// init は同じ名前がいくつもあり、モジュールの名前を変えると FullName も変わる。
func TestFunctionChangesImpactsOfAnInitInAnUnchangedFile(t *testing.T) {
	t.Parallel()

	before := analysisOf("old a.go 3-5 A; old i.go 3-5 init; old i.go 7-9 init", "")
	before.Calls = []Call{{Caller: "old.init", Callee: "old.A", File: "i.go", Line: 4, Kind: CallDirect}}
	after := analysisOf("new a.go 3-5 A2; new i.go 3-5 init; new i.go 7-9 init", "")
	after.Calls = []Call{{Caller: "new.init", Callee: "new.A2", File: "i.go", Line: 4, Kind: CallDirect}}

	got := FunctionChangesOf(Changes{Files: modified("a.go", 3, 1, 3, 1)}, before, after, 0)

	want := []ChangeImpact{{Target: after.Functions[1], Depth: 1, Links: after.Calls}}
	if !reflect.DeepEqual(got.Impacts, want) {
		t.Errorf("impacts = %+v, want %+v", got.Impacts, want)
	}
}

func describeImpacts(impacts []ChangeImpact) []string {
	var lines []string

	for _, impact := range impacts {
		line := describe(impact.Impact)
		if impact.Before {
			line += " (before)"
		}

		lines = append(lines, strings.TrimSpace(line))
	}

	return lines
}
