package domain

import (
	"cmp"
	"slices"
	"strings"
)

// FunctionChanges は、ブランチの変更を、関数で表したもの（DIF-05、DIF-06）。
type FunctionChanges struct {
	// Functions は、変更した関数。テストの関数も入れる。並びは、ファイル、行の順で、削除した関数は前のファイルと行で並べる。
	Functions []FunctionChange
	// Impacts は、Functions を除いた、影響する関数。テストの関数も入れる。並びは ImpactOfFunctions と同じ。
	Impacts []ChangeImpact
	// Unread は、前か後の Analysis にないので、変更した関数を見落としているかもしれない Go のファイル。
	// Changes の ShownPath で、並びも同じ。コンパイルできないもの、ビルドから外れるもの、解析しないフォルダの中、解析するフォルダの外がある。
	Unread []string
	// current は、組になった前の関数の、後の関数。本体からテストのファイルへ移した関数は、後の本体にはないので入れない。
	current map[Function]Function
}

// FunctionChange は、変更した関数。
type FunctionChange struct {
	// Status は、ChangeAdded、ChangeDeleted、ChangeModified、ChangeRenamed のどれか。
	// 名前は変わらず、ファイルやパッケージ、レシーバのポインタか型引数だけが変わった関数は、ChangeModified にする。
	Status ChangeStatus
	// Before と After は、変える前と後の関数。ChangeAdded では Before が、ChangeDeleted では After が nil になる。
	// ChangeModified でも、片方の側のファイルが Unread なら nil のことがある。このとき、本当は追加か削除かもしれない。
	Before *Function
	After  *Function
}

// functionPairs は、同じ関数とみなした、前と後の Functions の番号。
type functionPairs struct {
	toAfter  map[int]int
	toBefore map[int]int
}

// functionKey は、関数を見分けるもの。パッケージかファイルの Path、レシーバの型、名前の順に並べる。
// init と _ は、同じものがいくつもあることがある。
type functionKey [3]string

// FunctionChangesOf は、changes の変更した関数と、limit の段までの影響を返す。limit の意味は ImpactOfFunctions と同じ。
// before と after は、changes の From と To のコミットを、同じフォルダで解析したもの。
//
// 変更した関数は、func から閉じ括弧までの行に、足した行か消した行がある関数と、前か後にしかない関数。中身は読まないので、空白やコメントだけの変更も数える。
func FunctionChangesOf(changes Changes, before, after *Analysis, limit int) FunctionChanges {
	olds, news := sidesOf(changes, before, after)
	pairs := pairFunctions(olds, news)

	functions := changedFunctions(olds, news, pairs)

	current := make(map[Function]Function, len(pairs.toAfter))
	for i, j := range pairs.toAfter {
		if before.Functions[i].IsTest() || !after.Functions[j].IsTest() {
			current[before.Functions[i]] = after.Functions[j]
		}
	}

	return FunctionChanges{
		Functions: functions,
		Impacts:   impactsOfChanges(before, after, functions, current, limit),
		Unread:    unreadFiles(changes, olds, news),
		current:   current,
	}
}

func changedFunctions(olds, news changeSide, pairs functionPairs) []FunctionChange {
	var changed []FunctionChange

	for i := range olds.analysis.Functions {
		change := FunctionChange{Before: &olds.analysis.Functions[i]}
		if j, ok := pairs.toAfter[i]; ok {
			change.After = &news.analysis.Functions[j]
		}

		changed = append(changed, change)
	}

	for i := range news.analysis.Functions {
		if _, ok := pairs.toBefore[i]; !ok {
			changed = append(changed, FunctionChange{After: &news.analysis.Functions[i]})
		}
	}

	for i := range changed {
		changed[i].Status = statusOf(changed[i], olds, news)
	}

	// コメントで囲むと、関数の行は変えずに、関数を足すことも削除することもできる
	changed = slices.DeleteFunc(changed, func(c FunctionChange) bool {
		return c.Status != ChangeAdded && c.Status != ChangeDeleted && !olds.isChanged(c.Before) &&
			!news.isChanged(c.After)
	})

	slices.SortStableFunc(changed, func(x, y FunctionChange) int {
		return comparePlaces(*cmp.Or(x.After, x.Before), *cmp.Or(y.After, y.Before))
	})

	return changed
}

// statusOf は、片側にしかない関数でも、もう片側のファイルが読めていなければ、足したとも削除したとも言えないので、ChangeModified を返す。
func statusOf(c FunctionChange, olds, news changeSide) ChangeStatus {
	switch {
	case c.Before == nil && olds.isRead(news.pathInOther(c.After.File)):
		return ChangeAdded
	case c.After == nil && news.isRead(olds.pathInOther(c.Before.File)):
		return ChangeDeleted
	case c.Before != nil && c.After != nil && localKey("", *c.Before) != localKey("", *c.After):
		return ChangeRenamed
	default:
		return ChangeModified
	}
}

// pairFunctions は、前と後の関数を、同じファイルの同じ名前、同じパッケージの同じ名前、同じファイルで変えていない行が多いもの、の順に組にする。
// 名前を先に見るのは、呼ぶ側は名前で呼び、行が同じでも名前が違えば別の関数を呼ぶから。
func pairFunctions(olds, news changeSide) functionPairs {
	pairs := functionPairs{map[int]int{}, map[int]int{}}

	pairs.addUnique(olds.analysis.Functions, news.analysis.Functions,
		func(fn Function) functionKey { return localKey(olds.pathInOther(fn.File), fn) },
		func(fn Function) functionKey { return localKey(fn.File, fn) })
	pairs.addUnique(olds.analysis.Functions, news.analysis.Functions, olds.packageKey, news.packageKey)
	pairs.addSimilar(olds, news)

	return pairs
}

// localKey は、レシーバのポインタと型引数を除く。値のレシーバをポインタに変えても、同じ関数とする。
func localKey(place string, fn Function) functionKey {
	receiver, _, _ := strings.Cut(strings.TrimPrefix(fn.Receiver, "*"), "[")

	return functionKey{place, receiver, fn.Name}
}

// packageKey は、テストのファイルの関数を、ほかと分ける。本体の関数を消して、外部テストパッケージに同じ名前の関数を足せるから。
func (s changeSide) packageKey(fn Function) functionKey {
	place := s.packages[fn.File]
	if isTestFile(fn.File) {
		place += " test"
	}

	return localKey(place, fn)
}

func (p functionPairs) add(before, after int) {
	p.toAfter[before], p.toBefore[after] = after, before
}

// addUnique は、まだ組になっていない関数のうち、キーが同じものが前と後に 1 つずつのものを組にする。
func (p functionPairs) addUnique(before, after []Function, keyBefore, keyAfter func(Function) functionKey) {
	olds, news := groupAlone(before, p.toAfter, keyBefore), groupAlone(after, p.toBefore, keyAfter)

	for key, old := range olds {
		if current := news[key]; len(old) == 1 && len(current) == 1 {
			p.add(old[0], current[0])
		}
	}
}

func groupAlone[K comparable](functions []Function, paired map[int]int, key func(Function) K) map[K][]int {
	groups := map[K][]int{}

	for i, fn := range functions {
		if _, ok := paired[i]; !ok {
			groups[key(fn)] = append(groups[key(fn)], i)
		}
	}

	return groups
}
