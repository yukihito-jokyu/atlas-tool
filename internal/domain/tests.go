package domain

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// IsTest は、テストのファイルかどうかを返す。
func (f File) IsTest() bool {
	return isTestFile(f.Path)
}

// IsTest は、テストのファイルに書いた関数かどうかを返す。
func (f Function) IsTest() bool {
	return isTestFile(f.File)
}

// Tests は、テストありの関数の FullName ごとに、それを名前でじかに呼ぶテストの関数の FullName を、文字の順で返す。
// テストの関数は、ほかのテストの関数から呼ばれていても入れない。
// Unreadable にあるパッケージのテストは読めていないので、そのテストが呼ぶ関数も、ここに入らない。
func Tests(a *Analysis) map[string][]string {
	isTarget := map[string]bool{}
	for _, fn := range a.Functions {
		isTarget[fn.FullName] = !fn.IsTest()
	}

	tests := map[string][]string{}

	for _, call := range a.Calls {
		if call.Kind == CallDirect && isTestFile(call.File) && isTarget[call.Callee] {
			tests[call.Callee] = append(tests[call.Callee], call.Caller)
		}
	}

	for callee, callers := range tests {
		slices.Sort(callers)

		tests[callee] = slices.Compact(callers)
	}

	return tests
}

// TestedFiles は、テストありの関数が 1 つでもあるファイルの Path を返す。
func TestedFiles(a *Analysis) map[string]bool {
	tests := Tests(a)
	files := map[string]bool{}

	for _, fn := range a.Functions {
		if tests[fn.FullName] != nil {
			files[fn.File] = true
		}
	}

	return files
}

// IsTestEntry は、go test の -run で名前を選んで流せる、テストのファイルの関数かを返す。
// go test と同じく、Test か Fuzz の後が空か小文字でない名前の、レシーバのない関数にする。TestMain は流すものではない。
// Example は、// Output: がないと選んでも流れず、それは解析の結果からわからないので入れない。
// 引数の型は見ないので、名前だけが合う関数も入る。
func (f Function) IsTestEntry() bool {
	if !f.IsTest() || f.Receiver != "" || f.Name == "TestMain" {
		return false
	}

	for _, prefix := range []string{"Test", "Fuzz"} {
		if rest, ok := strings.CutPrefix(f.Name, prefix); ok {
			next, _ := utf8.DecodeRuneInString(rest)

			return rest == "" || !unicode.IsLower(next)
		}
	}

	return false
}

func isTestFile(path string) bool {
	return strings.HasSuffix(path, "_test.go")
}
