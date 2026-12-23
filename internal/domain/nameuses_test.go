package domain

import (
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
		},
		Entries: []Entry{{Handler: "m.Handler", Middleware: []string{"m.Wrap"}}},
	}

	// 数は、テスト以外の別のファイルで数え、0 のものは出さない（HOT-02）。
	// 同じファイルかテストからだけ使う関数、Go が呼ぶ関数、名前を書かずに呼ぶ関数、入口、interface に求められるメソッドは、使われていないとしない
	want := []NameUse{
		{Name: "T", Line: 1, Users: 1},
		{Name: "ID", Line: 2, Users: 1},
		{Name: "Order", Line: 3, Users: 2},
		{Name: "Unused", Line: 9, Unused: true},
	}
	if got := NameUsesOf(a, "m/m.go"); !reflect.DeepEqual(got, want) {
		t.Errorf("NameUsesOf(m/m.go) = %+v, want %+v", got, want)
	}

	// テストのファイルの関数は、go test が呼ぶので、使われていないとしない
	if got := NameUsesOf(a, "m/m_test.go"); got != nil {
		t.Errorf("NameUsesOf(m/m_test.go) = %+v, want nil", got)
	}
}
