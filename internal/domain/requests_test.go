package domain

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestTestsOfEntries(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		calls    []string
		entries  []string
		requests []string
		want     []string
	}{
		{
			"登録まで届き、メソッドとパスの合うリクエストを送るテストだけを数える",
			[]string{"a_test.TestA > n.New", "n.New > r.Routes", "b_test.TestB > h.Create", "c_test.TestC > n.Other"},
			[]string{"POST /orders", "GET /orders", "GET /quotes"},
			[]string{"a_test.TestA POST /orders", "b_test.TestB GET /orders", "c_test.TestC GET /quotes"},
			[]string{"[a_test.TestA] []", "[] []", "[] []"},
		},
		{
			"リクエストを送らないテストは数えない",
			[]string{"a_test.TestA > r.Routes"},
			[]string{"GET /orders", "GET ", "GET …/orders"},
			nil,
			[]string{"[] []", "[] []", "[] []"},
		},
		{
			"同じテストは 1 回だけ、文字の順に並べる",
			[]string{"b_test.TestB > r.Routes", "a_test.TestA > r.Routes"},
			[]string{"GET /users/{id}"},
			[]string{
				"b_test.TestB GET /users/1",
				"a_test.TestA GET /users/1",
				"b_test.TestB GET /users/2",
				"a_test.TestA GET /…/1",
			},
			[]string{"[a_test.TestA b_test.TestB] []"},
		},
		{
			"名前を書いてたどれる所だけを、届くとする",
			[]string{
				"a_test.TestA > n.New passed", "n.New > r.Routes passed",
				"b_test.TestB > r.Routes interface", "c_test.TestC > r.Routes funcValue",
			},
			[]string{"GET /x"},
			[]string{"a_test.TestA GET /x", "b_test.TestB GET /x", "c_test.TestC GET /x"},
			[]string{"[a_test.TestA] []"},
		},
		{
			"同じ型のメソッドが用意したサーバーを使う",
			[]string{
				"a_test.(*Suite).SetupTest > r.Routes",
				"a_test.(*Suite).TestA > h.x",
				"a_test.(*Other).TestB > h.x",
			},
			[]string{"GET /x"},
			[]string{"a_test.(*Suite).TestA GET /x", "a_test.(*Other).TestB GET /x"},
			[]string{"[a_test.(*Suite).TestA] []"},
		},
		{
			"テスト以外のメソッドが登録しても、同じ型のメソッドが用意したとはみなさない",
			[]string{"a.(*Server).Start > r.Routes", "a_test.(*Server).send > h.x"},
			[]string{"GET /x"},
			[]string{"a_test.(*Server).send GET /x"},
			[]string{"[] []"},
		},
		{
			"TestMain が用意したサーバーを使うかは、わからない",
			[]string{"a_test.TestMain > r.Routes", "a_test.TestA > h.x"},
			[]string{"GET /x", "GET /y"},
			[]string{"a_test.TestA GET /x"},
			[]string{"[] [a_test.TestA]", "[] []"},
		},
		{
			"決まらないリクエストは、合うかもしれない入口のすべてで、わからないとする",
			[]string{"a_test.TestA > r.Routes"},
			[]string{"GET /users/{id}", "GET /users/me", "GET /users/{id}/posts", "POST /users/me", "GET ", " /{$}"},
			[]string{"a_test.TestA  /users/me"},
			[]string{
				"[] [a_test.TestA]",
				"[] [a_test.TestA]",
				"[] []",
				"[] [a_test.TestA]",
				"[] [a_test.TestA]",
				"[] []",
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			a := calling(append(tc.calls, "r.Routes > h.y"))
			a.Entries = entriesAt("r.go", tc.entries)

			for _, line := range tc.requests {
				words := strings.SplitN(line, " ", 3)
				a.Requests = append(a.Requests, Request{Test: words[0], Method: words[1], Path: words[2]})
			}

			for range 2 {
				var got []string
				for _, e := range TestsOfEntries(a) {
					got = append(got, fmt.Sprintf("%v %v", e.Tests, e.Unsure))
				}

				if !reflect.DeepEqual(got, tc.want) {
					t.Fatalf("TestsOfEntries() = %q, want %q", got, tc.want)
				}

				slices.Reverse(a.Calls)
				slices.Reverse(a.Functions)
				slices.Reverse(a.Requests)
			}
		})
	}
}

