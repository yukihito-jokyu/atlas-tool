package domain

import (
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// DIF-07、DIF-08。一覧は段の順で、テストは数にも一覧にも入らない。
func TestChangeReviewCountsPlacesWithoutTests(t *testing.T) {
	t.Parallel()

	calls := []string{
		"a.Total > b.Cut",
		"a.Place > a.Total",
		"a.Quote > a.Total",
		"h.Create > a.Place",
		"r.Routes > h.Create passed",
		"main.main > r.Routes",
		"a_test.TestTotal > a.Total",
		"a_test.TestPlace > a.Place",
		"a_test.help > a.Quote interface",
	}
	before, after := calling(calls), calling(calls)
	after.Entries = []Entry{
		{Method: "POST", Path: "/orders", Handler: "h.Create", File: "r.go", Line: 4},
		{Method: "GET", Path: "/health", Handler: "h.Health", File: "r.go", Line: 5},
	}
	before.Entries = after.Entries

	changes := Changes{Files: []ChangedFile{
		{Path: "b.go", Status: ChangeModified, Lines: lineChanges(1, 9, 1, 9)},
		{Path: "a_test.go", Status: ChangeModified, Lines: lineChanges(1, 9, 1, 9)},
	}}

	all := []string{
		"1 a.Total tested", "2 a.Place tested", "2 a.Quote", "3 h.Create POST /orders", "4 r.Routes", "5 main.main",
	}

	for limit, want := range map[int]struct {
		places           []string
		deeper, untested int
	}{
		0: {all, 0, 4},
		1: {all[:1], 5, 0},
		3: {all[:4], 2, 2},
		5: {all, 0, 4},
	} {
		got := ReviewOf(changes, before, after, limit)

		if places := describePlaces(got); !slices.Equal(places, want.places) {
			t.Errorf("limit %d: places = %q, want %q", limit, places, want.places)
		}

		if got.Changed != 1 || got.Deeper != want.deeper || got.Untested() != want.untested {
			t.Errorf("limit %d: changed %d, deeper %d, untested %d, want 1, %d, %d",
				limit, got.Changed, got.Deeper, got.Untested(), want.deeper, want.untested)
		}

		// 届く入口は、つながり（FUN-04）と同じく、段の上限に関わらず最後までたどる
		if len(got.Entries) != 1 || got.Entries[0].Path != "/orders" || got.Entries[0].Before {
			t.Errorf("limit %d: entries = %+v, want POST /orders", limit, got.Entries)
		}
	}
}

func TestChangeReviewCountsAddedDeletedAndRenamedFunctions(t *testing.T) {
	t.Parallel()

	before := analysisOf("app a.go 1-9 Old; app a.go 11-13 Gone; app a_test.go 1-9 TestGone", "")
	after := analysisOf("app a.go 1-9 New; app a.go 20-29 Added", "")
	changes := Changes{Files: []ChangedFile{
		{Path: "a.go", Status: ChangeModified, Lines: lineChanges(1, 1, 1, 1, 10, 4, 10, 20)},
		{Path: "a_test.go", Status: ChangeDeleted, Lines: lineChanges(1, 9, 0, 0)},
	}}

	if got := ReviewOf(changes, before, after, 0); got.Changed != 3 {
		t.Errorf("changed = %d, want the renamed, the deleted and the added one", got.Changed)
	}
}

// 1 つの行には、呼んでいる行と相手を、行の順に 1 度ずつ持つ。前のコードの行には、印を付ける。
func TestChangeReviewTellsWhereEachPlaceCalls(t *testing.T) {
	t.Parallel()

	before := analysisOf("app a.go 3-9 *T.A; app a.go 13-19 A2; app old.go 3-9 B; app c.go 3-9 C", "")
	before.Calls = []Call{{Caller: "app.B", Callee: "(*app.T).A", File: "old.go", Line: 5, Kind: CallDirect}}
	after := analysisOf("app a.go 3-9 *T.A; app a.go 13-19 A2; app new.go 3-9 B; app c.go 3-9 C", "")
	after.Calls = []Call{
		{Caller: "app.C", Callee: "app.A2", File: "c.go", Line: 7, Kind: CallDirect, Order: 3},
		{Caller: "app.C", Callee: "app.A2", File: "c.go", Line: 4, Kind: CallDirect, Order: 2},
		{Caller: "app.C", Callee: "app.A2", File: "c.go", Line: 4, Kind: CallPassed, Order: 1},
		{Caller: "app.C", Callee: "(*app.T).A", File: "c.go", Line: 4, Kind: CallDirect, Order: 4},
	}

	files := append(modified("a.go", 4, 1, 4, 1, 14, 1, 14, 1), ChangedFile{
		Path: "new.go", OldPath: "old.go", Status: ChangeRenamed,
	})

	got := ReviewOf(Changes{Files: files}, before, after, 0)

	want := []ReviewPlace{
		{
			Function: after.Functions[2], Depth: 1, Before: true,
			Calls:   []ReviewCall{{File: "old.go", Line: 5, Callee: "T.A"}},
			Callees: []int{0},
		},
		{
			Function: after.Functions[3], Depth: 1,
			Calls: []ReviewCall{
				{File: "c.go", Line: 4, Callee: "A2"},
				{File: "c.go", Line: 4, Callee: "T.A"},
				{File: "c.go", Line: 7, Callee: "A2"},
			},
			Callees: []int{0, 1},
		},
	}

	for i := range got.Places {
		got.Places[i].Digest = ""
	}

	if !reflect.DeepEqual(got.Places, want) {
		t.Errorf("places = %+v, want %+v", got.Places, want)
	}
}

// 受け付ける関数と登録を一緒に消した入口は、後のコードにないので、前のコードから出す。
func TestChangeReviewEntriesOfTheCodeBefore(t *testing.T) {
	t.Parallel()

	calls := []string{"h.Old > s.Save", "h.Kept > s.Save", "x.Hidden > s.Save"}
	before, after := calling(calls), calling(calls[1:])
	entry := func(path, handler string, line int) Entry {
		return Entry{Method: "GET", Path: path, Handler: handler, File: "r.go", Line: line}
	}
	before.Entries = []Entry{
		entry("/old", "h.Old", 1), entry("/kept", "h.Kept", 2), entry("", "x.Hidden", 3), entry("", "h.Old", 4),
	}
	after.Entries = []Entry{entry("/kept", "h.Renamed", 8), entry("", "x.Hidden", 9)}

	changes := Changes{Files: []ChangedFile{
		{Path: "s.go", Status: ChangeModified, Lines: lineChanges(1, 9, 1, 9)},
		{Path: "h.go", Status: ChangeModified, Lines: lineChanges(1, 9, 1, 9)},
	}}

	want := []ReviewEntry{
		{after.Entries[0], false},
		{after.Entries[1], false},
		{before.Entries[0], true},
		{before.Entries[3], true},
	}
	if got := ReviewOf(changes, before, after, 0).Entries; !reflect.DeepEqual(got, want) {
		t.Errorf("entries = %+v, want %+v", got, want)
	}
}

// DIF-15。変更した関数がないときに、何が変わっていないのかを見分けられるようにする。
func TestChangeReviewCountsChangedFiles(t *testing.T) {
	t.Parallel()

	changes := Changes{Files: []ChangedFile{
		{Path: "README.md", Status: ChangeModified},
		{Path: "a.go", Status: ChangeModified},
		{Path: "b.txt", OldPath: "b.go", Status: ChangeRenamed},
		{Path: "lib.go", Status: ChangeAdded, Submodule: true},
	}}

	if got := ReviewOf(changes, &Analysis{}, &Analysis{}, 0); got.ChangedFiles != 4 || got.GoFiles != 2 {
		t.Errorf("changed files = %d, Go files = %d, want 4 and 2", got.ChangedFiles, got.GoFiles)
	}
}

func TestChangeReviewTellsWhatItCouldNotRead(t *testing.T) {
	t.Parallel()

	before := analysisOf("app a.go 1-9 A", "")
	before.Unreadable = []Unreadable{
		{Package: "app/x", Reason: ReasonSyntax, File: "x/x.go", Line: 3}, {Package: "app/y"},
	}
	before.Missing = []Missing{{Package: "example.com/lib"}, {Package: "example.com/old"}}
	after := analysisOf("app a.go 1-9 A", "")
	after.Unreadable = []Unreadable{{Package: "app/x", Test: true}}
	after.Missing = []Missing{{Package: "example.com/lib"}, {Package: "example.com/db"}}

	changes := Changes{Files: modified("y/y.go", 1, 1, 1, 1)}

	got := ReviewOf(changes, before, after, 0)

	if want := []string{"y/y.go"}; !slices.Equal(got.Unread, want) {
		t.Errorf("unread = %q, want %q", got.Unread, want)
	}

	// どちらの側で読めないかで直し方が違うので、同じパッケージも側ごとに分ける
	want := []UnreadableEnd{
		{before.Unreadable[0], EndBefore}, {before.Unreadable[1], EndBefore}, {after.Unreadable[0], EndAfter},
	}
	if !slices.Equal(got.Unreadable, want) {
		t.Errorf("unreadable = %+v, want %+v", got.Unreadable, want)
	}

	if want := []string{"example.com/db", "example.com/lib", "example.com/old"}; !slices.Equal(got.Missing, want) {
		t.Errorf("missing = %q, want %q", got.Missing, want)
	}
}

// 後のコードで読めなくなった関数のテストの有無は、前のコードで見る。
func TestChangeReviewLooksForTestsInTheCodeThatHasTheFunction(t *testing.T) {
	t.Parallel()

	calls := []string{"b.B > a.A", "c.C > a.A", "b_test.TestB > b.B", "c_test.TestC > c.C"}
	before, after := calling(calls), calling([]string{"c.C > a.A"})
	changes := Changes{Files: []ChangedFile{
		{Path: "a.go", Status: ChangeModified, Lines: lineChanges(1, 9, 1, 9)},
	}}

	want := []string{"1 b.B tested before", "1 c.C"}
	if got := describePlaces(ReviewOf(changes, before, after, 0)); !slices.Equal(got, want) {
		t.Errorf("places = %q, want %q", got, want)
	}
}

// 消した関数の名前は、前のコードにしかない
func TestChangeReviewNamesTheCalledFunctionThatIsGone(t *testing.T) {
	t.Parallel()

	changes := Changes{Files: []ChangedFile{{Path: "a.go", Status: ChangeDeleted, Lines: lineChanges(1, 9, 0, 0)}}}
	places := ReviewOf(changes, calling([]string{"b.B > a.A"}), calling([]string{"b.B > c.C"}), 0).Places

	want := []ReviewCall{{File: "b.go", Line: 1, Callee: "A"}}
	if len(places) != 1 || !places[0].Before || !slices.Equal(places[0].Calls, want) {
		t.Errorf("places = %+v, want only b.B calling %+v in the code before", places, want)
	}
}

// DIF-12。流すテストは、変更した関数から届く、go test が名前で選べる後のコードのテストで、段の上限で切らない。
func TestChangeReviewNamesTheTestsToRun(t *testing.T) {
	t.Parallel()

	calls := []string{
		"a.Place > a.Total",
		"main.main > a.Place",
		"a_test.TestTotal > a.Total",
		"a_test.help > a.Total",
		"a_test.TestHelped > a_test.help",
		"a_test.ExampleTotal > a.Total",
		"a_test.FuzzTotal > a.Total",
		"a_test.BenchmarkTotal > a.Total",
		"a_test.TestMain > a.Total",
		"a_test.Testify > a.Total",
		"z_test.TestMain2 > main.main",
		"(a_test.suite).TestTotal > a.Total",
	}
	before := calling(append(calls, "b_test.TestStill > a.Total", "b_test.TestGone > a.Total"))
	after := calling(append(calls, "b_test.TestStill > b.Other"))
	changes := Changes{Files: []ChangedFile{{Path: "a.go", Status: ChangeModified, Lines: lineChanges(1, 9, 1, 9)}}}

	want := []string{
		"a_test.FuzzTotal", "a_test.TestHelped", "a_test.TestTotal", "b_test.TestStill", "z_test.TestMain2",
	}

	for _, limit := range []int{0, 1} {
		var got []string
		for _, fn := range ReviewOf(changes, before, after, limit).Tests {
			got = append(got, fn.FullName)
		}

		if !slices.Equal(got, want) {
			t.Errorf("limit %d: tests = %q, want %q", limit, got, want)
		}
	}
}

// 変えたテストも流す。消したテストは流せない。
func TestChangeReviewRunsTheChangedTests(t *testing.T) {
	t.Parallel()

	before := analysisOf("app a_test.go 1-9 TestOld; app a_test.go 11-19 TestSame", "")
	after := analysisOf("app a_test.go 1-9 TestNew; app a_test.go 11-19 TestSame", "")
	changes := Changes{Files: modified("a_test.go", 1, 9, 1, 9)}

	tests := ReviewOf(changes, before, after, 0).Tests
	if len(tests) != 1 || tests[0].FullName != "app.TestNew" {
		t.Errorf("tests = %+v, want only TestNew", tests)
	}
}

func TestChangesHaveGo(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		file ChangedFile
		want bool
	}{
		"modified":       {ChangedFile{Path: "a.go", Status: ChangeModified}, true},
		"deleted":        {ChangedFile{Path: "a.go", Status: ChangeDeleted}, true},
		"renamed to txt": {ChangedFile{Path: "a.txt", OldPath: "a.go", Status: ChangeRenamed}, true},
		"not Go":         {ChangedFile{Path: "go.mod", Status: ChangeModified}, false},
		"submodule":      {ChangedFile{Path: "a.go", Status: ChangeAdded, Submodule: true}, false},
	} {
		if got := (Changes{Files: []ChangedFile{{Path: "README.md"}, tc.file}}).HasGo(); got != tc.want {
			t.Errorf("%s: HasGo() = %v, want %v", name, got, tc.want)
		}
	}
}

