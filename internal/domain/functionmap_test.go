package domain

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestFunctionMapOf(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		calls     []string
		limit     int
		functions string
		links     []string
		counts    FunctionCounts
	}{
		{
			"呼んでいる側は段まで、呼ばれる側はじかに呼ぶものだけ",
			[]string{"b.B > a.A", "c.C > b.B", "d.D > c.C", "e.E > d.D", "a.A > x.X", "a.A > x.X", "x.X > y.Y"},
			3, "0 a.A, 1 b.B, 2 c.C, 3 d.D, -1 x.X",
			[]string{"a.A > x.X", "b.B > a.A", "c.C > b.B", "d.D > c.C"},
			FunctionCounts{Callers: 1, Callees: 1},
		},
		{
			"自分を呼ぶ線は描き、数に入れない",
			[]string{"a.A > a.A", "b.B > a.A", "b.B > b.B"},
			0, "0 a.A, 1 b.B",
			[]string{"a.A > a.A", "b.B > a.A", "b.B > b.B"},
			FunctionCounts{Callers: 1},
		},
		{
			"互いに呼び合う相手は、呼んでいる側に 1 つだけ出し、両方に数える",
			[]string{"a.A > b.B", "b.B > a.A", "c.C > b.B"},
			0, "0 a.A, 1 b.B, 2 c.C",
			[]string{"a.A > b.B", "b.B > a.A", "c.C > b.B"},
			FunctionCounts{Callers: 1, Callees: 1},
		},
		{
			"段の先で呼んでいる側に入る関数は、そこまでたどらなければ、呼ばれる側に出す",
			[]string{"a.A > c.C", "b.B > a.A", "c.C > b.B"},
			1, "0 a.A, 1 b.B, -1 c.C",
			[]string{"a.A > c.C", "b.B > a.A"},
			FunctionCounts{Callers: 1, Callees: 1},
		},
		{
			"段の先までたどっても、同じ関数を 2 つ出さず、じかにつながる数も変わらない",
			[]string{"a.A > c.C", "b.B > a.A", "c.C > b.B"},
			0, "0 a.A, 1 b.B, 2 c.C",
			[]string{"a.A > c.C", "b.B > a.A", "c.C > b.B"},
			FunctionCounts{Callers: 1, Callees: 1},
		},
		{
			"呼んでいる側の、同じ段どうしと、段を戻る呼び出しも線にする",
			[]string{"b.B > a.A", "c.C > a.A", "c.C > b.B", "d.D > c.C", "b.B > d.D"},
			0, "0 a.A, 1 b.B, 1 c.C, 2 d.D",
			[]string{"b.B > a.A", "b.B > d.D", "c.C > a.A", "c.C > b.B", "d.D > c.C"},
			FunctionCounts{Callers: 2},
		},
		{
			"呼ばれる側の線は、選んだ関数が呼ぶものだけ",
			[]string{"b.B > a.A", "a.A > x.X", "a.A > y.Y", "x.X > y.Y", "b.B > x.X"},
			0, "0 a.A, 1 b.B, -1 x.X, -1 y.Y",
			[]string{"a.A > x.X", "a.A > y.Y", "b.B > a.A"},
			FunctionCounts{Callers: 1, Callees: 2},
		},
		{
			"テストは分けて数え、値として書く所と interface 越しも数え、受け取った関数の呼び出しは数えない",
			[]string{
				"b.B > a.A passed", "c.C > a.A interface", "d.D > a.A funcValue",
				"t_test.TestA > a.A", "t_test.TestA > a.A", "u_test.TestB > b.B",
				"a.A > x.X passed", "a.A > y.Y interface", "a.A > z.Z funcValue", "a.A > f_test.Save interface",
			},
			1, "0 a.A, 1 b.B, 1 c.C, 1 t_test.TestA, -1 x.X, -1 y.Y",
			[]string{"a.A > x.X", "a.A > y.Y", "b.B > a.A", "c.C > a.A", "t_test.TestA > a.A"},
			FunctionCounts{Callers: 2, Tests: 1, Callees: 2},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			a := calling(tc.calls)

			for range 2 {
				got := FunctionMapOf(a, functionsNamed(a, "a.A")[0], tc.limit)
				want := []any{tc.functions, tc.links, tc.counts}

				if seen := []any{drawnFunctions(got), drawnLinks(got), got.Counts()}; !reflect.DeepEqual(seen, want) {
					t.Errorf("FunctionMapOf() = %v, want %v", seen, want)
				}

				slices.Reverse(a.Functions)
				slices.Reverse(a.Calls)
			}
		})
	}
}

