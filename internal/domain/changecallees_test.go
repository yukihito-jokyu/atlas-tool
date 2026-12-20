package domain

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

// DIF-09。一覧と図の関数と段は、どちらも Places から作る。図の線は、段を決めた呼び出しの相手をすべて指す。
// 期待する関数、段、相手は、前と後の呼び出しから、別に数える。
func TestChangeReviewCalleesMatchTheCallsOfEachSide(t *testing.T) {
	t.Parallel()

	// 比べた線の数。乱数の偏りで、確かめたいものが 1 つも出ないことを防ぐ
	lines, befores, longs := 0, 0, 0

	for seed := range uint64(3000) {
		random := rand.New(rand.NewPCG(seed, 0)) //nolint:gosec // 同じ種から同じ例を作る
		change := randomChange(random)
		limit := random.IntN(4)
		review := ReviewOf(change.Changes, calling(change.sides[0]), calling(change.sides[1]), limit)

		if want := change.countPlaces(limit); len(review.Places) != want {
			t.Fatalf("seed %d: %d places, want %d", seed, len(review.Places), want)
		}

		for _, place := range review.Places {
			got, want := calleeNames(review, place), change.calleesOf(place)
			if place.Depth != change.depth(place.FullName) || !slices.Equal(got, want) {
				t.Fatalf("seed %d: %+v calls %q, want depth %d calling %q",
					seed, place, got, change.depth(place.FullName), want)
			}

			lines += len(got)
			befores += oneIf(place.Before)
			longs += oneIf(place.Depth > 1 && review.Places[place.Callees[0]].Depth < place.Depth-1)
		}
	}

	if lines < 5000 || befores < 1000 || longs < 10 {
		t.Errorf("compared %d lines, %d places of the code before, %d long lines, want more", lines, befores, longs)
	}
}

// 呼ぶ相手の名前は前のコードのもので、モジュールの名前を変えると、一覧の関数の名前と違う。
func TestChangeReviewCalleesOfTheCodeBeforeWithOtherNames(t *testing.T) {
	t.Parallel()

	call := func(caller, callee, file string) Call {
		return Call{Caller: caller, Callee: callee, File: file, Line: 4, Kind: CallDirect}
	}
	before := analysisOf("old a.go 3-5 A; old b.go 3-5 B; old c.go 3-5 C", "")
	before.Calls = []Call{call("old.B", "old.A", "b.go"), call("old.C", "old.B", "c.go")}
	after := analysisOf("new a.go 3-5 A2; new b.go 3-5 B; new c.go 3-5 C", "")

	review := ReviewOf(Changes{Files: modified("a.go", 3, 1, 3, 1)}, before, after, 0)

	if places := describePlaces(review); !slices.Equal(places, []string{"1 new.B before", "2 new.C before"}) {
		t.Fatalf("places = %q", places)
	}

	for i, place := range review.Places {
		if !slices.Equal(place.Callees, []int{0}) {
			t.Errorf("callees of place %d = %v, want the only one a step nearer", i, place.Callees)
		}
	}
}

// 同じ短い名前の関数を変えても、別の関数を指す。移した関数は、両方のファイルに同じ番号で出る。
func TestChangeReviewNumbersChangedFunctions(t *testing.T) {
	t.Parallel()

	before := analysisOf("x x.go 1-5 Save; y y.go 1-5 Save; y z.go 11-15 Moved; u u.go 1-5 Use", "")
	after := analysisOf("x x.go 1-5 Save; y y.go 1-5 Save; y y.go 11-15 Moved; u u.go 1-5 Use", "")
	after.Calls = []Call{
		{Caller: "u.Use", Callee: "y.Save", File: "u.go", Line: 2, Kind: CallDirect},
		{Caller: "u.Use", Callee: "y.Moved", File: "u.go", Line: 3, Kind: CallDirect},
		{Caller: "u.Use", Callee: "y.Moved", File: "u.go", Line: 4, Kind: CallDirect},
	}

	review := ReviewOf(Changes{Files: slices.Concat(
		modified("x.go", 2, 1, 2, 1), modified("y.go", 2, 1, 2, 1, 10, 0, 11, 5), modified("z.go", 11, 5, 10, 0),
	)}, before, after, 0)

	var got []string

	for _, file := range review.Files {
		for _, fn := range file.Functions {
			got = append(got, fmt.Sprintf("%d %s %s", fn.ID, file.File, fn.Name))
		}
	}

	want := []string{"0 x.go Save", "1 y.go Save", "2 y.go Moved", "2 z.go Moved"}
	if !slices.Equal(got, want) {
		t.Errorf("changed functions = %q, want %q", got, want)
	}

	if len(review.Places) != 1 || !slices.Equal(review.Places[0].Callees, []int{1, 2}) {
		t.Errorf("places = %+v, want only Use calling 1 and 2", review.Places)
	}
}

