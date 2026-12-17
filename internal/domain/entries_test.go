package domain

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestReachedEntries(t *testing.T) {
	t.Parallel()

	calls := []string{
		"h.Create > o.Place",
		"h.Quote > o.Quote",
		"o.Place > o.Total",
		"o.Quote > o.Total",
		"r.Routes > h.Create passed",
		"r.Routes > h.Quote passed",
		"r.Routes > m.Auth",
		"m.Auth > m.verify",
		"r.Routes > s.version",
		"r.Routes > s.page",
		"r.Routes > s.page",
		"r.Routes > s.hook funcValue",
		"r.Routes > s.setup",
		"main.main > r.Routes",
		"f_test.Save > o.Saved",
		"r.Routes > f_test.Save interface",
		"t_test.TestCreate > h.Create",
	}
	literal := func(start, end int) Literal { return Literal{"r.Routes", "r.go", start, end} }
	entries := []Entry{
		{Method: "POST", Path: "/orders", Handler: "h.Create", Middleware: []string{"m.Auth"}, File: "r.go", Line: 5},
		{Method: "GET", Path: "/quotes", Handler: "h.Quote", File: "r.go", Line: 6},
		{Method: "GET", Path: "/closed", Middleware: []string{"m.Auth"}, File: "r.go", Line: 7},
		{Method: "GET", Path: "/unknown", File: "r.go", Line: 8},
		{
			Method:   "GET",
			Path:     "/version",
			Handler:  "r.Routes",
			File:     "r.go",
			Line:     9,
			Literals: []Literal{literal(9, 9)},
		},
		{
			Method: "GET", Path: "/page", Handler: "r.Routes", File: "r.go", Line: 10,
			Literals: []Literal{literal(9, 9), literal(10, 12)}, Middleware: []string{"r.Routes"},
		},
		{
			Method:   "GET",
			Path:     "/fake",
			Handler:  "r.Routes",
			File:     "r.go",
			Line:     16,
			Literals: []Literal{literal(16, 16)},
		},
	}

	tests := []struct {
		name string
		from string
		want []string
	}{
		{"呼んでいる側の受け付ける関数に届く", "o.Total", []string{"/orders", "/quotes"}},
		{"片方だけに届く", "o.Place", []string{"/orders"}},
		{"受け付ける関数そのものを選ぶ", "h.Create", []string{"/orders"}},
		{"Middleware を通して、受け付ける関数が空の入口にも届く", "m.verify", []string{"/orders", "/closed"}},
		{"Middleware そのものを選ぶ", "m.Auth", []string{"/orders", "/closed"}},
		{"リテラルの中から呼ぶ関数は、そのリテラルの入口にだけ届く", "s.page", []string{"/page"}},
		{"Middleware のリテラルの中から呼ぶ関数", "s.version", []string{"/version", "/page"}},
		{"リテラルの中でも、受け取った関数の呼び出しはたどらない", "s.hook", nil},
		{"登録の前に呼ぶだけの関数", "s.setup", nil},
		{"登録を書いた関数を選ぶと、リテラルの入口にだけ届く", "r.Routes", []string{"/version", "/page", "/fake"}},
		{"登録を書いた関数を呼ぶ関数", "main.main", nil},
		{"テストの偽物を通して届かない", "o.Saved", nil},
		{"テストの関数", "t_test.TestCreate", nil},
		{"複数の関数を選んでも、同じ入口は 1 回だけ", "o.Place h.Create s.page", []string{"/orders", "/page"}},
		{"ない関数", "x.X", nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			a := calling(calls)
			a.Entries = slices.Clone(entries)

			var from []Function
			for name := range strings.FieldsSeq(tc.from) {
				from = append(from, functionsNamed(a, name)...)
			}

			for range 2 {
				var got []string
				for _, entry := range ReachedEntries(a, from) {
					got = append(got, entry.Path)
				}

				if !reflect.DeepEqual(got, tc.want) {
					t.Fatalf("ReachedEntries() = %q, want %q", got, tc.want)
				}

				slices.Reverse(a.Functions)
				slices.Reverse(a.Calls)
				slices.Reverse(a.Entries)
				slices.Reverse(from)
			}
		})
	}
}