// 線ごとに、呼び出しを書いた行を、小さい順に 1 度ずつ持つ。
func TestFunctionMapLines(t *testing.T) {
	t.Parallel()

	a := calling(
		[]string{"b.B > a.A", "b.B > a.A", "a.A > a.A", "a.A > x.X", "b.B > a.A passed", "b.B > a.A funcValue"},
	)
	a.Calls = append(a.Calls, a.Calls[0])
	slices.Reverse(a.Calls)

	want := []FunctionLink{{0, 0, []int{3}}, {0, 2, []int{4}}, {1, 0, []int{1, 2, 5}}}
	if got := FunctionMapOf(a, functionsNamed(a, "a.A")[0], 0).Links; !reflect.DeepEqual(got, want) {
		t.Errorf("Links = %v, want %v", got, want)
	}
}

func TestLinksTo(t *testing.T) {
	t.Parallel()

	at := func(line int, handler string, middleware ...string) Entry {
		return Entry{Handler: handler, Middleware: middleware, File: "r.go", Line: line}
	}
	literal := func(entry Entry, start, end int) Entry {
		entry.Literals = []Literal{{entry.Handler, "r.go", start, end}}

		return entry
	}
	a := calling([]string{
		"h.Show > a.A", "r.Routes > h.Show passed", "r.Routes > m.Auth", "m.Auth > a.A", "r.Routes > a.A",
		"a.A > x.X", "o.Other > h.Show", "r.Routes > r.Routes",
	})
	m := FunctionMapOf(a, functionsNamed(a, "a.A")[0], 0)

	for _, tc := range []struct {
		name  string
		entry Entry
		want  []string
	}{
		{"登録する関数が、受け付ける関数を渡す線", at(2, "h.Show"), []string{"r.Routes > h.Show"}},
		{"通る Middleware へも引く", at(2, "h.Show", "m.Auth"), []string{"r.Routes > h.Show", "r.Routes > m.Auth"}},
		{
			"登録する関数が使わない Middleware は、使う所が 1 つならそこへ引く",
			Entry{Handler: "z.Z", Middleware: []string{"m.Auth"}, File: "z.go", Line: 1},
			[]string{"r.Routes > m.Auth"},
		},
		{
			"使う所がいくつもあれば、どこで付くか決められないので引かない",
			Entry{Handler: "z.Z", Middleware: []string{"h.Show"}, File: "z.go", Line: 1},
			nil,
		},
		{"リテラルの中から呼ぶ線", literal(at(4, "r.Routes"), 4, 6), []string{"r.Routes > a.A"}},
		{"リテラルの外の呼び出しには引かない", literal(at(6, "r.Routes"), 6, 7), nil},
		{"登録する所が図になければ、どの線でもない", at(99, "h.Show"), nil},
		{"呼ばれる側の線には引かない", Entry{Handler: "x.X", File: "a.go", Line: 6}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var got []string
			for _, number := range m.LinksTo(tc.entry) {
				got = append(got, drawnLinks(FunctionMap{m.Functions, m.Links[number : number+1]})...)
			}

			slices.Sort(got)

			if !slices.Equal(got, tc.want) {
				t.Errorf("LinksTo() = %v, want %v", got, tc.want)
			}
		})
	}
}

// 使う所が 1 つかは、深さで切った図でなく、すべての呼び出しで決める。
func TestLinksToBeyondLimit(t *testing.T) {
	t.Parallel()

	a := calling(
		[]string{"r.Admin > a.A", "r.Admin > m.Auth", "m.Auth > m.Verify", "m.Verify > a.A", "p.Public > m.Auth"},
	)
	selected := functionsNamed(a, "a.A")[0]
	entry := Entry{Handler: "z.Z", Middleware: []string{"m.Auth"}, File: "p.go", Line: 5}

	for limit, want := range map[int][]string{2: nil, 0: {"p.Public > m.Auth"}} {
		m := FunctionMapOf(a, selected, limit)

		var got []string
		for _, number := range m.LinksTo(entry) {
			got = append(got, drawnLinks(FunctionMap{m.Functions, m.Links[number : number+1]})...)
		}

		if !slices.Equal(got, want) {
			t.Errorf("LinksTo() within %d = %v, want %v", limit, got, want)
		}
	}
}

