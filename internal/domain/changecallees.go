package domain

import "slices"

// reviewNumbers は、前か後のコードの関数から、ReviewPlace の Callees の番号を引くもの。
type reviewNumbers struct {
	// changed は、変更した関数の ID。前と後の関数のどちらからも引く。
	changed map[Function]int
	places  map[Function]int
	// current は、FunctionChanges の current。
	current map[Function]Function
}

func newReviewNumbers(found FunctionChanges) reviewNumbers {
	numbers := reviewNumbers{map[Function]int{}, map[Function]int{}, found.current}

	for id, change := range found.Functions {
		for _, fn := range []*Function{change.Before, change.After} {
			if fn != nil {
				numbers.changed[*fn] = id
			}
		}
	}

	return numbers
}

// calleesOf は、side のコードの links で呼ぶ関数の番号を返す。
func (n reviewNumbers) calleesOf(links []Call, side reviewSide) []int {
	callees := make([]int, 0, len(links))

	for _, link := range links {
		callee := *side.functions[link.Callee]
		if id, ok := n.changed[callee]; ok {
			callees = append(callees, id)
		}

		// 一覧の関数は、後のコードにもあれば、後のコードのもの
		if fn, ok := n.current[callee]; ok {
			callee = fn
		}

		if i, ok := n.places[callee]; ok {
			callees = append(callees, i)
		}
	}

	slices.Sort(callees)

	return slices.Compact(callees)
}

// edgesOf は、impacts の番号ごとに、その関数が呼ぶ、impacts の関数の番号と、変更した関数の ID に len(impacts) を足したものを返す。
// 呼び出しは、Links と同じく、Before なら前のコードで、ほかは後のコードで見る。段に関係なく、すべての呼び出しを入れる。
func (n reviewNumbers) edgesOf(impacts []ChangeImpact, olds, news reviewSide) [][]int {
	index := make(map[Function]int, len(impacts))
	for i, impact := range impacts {
		index[impact.Target] = i
	}

	previous := make(map[Function]Function, len(n.current))
	for old, fn := range n.current {
		previous[fn] = old
	}

	edges := make([][]int, len(impacts))

	for i, impact := range impacts {
		side, caller := news, impact.Target
		if impact.Before {
			side = olds

			if old, ok := previous[caller]; ok {
				caller = old
			}
		}

		for _, callee := range side.calleesOf(caller) {
			edges[i] = append(edges[i], n.nodesOf(callee, index)...)
		}
	}

	return edges
}

// nodesOf は、callee の、edgesOf の番号を返す。変更した関数でも、影響を受ける関数でもなければ、空を返す。
func (n reviewNumbers) nodesOf(callee Function, index map[Function]int) []int {
	var nodes []int

	if id, ok := n.changed[callee]; ok {
		nodes = append(nodes, len(index)+id)
	}

	if fn, ok := n.current[callee]; ok {
		callee = fn
	}

	if j, ok := index[callee]; ok {
		nodes = append(nodes, j)
	}

	return nodes
}