func TestTestsOfEntriesPath(t *testing.T) {
	t.Parallel()

	tests := []struct {
		request string
		// 確かめている入口には +、わからない入口には ? を付ける。
		entries []string
	}{
		{"GET /users/1", []string{"+GET /users/{id}", "GET /users", "GET /users/{id}/posts", "GET /{$}"}},
		{"GET /users/me", []string{"GET /users/:id", "+GET /users/me", "GET /users/*rest"}},
		{"GET /users/", []string{"GET /users", "GET /users/{id}", "+GET /users/"}},
		{"GET /", []string{" /", "+GET /{$}", "GET /{path...}", "GET /users"}},
		{"GET /files/a/b", []string{"+GET /files/{path...}", "GET /files/{id}", " /"}},
		{"GET /files/a/b", []string{"+GET /files/*path", "GET /files/:id"}},
		{"GET /files/a", []string{"+ /files/", " /"}},
		{"GET /files/a", []string{"?GET /files/"}},
		{"GET /x", []string{"+GET example.com/x", "GET example.com/y"}},
		{"GET /users/…", []string{"+GET /users/{id}", "GET /users/me"}},
		{"GET /users/…", []string{"?GET /users/me", "GET /users", "?GET /users/you"}},
		{
			"GET /users/a…c",
			[]string{"?GET /users/abc", "?GET /users/ac", "GET /users/a", "GET /users/ab", "GET /users/bc"},
		},
		{"GET /users/a…b…c", []string{"?GET /users/axbyc", "GET /users/axb"}},
		{"GET /users/aa…a", []string{"GET /users/aa"}},
		{"GET /…", []string{"?GET /users", "GET /users/me"}},
		{"GET …", []string{"?GET /users", "?GET /", "POST /users"}},
		{"GET …/users", []string{"+GET /users", "GET /api/users"}},
		{"GET …/users", []string{"?GET /api/users", "GET /users/me"}},
		{"GET /users/1", []string{"?GET /api/users/:id", "GET /api/:id", "?GET /"}},
		{"GET /api/users/1", []string{"?GET /users/:id", "GET /:id", "?GET /"}},
		{"GET /api/v1/users/1", []string{"+GET …/users/:id", "GET …/:id", "GET …/users"}},
		{"GET /api/v1/users/1", []string{"GET …/users/:id", "+GET /api/v1/users/:id"}},
		{"GET /api/v1/users", []string{"?GET …/:id", "GET …/:id/posts"}},
		{"GET /a/b/c", []string{"GET …/c", "+GET …/b/c"}},
		{"GET /a/x", []string{"?GET …/x", "?GET …/x"}},
		{" /users", []string{"?GET /users", "?POST /users", "GET /orders"}},
		{" /users", []string{"? /users", "?GET /users", " /"}},
		{" /users", []string{"+ /users", " /", "GET /orders"}},
		{" /users/1", []string{"? /users/{id}", "?GET /users/{name}"}},
		{" /users/…", []string{"+ /users/{id}", " /users/me"}},
		{"GET /…", []string{"? /", "? /health", "?GET /{$}", "POST /x"}},
		{"GET /…", []string{"? /", "? /", "? /health"}},
		{"GET /…", []string{"+ /", "GET /users/me"}},
		{"GET /files/…", []string{"?GET /files/{path...}", "?GET /files/new", "GET /"}},
		{"GET /files/a/…", []string{"?GET /files/*path", "?GET /files/a/b", "GET /files/:id"}},
		{"GET /files/…/raw", []string{"?GET /files/*path", "?GET /files/a/raw"}},
		{"GET /v1/files/…", []string{"?GET …/files/{path...}", "?GET /v1/files/new"}},
		{"GET /files/new", []string{"GET /files/{path...}", "+GET /files/new"}},
		{"GET /users/…", []string{" /", "+GET /users/:id", "GET /users/me"}},
		{"GET /users/…/files/a", []string{"+GET /users/{id}/files/{path...}", "GET /users/me/files/a"}},
		{"GET /users", []string{"+ /users", "POST /users", "GET "}},
		{"GET /users", []string{" /users", "+GET /users"}},
		{"GET /users/1", []string{"+GET /users/{id}", " /users/{id}", " /"}},
		{"GET /a/x", []string{"? …/x", "?GET …/x"}},
		{"GET /none", []string{"? ", "GET /users"}},
	}
	for _, tc := range tests {
		t.Run(tc.request, func(t *testing.T) {
			t.Parallel()

			var lines []string
			for _, line := range tc.entries {
				lines = append(lines, strings.TrimLeft(line, "+?"))
			}

			method, path, _ := strings.Cut(tc.request, " ")
			a := calling([]string{"a_test.TestA > r.Routes"})
			a.Entries = entriesAt("r.go", lines)
			a.Requests = []Request{{Test: "a_test.TestA", Method: method, Path: path}}

			var got []string

			for i, e := range TestsOfEntries(a) {
				mark := strings.Repeat("+", len(e.Tests)) + strings.Repeat("?", len(e.Unsure))
				got = append(got, mark+lines[i])
			}

			if !slices.Equal(got, tc.entries) {
				t.Errorf("TestsOfEntries() = %q, want %q", got, tc.entries)
			}
		})
	}
}

func entriesAt(file string, lines []string) []Entry {
	var entries []Entry

	for _, line := range lines {
		method, path, _ := strings.Cut(line, " ")
		entries = append(entries, Entry{Method: method, Path: path, File: file, Line: 1})
	}

	return entries
}
