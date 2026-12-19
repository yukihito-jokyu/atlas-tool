package domain

import (
	"cmp"
	"maps"
	"slices"
)

// ChangeImpact は、変更した関数の影響を受ける関数。
// Target は、後のコードの関数。後のコードで見つからなければ、前のコードの関数。
type ChangeImpact struct {
	Impact[Function, Call]

	// Before は、Depth と Links が、前のコードをたどったものであること。Links の行も、前のコードで数える。
	Before bool
}

// impactsOfChanges は、変更した関数の影響を返す。
// 後にある関数は後のコードで、削除した関数と、名前を変えた関数の前の名前は、前のコードでたどる。
// 両方で見つかれば段の小さいほうを、同じなら後のコードのものを使う。
func impactsOfChanges(
	before, after *Analysis, changed []FunctionChange, pairs functionPairs, limit int,
) []ChangeImpact {
	var olds, news []Function

	isChanged := map[Function]bool{}

	for _, c := range changed {
		if c.After != nil {
			news = append(news, *c.After)
			isChanged[*c.After] = true
		}

		if c.After == nil || c.Status == ChangeRenamed {
			olds = append(olds, *c.Before)
		}
	}

	found := map[Function]ChangeImpact{}
	for _, impact := range ImpactOfFunctions(after, news, limit) {
		found[impact.Target] = ChangeImpact{Impact: impact}
	}

	current := map[Function]Function{}
	for i, j := range pairs.toAfter {
		current[before.Functions[i]] = after.Functions[j]
	}

	for _, impact := range ImpactOfFunctions(before, olds, limit) {
		if fn, ok := current[impact.Target]; ok {
			impact.Target = fn
		}

		known, ok := found[impact.Target]
		if !isChanged[impact.Target] && (!ok || impact.Depth < known.Depth) {
			found[impact.Target] = ChangeImpact{Impact: impact, Before: true}
		}
	}

	return slices.SortedFunc(maps.Values(found), func(x, y ChangeImpact) int {
		return cmp.Or(cmp.Compare(x.Depth, y.Depth), compareFunctions(x.Target, y.Target))
	})
}