// DIF-11。指紋は、その関数か、たどって届く関数の中身が変わると変わり、届かない関数の変更と段の上限では変わらない。
// 同じ段の関数を呼んでいても、互いに呼び合っていても、変更した関数を通っても、その先の中身を入れる。
// 前のコードの段で並ぶ関数も、後のコードの呼び出しの先を入れる
func TestChangeReviewDigestsWhatEachPlaceDependsOn(t *testing.T) {
	t.Parallel()

	calls := []string{
		"a.Total > b.Cut", "a.Place > a.Total", "a.Quote > c.Else",
		"a.Review > b.Cut", "a.Review > a.Middle", "a.Middle > b.Cut",
		"a.Ping > a.Pong", "a.Pong > a.Ping", "a.Ping > c.Else", "a.Pong > c.Else",
		"a.Wide > b.Cut", "a.Wide > a.Place", "b.Cut > d.Help", "a.Step > c.Else",
	}
	changes := Changes{Files: []ChangedFile{
		{Path: "b.go", Status: ChangeModified, Lines: lineChanges(1, 1, 1, 1)},
		{Path: "c.go", Status: ChangeModified, Lines: lineChanges(1, 1, 1, 1)},
	}}

	digests := func(limit int, edited ...string) map[string]string {
		before := calling(append(slices.Clone(calls), "a.Back > c.Else"))
		after := calling(append(slices.Clone(calls), "a.Back > a.Step"))

		for i, fn := range after.Functions {
			after.Functions[i].Digest = fn.FullName
			if slices.Contains(edited, fn.FullName) {
				after.Functions[i].Digest += " edited"
			}
		}

		found := map[string]string{}
		for _, place := range ReviewOf(changes, before, after, limit).Places {
			found[place.FullName] = place.Digest
		}

		return found
	}

	first := digests(0)

	for _, tt := range []struct {
		edited  string
		changed []string
	}{
		{"b.Cut", []string{"a.Middle", "a.Place", "a.Review", "a.Total", "a.Wide"}},
		{"d.Help", []string{"a.Middle", "a.Place", "a.Review", "a.Total", "a.Wide"}},
		{"c.Else", []string{"a.Back", "a.Ping", "a.Pong", "a.Quote", "a.Step"}},
		{"a.Step", []string{"a.Back", "a.Step"}},
		{"a.Total", []string{"a.Place", "a.Total", "a.Wide"}},
		{"a.Middle", []string{"a.Middle", "a.Review"}},
		{"a.Pong", []string{"a.Ping", "a.Pong"}},
	} {
		if changed := changedDigests(first, digests(0, tt.edited)); !slices.Equal(changed, tt.changed) {
			t.Errorf("editing %s changed %q, want %q", tt.edited, changed, tt.changed)
		}
	}

	for _, name := range []string{"a.Total", "a.Wide"} {
		if got := digests(1)[name]; got != first[name] {
			t.Errorf("%s up to 1 step = %s, want %s", name, got, first[name])
		}
	}
}

