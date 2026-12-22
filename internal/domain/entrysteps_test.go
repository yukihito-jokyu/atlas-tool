package domain

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
)

var entryStepsCalls = []string{
	"r.Routes > m.Auth",
	"r.Routes > h.Create passed",
	"m.Auth > m.verify",
	"m.Auth > h.Create funcValue",
	"m.Auth > h.Quote funcValue",
	"m.Auth > m.log",
	"m.Log > m.log",
	"h.Create > o.Place",
	"o.Place > o.Valid",
	"o.Place > o.Total",
	"o.Place > o.Save interface",
	"o.Place > f_test.Save interface",
	"o.Place > o.Total",
	"o.Place > o.each passed",
	"o.Place > o.hook funcValue",
	"o.Total > o.Total",
	"o.Save > o.Total",
	"r.Routes > s.page",
	"r.Routes > s.version",
}

func TestEntrySteps(t *testing.T) {
	t.Parallel()

	literal := func(start, end int) Literal { return Literal{"r.Routes", "r.go", start, end} }

	tests := []struct {
		name  string
		entry Entry
		want  []string
	}{
		{
			"Middleware の中の、受け取った関数を呼ぶ所に Handler を置く",
			Entry{Handler: "h.Create", Middleware: []string{"m.Auth"}, File: "r.go", Line: 2},
			[]string{
				"1 m.Auth r.go:2",
				"2   m.verify m.go:3",
				"3   h.Create r.go:2",
				"4     o.Place h.go:8",
				"5       o.Valid o.go:9",
				"6       o.Total o.go:10",
				"7         o.Total o.go:16 =6",
				"8       o.Save o.go:11 via o.Saver",
				"9         o.Total o.go:17 =6",
				"10       o.Total o.go:13 =6",
				"11       o.each o.go:14",
				"12   m.log m.go:6",
			},
		},
		{
			"呼び出しがたどれない Middleware では、呼び出しの後に置く",
			Entry{Handler: "o.Valid", Middleware: []string{"m.Log", "m.Auth"}, File: "r.go", Line: 2},
			[]string{
				"1 m.Log r.go:2",
				"2   m.log m.go:7",
				"3   m.Auth r.go:2",
				"4     m.verify m.go:3",
				"5     m.log m.go:6 =2",
				"6     o.Valid r.go:2",
			},
		},
		{
			"同じ Middleware が 2 回目でも、その中に Handler を置く",
			Entry{Handler: "h.Create", Middleware: []string{"m.Log", "m.Log"}, File: "r.go", Line: 2},
			[]string{
				"1 m.Log r.go:2",
				"2   m.log m.go:7",
				"3   m.Log r.go:2 =1",
				"4     h.Create r.go:2",
				"5       o.Place h.go:8",
				"6         o.Valid o.go:9",
				"7         o.Total o.go:10",
				"8           o.Total o.go:16 =7",
				"9         o.Save o.go:11 via o.Saver",
				"10           o.Total o.go:17 =7",
				"11         o.Total o.go:13 =7",
				"12         o.each o.go:14",
			},
		},
		{
			"Middleware と Handler が同じ関数のリテラルなら、2 つのリテラルの呼び出しを 1 行目に並べる",
			Entry{
				Handler: "r.Routes", Middleware: []string{"r.Routes"}, File: "r.go", Line: 18,
				Literals: []Literal{literal(18, 18), literal(19, 19)},
			},
			[]string{"1 r.Routes r.go:18", "2   s.page r.go:18", "3   s.version r.go:19", "4   r.Routes r.go:18 =1"},
		},
		{
			"Handler だけ",
			Entry{Handler: "o.Total", File: "r.go", Line: 2},
			[]string{"1 o.Total r.go:2", "2   o.Total o.go:16 =1"},
		},
		{
			"Handler が空なら、Middleware だけ",
			Entry{Middleware: []string{"m.Log"}},
			[]string{"1 m.Log :0", "2   m.log m.go:7"},
		},
		{
			"リテラルなら、その中の呼び出しだけ",
			Entry{Handler: "r.Routes", File: "r.go", Line: 18, Literals: []Literal{literal(18, 18)}},
			[]string{"1 r.Routes r.go:18", "2   s.page r.go:18"},
		},
		{"受け付ける関数がない", Entry{File: "r.go", Line: 2}, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			a := calling(entryStepsCalls)
			a.Calls[slices.IndexFunc(a.Calls, func(c Call) bool { return c.Callee == "o.Save" })].Via = "o.Saver"

			for range 2 {
				if got := describeSteps(a, tc.entry); !reflect.DeepEqual(got, tc.want) {
					t.Fatalf("EntrySteps() =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(tc.want, "\n"))
				}

				slices.Reverse(a.Functions)
				slices.Reverse(a.Calls)
			}
		})
	}
}

func TestEntryStepsByOrder(t *testing.T) {
	t.Parallel()

	a := calling([]string{"h.Get > o.Late", "h.Get > o.Early"})
	a.Calls[0].Order, a.Calls[1].Order = 2, 1

	want := []string{"1 h.Get r.go:1", "2   o.Early h.go:2", "3   o.Late h.go:1"}
	if got := describeSteps(a, Entry{Handler: "h.Get", File: "r.go", Line: 1}); !reflect.DeepEqual(got, want) {
		t.Fatalf("EntrySteps() = %q, want %q", got, want)
	}
}

func TestWidestEntry(t *testing.T) {
	t.Parallel()

	a := calling([]string{"h.A > a.f", "h.B > b.f", "b.f > c.f"})
	a.Entries = []Entry{{Handler: "h.A", File: "r.go", Line: 3}, {Handler: "h.B", File: "r.go", Line: 4}}

	if got, ok := WidestEntry(a); !ok || got.Handler != "h.B" {
		t.Fatalf("WidestEntry() = %v, %v, want h.B", got, ok)
	}

	a.Entries = []Entry{{Handler: "x.Outside", File: "r.go", Line: 3}}

	if got, ok := WidestEntry(a); ok {
		t.Fatalf("WidestEntry() of an entry without functions = %v, want false", got)
	}
}

func TestFunctionsOfSteps(t *testing.T) {
	t.Parallel()

	first := Function{FullName: "app.init", File: "z.go", StartLine: 4, EndLine: 6}
	registering := Function{FullName: "app.init", File: "a.go", StartLine: 5, EndLine: 9}
	health := Function{FullName: "app.health", File: "h.go", StartLine: 1, EndLine: 3}
	a := &Analysis{Functions: []Function{first, registering, health}}

	steps := []EntryStep{
		{Function: "app.init", File: "a.go", Line: 6},
		{Function: "app.init", File: "r.go", Line: 1},
		{Function: "app.health", File: "a.go", Line: 7},
		{Function: "app.gone", File: "a.go", Line: 8},
	}
	want := []Function{registering, registering, health, {}}

	if got := FunctionsOfSteps(a, nil, steps); !reflect.DeepEqual(got, want) {
		t.Fatalf("FunctionsOfSteps() = %v, want %v", got, want)
	}
}

func describeSteps(a *Analysis, entry Entry) []string {
	var lines []string
	for _, step := range EntrySteps(a, entry) {
		lines = append(lines, describeStep(step))
	}

	return lines
}

func describeStep(step EntryStep) string {
	line := fmt.Sprintf(
		"%d %s%s %s:%d",
		step.Number,
		strings.Repeat("  ", step.Depth),
		step.Function,
		step.File,
		step.Line,
	)
	if step.Via != "" {
		line += " via " + step.Via
	}

	if step.First != 0 {
		line += fmt.Sprintf(" =%d", step.First)
	}

	return line
}
