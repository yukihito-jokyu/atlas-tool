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
