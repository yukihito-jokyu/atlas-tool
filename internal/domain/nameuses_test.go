package domain

import (
	"fmt"
	"reflect"
	"testing"
)

func TestNameUsesOf(t *testing.T) {
	t.Parallel()

	fn := func(name, receiver string, line int) Function {
		return Function{FullName: "m." + name, Name: name, Receiver: receiver, File: "m/m.go", StartLine: line}
	}
	a := &Analysis{
		Functions: []Function{
			fn("Order", "", 3),
			fn("self", "", 5),
			fn("onlyTests", "", 7),
			fn("Unused", "", 9),
			fn("init", "", 11),
			fn("main", "", 13),
			fn("Impl", "T", 15),
			fn("Passed", "", 17),
			fn("Handler", "", 19),
			fn("Wrap", "", 21),
			{FullName: "m.Format", Name: "Format", Receiver: "T", File: "m/m.go", StartLine: 23, Satisfies: true},
			fn("init", "T", 25),
			// func (*A[T]) Reset() {}; func (*B[T]) Reset() {} のように、同じ行の、同じ名前のメソッド
			{FullName: "(*m.A[T]).Reset", Name: "Reset", Receiver: "*A[T]", File: "m/m.go", StartLine: 27},
			{FullName: "(*m.B[T]).Reset", Name: "Reset", Receiver: "*B[T]", File: "m/m.go", StartLine: 27},
			{FullName: "m.TestUnused", Name: "TestUnused", File: "m/m_test.go", StartLine: 3},
		},
		Definitions: []Definition{
			{Name: "Order", File: "m/m.go", Line: 3, Function: "m.Order"},
			{Name: "self", File: "m/m.go", Line: 5, Function: "m.self"},
			{Name: "onlyTests", File: "m/m.go", Line: 7, Function: "m.onlyTests"},
			{Name: "T", File: "m/m.go", Line: 1},
			{Name: "Other", File: "u/a.go", Line: 1},
		},
		Refs: []FileRefs{
			{File: "m/m.go", Refs: []Ref{{Line: 6, Column: 1, Definition: 1}}},
			{
				File: "m/m_test.go",
				Refs: []Ref{{Line: 4, Column: 1, Definition: 2}, {Line: 5, Column: 1, Definition: 0}},
			},
			{File: "u/a.go", Refs: []Ref{{Line: 2, Column: 1, Definition: 0}, {Line: 3, Column: 1, Definition: 0}}},
			{
				File: "u/b.go",
				Refs: []Ref{
					{Line: 2, Column: 1, Definition: 0},
					{Line: 2, Column: 9, Definition: 3},
					{Line: 3, Column: 1, Definition: 4},
				},
			},
		},
		Fields: []Field{
			{Name: "ID", File: "m/m.go", Line: 2, Users: []string{"m/m_test.go", "u/a.go"}},
			{Name: "Note", File: "m/m.go", Line: 2, Users: []string{"m/m_test.go"}},
			{Name: "Left", File: "u/a.go", Line: 1, Users: []string{"m/m.go"}},
		},
		Calls: []Call{
			{Caller: "u.Run", Callee: "m.Impl", File: "u/a.go", Kind: CallInterface},
			{Caller: "u.Run", Callee: "m.Passed", File: "u/a.go", Kind: CallFuncValue},
			{Caller: "u.Run", Callee: "(*m.A[T]).Reset", File: "u/a.go"},
		},
		Entries: []Entry{{Handler: "m.Handler", Middleware: []string{"m.Wrap"}}},
	}

	// 数は、テスト以外の別のファイルで数え、0 のものは出さない（HOT-02）。
	// 同じファイルかテストからだけ使う関数、Go が呼ぶ関数、名前を書かずに呼ぶ関数、入口、interface に求められるメソッドは、使われていないとしない。
	// Go が呼ぶ init は、レシーバーのない関数だけである。使われていない関数は、同じ行の同じ名前と分けられるよう、FullName も持つ
	want := []NameUse{
		{Name: "T", Line: 1, Users: 1},
		{Name: "ID", Line: 2, Users: 1},
		{Name: "Order", Line: 3, Users: 2},
		{Name: "Unused", Line: 9, Unused: true, Function: "m.Unused"},
		{Name: "init", Line: 25, Unused: true, Function: "m.init"},
		{Name: "Reset", Line: 27, Unused: true, Function: "(*m.B[T]).Reset"},
	}
	a.NameUses = NameUses(a)

	for i := range want {
		want[i].File = "m/m.go"
	}

	if got := NameUsesOf(a, "m/m.go"); !reflect.DeepEqual(got, want) {
		t.Errorf("NameUsesOf(m/m.go) = %+v, want %+v", got, want)
	}

	// テストのファイルの関数は、go test が呼ぶので、使われていないとしない
	if got := NameUsesOf(a, "m/m_test.go"); got != nil {
		t.Errorf("NameUsesOf(m/m_test.go) = %+v, want nil", got)
	}
}

// HOT-08。ファイルを開くたびに、ほかのファイルの参照と呼び出しをたどらない。
// ほかのファイルを増やしても、1 つのファイルの Code を作る手間が変わらないことを、メモリを取る回数で確かめる。
//
//nolint:paralleltest // AllocsPerRun は、ほかのテストと並べると数がずれる
func TestCodeOfDoesNotScanOtherFiles(t *testing.T) {
	src := []byte("package p\n\nfunc F0() {}\n")
	allocs := func(files int) float64 {
		a := &Analysis{}

		for i := range files {
			file := fmt.Sprintf("p/f%d.go", i)
			name := fmt.Sprintf("F%d", i)
			a.Functions = append(a.Functions, Function{FullName: "p." + name, Name: name, File: file, StartLine: 3})
			a.Definitions = append(a.Definitions, Definition{Name: name, File: file, Line: 3, Function: "p." + name})
			next := (i + 1) % files
			a.Refs = append(a.Refs, FileRefs{File: file, Refs: []Ref{{Line: 4, Column: 1, Definition: next}}})
			a.Calls = append(a.Calls, Call{Caller: "p." + name, Callee: fmt.Sprintf("p.F%d", next), File: file})
		}

		a.NameUses = NameUses(a)

		return testing.AllocsPerRun(20, func() { CodeOf(a, "p/f0.go", src, func(string) bool { return true }) })
	}

	if few, many := allocs(10), allocs(2000); few != many {
		t.Errorf("allocations = %v with 10 files, %v with 2000 files, want the same", few, many)
	}
}