// DIF-11、NFR-01。影響を受ける関数が多くても、指紋を求める手間は、呼び出しの数に比例するくらいに収まる。
// 5.7 で測ったのと同じく、1 つの関数を変えて 14,400 の関数に影響するときに、FunctionChangesOf の 30 倍の時間までに終わる。
// 場所ごとに届く関数を集めると、-race で 300 倍を超える。ほかの処理と同時に動いても落ちないよう、間を空けてある
func TestChangeReviewDigestsLargeChangesQuickly(t *testing.T) {
	t.Parallel()

	const steps, width, fanout = 12, 1200, 4

	a := &Analysis{
		Files:     []File{{Path: "a.go"}, {Path: "b.go"}},
		Functions: []Function{{FullName: "b.Cut", Name: "Cut", File: "b.go", StartLine: 1, EndLine: 1}},
	}

	for step := range steps {
		for i := range width {
			line := step*width + i + 1
			caller := fmt.Sprintf("a.F%d_%d", step, i)
			a.Functions = append(a.Functions, Function{
				FullName: caller, Name: caller[2:], File: "a.go", StartLine: line, EndLine: line, Digest: caller,
			})

			for k := range fanout {
				callee := "b.Cut"
				if step > 0 {
					callee = fmt.Sprintf("a.F%d_%d", step-1, (i*fanout+k)%width)
				}

				a.Calls = append(
					a.Calls,
					Call{Caller: caller, Callee: callee, File: "a.go", Line: line, Kind: CallDirect},
				)
			}
		}
	}

	changes := Changes{Files: []ChangedFile{{Path: "b.go", Status: ChangeModified, Lines: lineChanges(1, 1, 1, 1)}}}

	start := time.Now()
	found := FunctionChangesOf(changes, a, a, 0)
	changed := time.Since(start)

	start = time.Now()
	review := ReviewOf(changes, a, a, 3)
	reviewed := time.Since(start)

	if len(found.Impacts) != steps*width || review.Deeper != (steps-3)*width {
		t.Fatalf(
			"impacts = %d, deeper = %d, want %d and %d",
			len(found.Impacts),
			review.Deeper,
			steps*width,
			(steps-3)*width,
		)
	}

	if reviewed > 30*changed {
		t.Errorf("ReviewOf took %v, want up to 30 times FunctionChangesOf (%v)", reviewed, changed)
	}
}

// changedDigests は、before から after で指紋が変わった名前を、名前の順に返す。after にない名前も入れる。
func changedDigests(before, after map[string]string) []string {
	var changed []string

	for name, digest := range before {
		if after[name] != digest {
			changed = append(changed, name)
		}
	}

	slices.Sort(changed)

	return changed
}

func describePlaces(review ChangeReview) []string {
	var lines []string

	for _, place := range review.Places {
		words := []string{strconv.Itoa(place.Depth), place.FullName}
		if place.Tested {
			words = append(words, "tested")
		}

		if place.Before {
			words = append(words, "before")
		}

		for _, i := range place.Entries {
			words = append(words, review.Entries[i].Method, review.Entries[i].Path)
		}

		lines = append(lines, strings.Join(words, " "))
	}

	return lines
}
