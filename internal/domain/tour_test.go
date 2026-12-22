package domain

import (
	"reflect"
	"slices"
	"testing"
)

func TestTour(t *testing.T) {
	t.Parallel()

	noComments := tourSample()
	noComments.Types[0].Comment = ""

	for i := range noComments.Functions {
		noComments.Functions[i].Comment = ""
	}

	noEntries := tourSample()
	noEntries.Entries = nil

	tests := []struct {
		name string
		a    *Analysis
		want []TourFile
	}{
		{
			"呼ばれる関数のファイルが多い入口をたどり、同じパッケージで多く使われるファイルを加え、コメントのないファイルを外す",
			tourSample(),
			[]TourFile{
				{"r.go", "入口を2つ登録しています"},
				{"h.go", "B は b を返す。"},
				{"s.go", "Run は処理をまとめる。3つの関数を呼びます"},
				{"t.go", "T は共通の型。3ファイルが使っています"},
			},
		},
		{
			"入口がなければ、使われる数の多い順、パスの順に並べる",
			noEntries,
			[]TourFile{
				{"t.go", "T は共通の型。3ファイルが使っています"},
				{"h.go", "B は b を返す。"},
				{"s.go", "Run は処理をまとめる。3つの関数を呼びます"},
			},
		},
		{
			"コメントのあるファイルがなければ、コメントのないファイルを定型文で並べる",
			noComments,
			[]TourFile{
				{"r.go", "入口を2つ登録しています"},
				{"h.go", "1ファイルが使っています"},
				{"s.go", "3つの関数を呼びます。ほかのファイルからは使われていません"},
				{"t.go", "3ファイルが使っています"},
				{"m.go", "ほかのファイルからは使われていません"},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := Tour(tc.a); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("Tour() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestTourPicksEarlierEntryOnTie(t *testing.T) {
	t.Parallel()

	a := calling([]string{"h.A > a.f", "h.B > b.f"})
	for i, fn := range a.Functions {
		a.Functions[i].Comment = map[string]string{"a.f": "f は a。", "b.f": "f は b。"}[fn.FullName]
	}

	a.Entries = []Entry{{Handler: "h.A", File: "r.go", Line: 4}, {Handler: "h.B", File: "r.go", Line: 3}}

	want := []TourFile{{"r.go", "入口を2つ登録しています"}, {"b.go", "f は b。"}}
	if got := Tour(a); !reflect.DeepEqual(got, want) {
		t.Fatalf("Tour() = %q, want %q", got, want)
	}
}

func TestTourIgnoresInputOrder(t *testing.T) {
	t.Parallel()

	want := Tour(tourSample())

	a := tourSample()
	slices.Reverse(a.Files)
	slices.Reverse(a.Functions)
	slices.Reverse(a.Types)
	slices.Reverse(a.Uses)
	slices.Reverse(a.Calls)
	slices.Reverse(a.Entries)

	if got := Tour(a); !reflect.DeepEqual(got, want) {
		t.Fatalf("Tour() of reversed = %q, want %q", got, want)
	}
}

func TestTourFindsInitByLine(t *testing.T) {
	t.Parallel()

	a := &Analysis{
		Files: []File{
			{Path: "a.go", Package: "app"},
			{Path: "health.go", Package: "app"},
			{Path: "z.go", Package: "app"},
		},
		Functions: []Function{
			{FullName: "app.init", Name: "init", File: "a.go", StartLine: 5, EndLine: 9},
			{
				FullName:  "app.checkHealth",
				Name:      "checkHealth",
				File:      "health.go",
				StartLine: 4,
				EndLine:   4,
				Comment:   "checkHealth は状態を確かめる。",
			},
			{FullName: "app.init", Name: "init", File: "z.go", StartLine: 4, EndLine: 6, Comment: "init は既定の値を決める。"},
		},
		Calls: []Call{
			{Caller: "app.init", Callee: "app.checkHealth", File: "a.go", Line: 7, Order: 1, Kind: CallDirect},
		},
		Entries: []Entry{{
			Path: "/health", Handler: "app.init", File: "a.go", Line: 6,
			Literals: []Literal{{Function: "app.init", File: "a.go", StartLine: 6, EndLine: 8}},
		}},
	}

	want := []TourFile{{"a.go", "入口を1つ登録しています"}, {"health.go", "checkHealth は状態を確かめる。"}}

	for range 2 {
		if got := Tour(a); !reflect.DeepEqual(got, want) {
			t.Fatalf("Tour() of Functions %v = %q, want %q", a.Functions, got, want)
		}

		slices.Reverse(a.Functions)
	}
}

func TestTourCountsOnlyCalledFunctions(t *testing.T) {
	t.Parallel()

	a := calling([]string{"m.main > m.first passed", "m.main > m.second passed", "m.main > m.third passed"})
	a.Functions[0].Comment = "main は後で呼ぶ関数を並べる。"

	want := []TourFile{{"m.go", "main は後で呼ぶ関数を並べる。"}}
	if got := Tour(a); !reflect.DeepEqual(got, want) {
		t.Fatalf("Tour() = %q, want %q", got, want)
	}
}

func TestTourWithoutEntries(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		a    *Analysis
		want []TourFile
	}{
		{
			"最も使われるファイルは、コメントがなくても 1 番目に残す",
			&Analysis{
				Files: []File{{Path: "a.go", Package: "app"}, {Path: "b.go", Package: "app"}},
				Types: []Type{{Name: "status", File: "a.go", Line: 3}},
				Functions: []Function{
					{
						FullName:  "app.current",
						Name:      "current",
						File:      "b.go",
						StartLine: 4,
						Comment:   "current は今の状態を返す。",
					},
				},
				Uses: []Use{{File: "b.go", UsedFile: "a.go"}},
			},
			[]TourFile{{"a.go", "1ファイルが使っています"}, {"b.go", "current は今の状態を返す。"}},
		},
		{
			"どのファイルも使われていなければ、1 番目もコメントのあるファイルにする",
			&Analysis{
				Files: []File{{Path: "a.go", Package: "app"}, {Path: "b.go", Package: "app"}},
				Functions: []Function{
					{
						FullName:  "app.current",
						Name:      "current",
						File:      "b.go",
						StartLine: 4,
						Comment:   "current は今の状態を返す。",
					},
				},
			},
			[]TourFile{{"b.go", "current は今の状態を返す。"}},
		},
		{
			"コメントがなく、どのファイルも使わなければ、呼ぶ数に続けてそう書く",
			calling([]string{"m.main > m.first", "m.main > m.second", "m.main > m.third"}),
			[]TourFile{{"m.go", "3つの関数を呼びます。ほかのファイルからは使われていません"}},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := Tour(tc.a); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("Tour() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestTourCountsFilesOfEntrySteps(t *testing.T) {
	t.Parallel()

	steps := calling(entryStepsCalls)
	literal := func(start, end int) Literal { return Literal{"r.Routes", "r.go", start, end} }

	cases := []struct {
		a       *Analysis
		entries []Entry
	}{
		{tourSample(), tourSample().Entries},
		{
			steps,
			[]Entry{
				{Handler: "h.Create", Middleware: []string{"m.Auth"}, File: "r.go", Line: 2},
				{Handler: "o.Valid", Middleware: []string{"m.Log", "m.Auth"}, File: "r.go", Line: 2},
				{Handler: "h.Create", Middleware: []string{"m.Log", "m.Log"}, File: "r.go", Line: 2},
				{
					Handler:    "r.Routes",
					Middleware: []string{"r.Routes"},
					File:       "r.go",
					Line:       18,
					Literals:   []Literal{literal(18, 18), literal(19, 19)},
				},
				{Handler: "r.Routes", File: "r.go", Line: 18, Literals: []Literal{literal(18, 18)}},
				{Middleware: []string{"m.Log"}},
				{File: "r.go", Line: 2},
			},
		},
	}

	for _, c := range cases {
		tr := newTour(c.a)
		r := tr.newReach()

		for _, entry := range c.entries {
			seen := map[string]bool{}

			for _, step := range EntrySteps(c.a, entry) {
				if file := tr.fileOf(step.Function, step.File, step.Line); r.has(file) {
					seen[file] = true
				}
			}

			if got := r.count(entry); got != len(seen) {
				t.Errorf("count(%+v) = %d, want %d", entry, got, len(seen))
			}
		}
	}
}

func tourSample() *Analysis {
	a := calling([]string{
		"h.B > s.Run",
		"s.Run > s.help",
		"s.Run > s.more",
		"s.Run > m.u",
		"s.Run > s.hook funcValue",
	})
	for i := range a.Calls {
		a.Calls[i].Order = i + 1
	}

	a.Functions = append(a.Functions, Function{FullName: "h.A", Name: "A", File: "h.go", StartLine: 10})

	comments := map[string]string{"h.A": "A は a を返す。", "h.B": "B は b を返す。", "s.Run": "Run は処理をまとめる。\n詳しくは…"}
	for i, fn := range a.Functions {
		a.Functions[i].Comment = comments[fn.FullName]
	}

	a.Files = []File{
		{Path: "r.go", Package: "r"},
		{Path: "h.go", Package: "h"},
		{Path: "s.go", Package: "s"},
		{Path: "m.go", Package: "m"},
		{Path: "t.go", Package: "m"},
		{Path: "s_test.go", Package: "s"},
	}
	a.Types = []Type{{Name: "T", File: "t.go", Line: 1, Comment: "T は共通の型。"}}
	a.Uses = []Use{
		{File: "h.go", UsedFile: "t.go"},
		{File: "s.go", UsedFile: "t.go"},
		{File: "m.go", UsedFile: "t.go"},
		{File: "s_test.go", UsedFile: "t.go"},
		{File: "r.go", UsedFile: "h.go"},
	}
	a.Entries = []Entry{
		{Method: "GET", Path: "/a", Handler: "h.A", File: "r.go", Line: 3},
		{Method: "GET", Path: "/b", Handler: "h.B", File: "r.go", Line: 4},
	}

	return a
}