// 同じファイルに init をいくつも書けるので、名前だけでなく行でも見分ける。
func TestFunctionMapOfRepeatedNames(t *testing.T) {
	t.Parallel()

	const initName = "m.init"

	first := Function{FullName: initName, Name: "init", File: "m.go", StartLine: 1, EndLine: 3}
	second := Function{FullName: initName, Name: "init", File: "m.go", StartLine: 5, EndLine: 7}
	setup := Function{FullName: "m.setup", Name: "setup", File: "m.go", StartLine: 9, EndLine: 11}
	a := &Analysis{
		Functions: []Function{first, second, setup},
		Calls:     []Call{{Caller: initName, Callee: setup.FullName, File: "m.go", Line: 6, Kind: CallDirect}},
	}

	if got := FunctionMapOf(a, setup, 0).Functions; len(got) != 2 || got[1].Function != second {
		t.Errorf("callers of setup = %+v, want only the second init", got)
	}

	if got := FunctionMapOf(a, first, 0).Functions; len(got) != 1 {
		t.Errorf("around the first init = %+v, want only itself", got)
	}

	for line, want := range map[int]Function{1: first, 5: second, 6: first, 0: first} {
		if got, ok := FindFunction(a, "m.go", initName, line); !ok || got != want {
			t.Errorf("FindFunction(line %d) = %+v, %v, want %+v", line, got, ok, want)
		}
	}

	if got, ok := FindFunction(a, "other.go", initName, 1); ok {
		t.Errorf("FindFunction() in another file = %+v, want none", got)
	}
}

// MAP-14。
func TestMostCalledFunction(t *testing.T) {
	t.Parallel()

	a := calling([]string{
		"b.B > a.A", "b.B > a.A", "t_test.TestA > a.A", "t_test.TestB > a.A",
		"b.B > c.C", "c.D > c.C", "c.C > c.C",
		"b.B > b.E", "c.D > b.E", "x.X > c.D funcValue", "x.X > y.Y",
	})

	for _, tc := range []struct{ file, want string }{
		{"", "b.E"},
		{"a.go", "a.A"},
		{"c.go", "c.C"},
		{"x.go", "x.X"},
		{"t_test.go", "t_test.TestA"},
		{"none.go", ""},
	} {
		if got, _ := MostCalledFunction(a, tc.file); got.FullName != tc.want {
			t.Errorf("MostCalledFunction(%q) = %q, want %q", tc.file, got.FullName, tc.want)
		}
	}

	alone := calling([]string{"a.A > a.A", "t_test.TestA > a.A"})
	if got, ok := MostCalledFunction(alone, ""); ok {
		t.Errorf("MostCalledFunction() without callers = %q, want none", got.FullName)
	}
}

func TestShortName(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		fn   Function
		want string
	}{
		{Function{Name: "CalcTotal"}, "CalcTotal"},
		{Function{Name: "Create", Receiver: "*OrderHandler"}, "OrderHandler.Create"},
		{Function{Name: "Subtotal", Receiver: "Item"}, "Item.Subtotal"},
		{Function{Name: "Get", Receiver: "*List[K, V]"}, "List.Get"},
	} {
		if got := tc.fn.ShortName(); got != tc.want {
			t.Errorf("ShortName() = %q, want %q", got, tc.want)
		}
	}
}

func drawnFunctions(m FunctionMap) string {
	var functions []string
	for _, fn := range m.Functions {
		functions = append(functions, fmt.Sprintf("%d %s", fn.Depth, fn.FullName))
	}

	return strings.Join(functions, ", ")
}

func drawnLinks(m FunctionMap) []string {
	var links []string
	for _, link := range m.Links {
		links = append(links, m.Functions[link.From].FullName+" > "+m.Functions[link.To].FullName)
	}

	slices.Sort(links)

	return links
}
