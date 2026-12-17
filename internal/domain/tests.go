package domain

import (
	"slices"
	"strings"
)

// IsTest は、テストのファイルかどうかを返す。
func (f File) IsTest() bool {
	return isTestFile(f.Path)
}

// IsTest は、テストのファイルに書いた関数かどうかを返す。TestXxx のほかに、補助の関数と、偽物の実装のメソッドも含む。
func (f Function) IsTest() bool {
	return isTestFile(f.File)
}

// Tests は、テストありの関数の FullName ごとに、それを名前でじかに呼ぶテストの関数の FullName を、文字の順で返す。
// interface 越し、受け取った関数、値として書いただけの所は、確かめていない関数にもつながるので数えない。
// テストの関数は、ほかのテストの関数から呼ばれていても入れない。テストなしは、IsTest でない関数のうち、ここにないもの。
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

func isTestFile(path string) bool {
	return strings.HasSuffix(path, "_test.go")
}