// 中身を変えずに本体の関数をテストのファイルへ移しても、変える前の本体では、影響する関数だった。
func TestChangeReviewKeepsFunctionsMovedToTests(t *testing.T) {
	t.Parallel()

	before := analysisOf("p x.go 3-5 X; p b.go 3-5 Fake; p a.go 3-5 Use", "")
	before.Calls = []Call{
		{Caller: "p.Fake", Callee: "p.X", File: "b.go", Line: 4, Kind: CallDirect},
		{Caller: "p.Use", Callee: "p.Fake", File: "a.go", Line: 4, Kind: CallInterface},
	}
	after := analysisOf("p x.go 3-5 X; p b_test.go 3-5 Fake; p a.go 3-5 Use", "")
	after.Calls = []Call{{Caller: "p.Fake", Callee: "p.X", File: "b_test.go", Line: 4, Kind: CallDirect}}

	review := ReviewOf(Changes{Files: append(modified("x.go", 4, 1, 4, 1),
		ChangedFile{Path: "b_test.go", OldPath: "b.go", Status: ChangeRenamed})}, before, after, 0)

	if places := describePlaces(review); !slices.Equal(places, []string{"1 p.Fake before", "2 p.Use before"}) {
		t.Fatalf("places = %q", places)
	}

	if review.Places[0].File != "b.go" {
		t.Errorf("Fake is in %s, want the file before the move", review.Places[0].File)
	}

	for i, place := range review.Places {
		if !slices.Equal(place.Callees, []int{0}) {
			t.Errorf("callees of place %d = %v, want the only one a step nearer", i, place.Callees)
		}
	}
}

func oneIf(is bool) int {
	if is {
		return 1
	}

	return 0
}

// calleeNames は、place の Callees の FullName を、名前の順に返す。
func calleeNames(review ChangeReview, place ReviewPlace) []string {
	var names []string

	for _, number := range place.Callees {
		if place.Depth > 1 {
			names = append(names, review.Places[number].FullName)

			continue
		}

		for _, file := range review.Files {
			for _, fn := range file.Functions {
				if fn.ID == number {
					names = append(names, strings.TrimSuffix(file.File, ".go")+"."+fn.Name)
				}
			}
		}
	}

	slices.Sort(names)

	return names
}

// madeChange は、乱数で作った変更。
type madeChange struct {
	Changes

	changed []string
	// sides は、calling の形で書いた、前と後の呼び出し。
	sides [2][]string
	// steps は、前と後のコードの、変えた関数から呼んでいる側へ数えた段。変えた関数は 0 にする。
	steps [2]map[string]int
}

// randomChange は、輪や自分への呼び出しもある変更を作る。どの関数も、1 つのファイルに 1 つだけある。
func randomChange(random *rand.Rand) madeChange {
	count := 4 + random.IntN(12)
	name := func(i int) string {
		if i%5 == 2 {
			return fmt.Sprintf("p%d_test.TestF%d", i, i)
		}

		return fmt.Sprintf("p%d.F%d", i, i)
	}

	var made madeChange

	for i := range 1 + random.IntN(3) {
		made.changed = append(made.changed, name(i))
		made.Files = append(made.Files,
			ChangedFile{Path: fileOf(name(i)), Status: ChangeModified, Lines: lineChanges(1, 99, 1, 99)})
	}

	// 片側にしかない関数
	var missing [2]string

	if len(made.Files) > 1 {
		side := random.IntN(2)
		missing[side] = name(1)
		made.Files[1].Status = []ChangeStatus{ChangeAdded, ChangeDeleted}[side]
	}

	for i := range count * 3 {
		caller, callee, kind, skipped := name(random.IntN(count)), name(random.IntN(count)), CallDirect, random.IntN(4)
		// 呼び出しのない関数も、両側に置く
		if i < count {
			caller, callee, kind, skipped = name(i), "lib.None", CallFuncValue, len(missing)
		}

		for side, gone := range missing {
			if skipped != side && caller != gone && callee != gone {
				made.sides[side] = append(made.sides[side], caller+" > "+callee+" "+string(kind))
			}
		}
	}

	for side := range made.sides {
		made.steps[side] = made.stepsIn(side)
	}

	return made
}

// stepsIn は、side のコードの段を数える。テストの関数からは、テストの関数にだけ進む。
func (m madeChange) stepsIn(side int) map[string]int {
	steps := map[string]int{}
	for _, name := range m.changed {
		steps[name] = 0
	}

	for step := 0; ; step++ {
		size := len(steps)

		for _, call := range m.sides[side] {
			caller, callee := splitCall(call)
			found, isCalleeKnown := steps[callee]
			_, isCallerKnown := steps[caller]

			if isCalleeKnown && found == step && !isCallerKnown && (isTestName(caller) || !isTestName(callee)) {
				steps[caller] = step + 1
			}
		}

		if len(steps) == size {
			return steps
		}
	}
}

// depth は、前と後の近いほうの段を返す。どちらでもたどれなければ -1 を返す。
func (m madeChange) depth(name string) int {
	nearest := -1

	for _, steps := range m.steps {
		if step, ok := steps[name]; ok && (nearest < 0 || step < nearest) {
			nearest = step
		}
	}

	return nearest
}

func (m madeChange) countPlaces(limit int) int {
	names := map[string]bool{}

	for _, steps := range m.steps {
		for name := range steps {
			depth := m.depth(name)
			if depth > 0 && (limit == 0 || depth <= limit) && !isTestName(name) {
				names[name] = true
			}
		}
	}

	return len(names)
}

// calleesOf は、place の側のコードで、place が呼ぶ、1 つ手前の段の関数を、名前の順に返す。
func (m madeChange) calleesOf(place ReviewPlace) []string {
	side := 1
	if place.Before {
		side = 0
	}

	var names []string

	for _, call := range m.sides[side] {
		caller, callee := splitCall(call)
		step, ok := m.steps[side][callee]

		if ok && caller == place.FullName && step == m.steps[side][caller]-1 && !isTestName(callee) {
			names = append(names, callee)
		}
	}

	slices.Sort(names)

	return slices.Compact(names)
}

func splitCall(call string) (string, string) {
	words := strings.Fields(call)

	return words[0], words[2]
}

func isTestName(name string) bool {
	return isTestFile(fileOf(name))
}
