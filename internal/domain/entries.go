package domain

import (
	"cmp"
	"slices"
)

// ReachedEntries は、from の関数から呼んでいる側へたどって着く入口を返す。段の上限はなく、たどり方は ImpactOfFunctions と同じ。
// from の関数か、影響を受ける関数が、Handler か Middleware にある入口に届くとする。
// Handler や Middleware が Literals のリテラルなら、そのリテラルの中から呼んでいるか、リテラルを囲む関数が from にあるときだけ届くとする。
// Handler が空の入口は、どの関数が受け付けるかわからない。Middleware から届くものだけを返し、ほかは届かないとは限らない。
// 並びは、File、行、Path、Method の順にする。
func ReachedEntries(a *Analysis, from []Function) []Entry {
	isFrom, isReached := map[string]bool{}, map[string]bool{}

	for _, fn := range from {
		isFrom[fn.FullName], isReached[fn.FullName] = true, true
	}

	for _, impact := range ImpactOfFunctions(a, from, 0) {
		// テストの偽物を通して、本体へ進まない。
		isReached[impact.Target.FullName] = !impact.Target.IsTest()
	}

	var calls []Call

	for _, call := range a.Calls {
		if isReached[call.Callee] && call.Kind != CallFuncValue {
			calls = append(calls, call)
		}
	}

	var entries []Entry

	for _, entry := range a.Entries {
		isLiteral := func(name string) bool {
			return slices.ContainsFunc(entry.Literals, func(l Literal) bool { return l.Function == name })
		}

		if slices.ContainsFunc(append([]string{entry.Handler}, entry.Middleware...), func(name string) bool {
			return isReached[name] && !isLiteral(name) || isFrom[name]
		}) || slices.ContainsFunc(calls, entry.isInLiterals) {
			entries = append(entries, entry)
		}
	}

	slices.SortStableFunc(entries, compareEntries)

	return entries
}

func compareEntries(x, y Entry) int {
	return cmp.Or(
		cmp.Compare(x.File, y.File), cmp.Compare(x.Line, y.Line),
		cmp.Compare(x.Path, y.Path), cmp.Compare(x.Method, y.Method),
	)
}

func (e Entry) isInLiterals(call Call) bool {
	return slices.ContainsFunc(e.Literals, func(l Literal) bool {
		return call.File == l.File && l.StartLine <= call.Line && call.Line <= l.EndLine
	})
}
