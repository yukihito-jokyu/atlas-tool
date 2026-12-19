package domain

import (
	"fmt"
	"path"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestImpactOfFunctions(t *testing.T) {
	t.Parallel()

	chain := []string{"b.B > a.A", "c.C > b.B", "d.D > c.C", "e.E > d.D"}

	tests := []struct {
		name  string
		calls []string
		from  string
		limit int
		want  []string
	}{
		{"1 段だけ", chain, "a.A", 1, []string{"1 b.B > a.A"}},
		{"3 段まで", chain, "a.A", 3, []string{"1 b.B > a.A", "2 c.C > b.B", "3 d.D > c.C"}},
		{"すべて", chain, "a.A", 0, []string{"1 b.B > a.A", "2 c.C > b.B", "3 d.D > c.C", "4 e.E > d.D"}},
		{"呼ばれていない", chain, "e.E", 0, nil},
		{"ない関数", chain, "x.X", 0, nil},
		{
			"互いに呼び合う",
			[]string{"a.A > b.B", "b.B > a.A", "c.C > b.B"},
			"a.A", 0,
			[]string{"1 b.B > a.A", "2 c.C > b.B"},
		},
		{
			"選んだものの先にある輪",
			[]string{"b.B > a.A", "b.B > d.D", "c.C > b.B", "d.D > c.C"},
			"a.A", 0,
			[]string{"1 b.B > a.A", "2 c.C > b.B", "3 d.D > c.C"},
		},
		{
			"自分を呼ぶ",
			[]string{"a.A > a.A", "b.B > a.A", "b.B > b.B"},
			"a.A", 0,
			[]string{"1 b.B > a.A"},
		},
		{
			"近いほうの段にする",
			[]string{"d.D > c.C", "c.C > b.B", "b.B > a.A", "d.D > a.A"},
			"a.A", 0,
			[]string{"1 b.B > a.A", "1 d.D > a.A", "2 c.C > b.B"},
		},
		{
			"1 つ手前の段へのつながりをすべて持つ",
			[]string{"b.B > a.A", "b.B > a.A", "c.C > a.A", "d.D > c.C", "d.D > b.B"},
			"a.A", 0,
			[]string{"1 b.B > a.A, a.A", "1 c.C > a.A", "2 d.D > c.C, b.B"},
		},
		{
			"いちばん近い出発点から数え、出発点は入れない",
			[]string{"b.B > a.A", "c.C > b.B", "d.D > c.C", "d.D > x.X"},
			"c.C a.A c.C", 0,
			[]string{"1 b.B > a.A", "1 d.D > c.C"},
		},
		{
			"名前で呼ぶ、interface 越しに呼ぶ、値として書くをたどる",
			[]string{"b.B > a.A direct", "c.C > a.A interface", "d.D > a.A passed"},
			"a.A", 0,
			[]string{"1 b.B > a.A", "1 c.C > a.A", "1 d.D > a.A"},
		},
		{
			"受け取った関数の呼び出しはたどらない",
			[]string{"b.B > a.A funcValue", "c.C > b.B"},
			"a.A", 0,
			nil,
		},
		{
			"テストの偽物から本体へ進まない",
			[]string{"f_test.Save > a.A", "b.B > f_test.Save interface", "c.C > b.B", "t_test.TestB > b.B"},
			"a.A", 0,
			[]string{"1 f_test.Save > a.A"},
		},
		{
			"テストの補助の関数からテストへ進む",
			[]string{"h_test.help > a.A", "t_test.TestA > h_test.help", "b.B > a.A", "t_test.TestB > b.B"},
			"a.A", 0,
			[]string{"1 b.B > a.A", "1 h_test.help > a.A", "2 t_test.TestA > h_test.help", "2 t_test.TestB > b.B"},
		},
		{
			"テストの関数を選ぶ",
			[]string{"t_test.TestA > h_test.help", "b.B > h_test.help funcValue", "c.C > h_test.help passed"},
			"h_test.help", 0,
			[]string{"1 t_test.TestA > h_test.help"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			a := calling(tc.calls)

			var from []Function

			for name := range strings.FieldsSeq(tc.from) {
				from = append(from, functionsNamed(a, name)...)
			}

			for range 2 {
				var got []string
				for _, impact := range ImpactOfFunctions(a, from, tc.limit) {
					got = append(got, describe(impact))
				}

				if !reflect.DeepEqual(got, tc.want) {
					t.Fatalf("ImpactOfFunctions() = %q, want %q", got, tc.want)
				}

				slices.Reverse(a.Functions)
				slices.Reverse(a.Calls)
				slices.Reverse(from)
			}
		})
	}
}

func TestImpactOfFunctionsWithSameName(t *testing.T) {
	t.Parallel()

	first := Function{FullName: "app.init", File: "a.go", StartLine: 3, EndLine: 5}
	second := Function{FullName: "app.init", File: "a.go", StartLine: 7, EndLine: 9}
	other := Function{FullName: "app.init", File: "b.go", StartLine: 7, EndLine: 9}
	target := Function{FullName: "app.Setup", File: "c.go", StartLine: 3, EndLine: 3}
	call := Call{Caller: "app.init", Callee: "app.Setup", File: "a.go", Line: 8, Kind: CallDirect}
	a := &Analysis{Functions: []Function{first, other, second, target}, Calls: []Call{call}}

	want := []Impact[Function, Call]{{Target: second, Depth: 1, Links: []Call{call}}}
	if got := ImpactOfFunctions(a, []Function{target}, 0); !reflect.DeepEqual(got, want) {
		t.Errorf("ImpactOfFunctions() = %v, want %v", got, want)
	}
}

func TestImpactOrderOnSameLine(t *testing.T) {
	t.Parallel()

	changed := Function{FullName: "a.A", File: "a/a.go", StartLine: 3, EndLine: 3}
	first := Function{FullName: "b.init", File: "b/b.go", StartLine: 3, EndLine: 4}
	second := Function{FullName: "b.init", File: "b/b.go", StartLine: 3, EndLine: 5}
	a := &Analysis{
		Packages: []Package{{Path: "a"}, {Path: "b"}, {Path: "c"}},
		Files:    []File{{Path: "b/b.go", Package: "b"}},
		Functions: []Function{
			changed, first, second,
		},
		Imports: []Import{{File: "b/b.go", Package: "a", Line: 1}, {File: "b/b.go", Package: "c", Line: 1}},
		Calls:   []Call{{Caller: "b.init", Callee: "a.A", File: "b/b.go", Line: 4, Kind: CallDirect}},
	}

	for range 50 {
		functions := ImpactOfFunctions(a, []Function{changed}, 0)
		if len(functions) != 2 || functions[0].Target != first || functions[1].Target != second {
			t.Fatalf("ImpactOfFunctions() = %v, want %v, %v", functions, first, second)
		}

		packages := ImpactOfPackages(a, []string{"a", "c"}, 0)
		if len(packages) != 1 || !slices.Equal(packages[0].Links, a.Imports) {
			t.Fatalf("ImpactOfPackages() = %v, want links %v", packages, a.Imports)
		}
	}
}

func TestImpactOfFiles(t *testing.T) {
	t.Parallel()

	a := calling([]string{
		"a.A > a.inner",
		"b.Near > a.inner",
		"b.Far > c.C",
		"c.C > b.Near",
		"a.A > c.C",
		"a_test.TestA > a.A",
		"d.D > b.Far",
	})

	tests := []struct {
		name  string
		from  []string
		limit int
		want  []string
	}{
		{
			"すべて",
			[]string{"a.go"},
			0,
			// b.Far は 3 段で、2 段の c.go を呼ぶので、b.go から c.go へも、段の大きい側へ戻るつながりがある
			[]string{
				"1 a_test.go > a.go: 1 a_test.TestA > a.A",
				"1 b.go > a.go c.go: 1 b.Near > a.inner, 3 b.Far > c.C",
				"2 c.go > b.go: 2 c.C > b.Near",
				"4 d.go > b.go: 4 d.D > b.Far",
			},
		},
		{
			"1 段だけ",
			[]string{"a.go"},
			1,
			[]string{"1 a_test.go > a.go: 1 a_test.TestA > a.A", "1 b.go > a.go: 1 b.Near > a.inner"},
		},
		{
			"複数のファイル",
			[]string{"a.go", "b.go"},
			0,
			[]string{
				"1 a_test.go > a.go: 1 a_test.TestA > a.A",
				"1 c.go > b.go: 1 c.C > b.Near",
				"1 d.go > b.go: 1 d.D > b.Far",
			},
		},
		{"ないファイル", []string{"x.go"}, 0, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var got []string

			for _, impact := range ImpactOfFiles(a, tc.from, tc.limit) {
				var functions []string
				for _, fn := range impact.Functions {
					functions = append(functions, describe(fn))
				}

				got = append(got, fmt.Sprintf(
					"%d %s > %s: %s",
					impact.Depth, impact.File.Path, strings.Join(impact.Links, " "), strings.Join(functions, ", "),
				))
			}

			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("ImpactOfFiles() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestImpactOfPackages(t *testing.T) {
	t.Parallel()

	a := importing([]string{
		"b/one.go > a",
		"b/two.go > a",
		"b/two.go > fmt",
		"c/c.go > b",
		"d/d.go > c",
		"d/d.go > a",
		"e/e_test.go > a",
		"a/a_test.go > c",
		"f/f.go > c",
	})
	for _, pkg := range a.Packages {
		a.Files = append(a.Files,
			File{Path: pkg.Dir + "/one.go", Package: pkg.Path},
			File{Path: pkg.Dir + "/two.go", Package: pkg.Path},
			File{Path: pkg.Dir + "/" + pkg.Dir + ".go", Package: pkg.Path},
			File{Path: pkg.Dir + "/" + pkg.Dir + "_test.go", Package: pkg.Path},
		)
	}

	tests := []struct {
		name  string
		from  []string
		limit int
		want  []string
	}{
		{"すべて", []string{"a"}, 0, []string{"1 b: b/one.go, b/two.go", "1 d: d/d.go", "2 c: c/c.go", "3 f: f/f.go"}},
		{"1 段だけ", []string{"a"}, 1, []string{"1 b: b/one.go, b/two.go", "1 d: d/d.go"}},
		{"複数のパッケージ", []string{"a", "c"}, 0, []string{"1 b: b/one.go, b/two.go", "1 d: d/d.go, d/d.go", "1 f: f/f.go"}},
		{"ないパッケージ", []string{"fmt"}, 0, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var from, got []string
			for _, dir := range tc.from {
				from = append(from, path.Join("example.com/app", dir))
			}

			for _, impact := range ImpactOfPackages(a, from, tc.limit) {
				var files []string
				for _, imp := range impact.Links {
					files = append(files, imp.File)
				}

				got = append(got, fmt.Sprintf("%d %s: %s", impact.Depth, impact.Target.Dir, strings.Join(files, ", ")))
			}

			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("ImpactOfPackages() = %q, want %q", got, tc.want)
			}
		})
	}
}

func calling(lines []string) *Analysis {
	a := &Analysis{}

	for i, line := range lines {
		words := append(strings.Fields(strings.Replace(line, " > ", " ", 1)), string(CallDirect))
		call := Call{Caller: words[0], Callee: words[1], File: fileOf(words[0]), Line: i + 1, Kind: CallKind(words[2])}
		a.Calls = append(a.Calls, call)

		for _, name := range words[:2] {
			file := File{Path: fileOf(name)}
			if !slices.Contains(a.Files, file) {
				a.Files = append(a.Files, file)
			}

			fn := Function{
				FullName: name, Name: name[strings.LastIndex(name, ".")+1:], Receiver: receiverOf(name),
				File: file.Path, StartLine: 1, EndLine: len(lines),
			}
			if !slices.Contains(a.Functions, fn) {
				a.Functions = append(a.Functions, fn)
			}
		}
	}

	return a
}

func receiverOf(name string) string {
	_, rest, _ := strings.Cut(name, "(")
	receiver, _, _ := strings.Cut(rest, ")")

	return receiver
}

func fileOf(name string) string {
	file, _, _ := strings.Cut(name, ".")

	return file + ".go"
}

func functionsNamed(a *Analysis, name string) []Function {
	return slices.DeleteFunc(slices.Clone(a.Functions), func(fn Function) bool { return fn.FullName != name })
}

func describe(impact Impact[Function, Call]) string {
	var callees []string
	for _, call := range impact.Links {
		callees = append(callees, call.Callee)
	}

	return fmt.Sprintf("%d %s > %s", impact.Depth, impact.Target.FullName, strings.Join(callees, ", "))
}
