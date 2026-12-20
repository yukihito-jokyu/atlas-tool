package domain

import "sort"

// addSimilar は、まだ組になっていない関数のうち、同じファイルにあり、変えていない行が、長いほうの関数の半分より多いものを組にする。
// 半分より多いので、同じ行に 2 つの関数がなければ、相手は 1 つしかない。変えていないファイルにも、いくつもある init が残っている。
func (p functionPairs) addSimilar(olds, news changeSide) {
	before, after := olds.analysis.Functions, news.analysis.Functions
	byFile := func(fn Function) string { return fn.File }
	remaining := groupAlone(after, p.toBefore, byFile)

	for path, indexes := range groupAlone(before, p.toAfter, byFile) {
		owners := map[int]int{}

		for _, j := range remaining[olds.pathInOther(path)] {
			for line := after[j].StartLine; line <= after[j].EndLine; line++ {
				owners[line] = j
			}
		}

		for _, i := range indexes {
			for j, count := range sharedLines(olds.files[path].lines, before[i], owners) {
				if 2*count > max(before[i].lineCount(), after[j].lineCount()) {
					p.add(i, j)
				}
			}
		}
	}
}

// sharedLines は、fn の変えていない行の数を、その行が後で入っている関数の番号ごとに返す。owners は、後の行ごとの関数の番号。
func sharedLines(lines []LineChange, fn Function, owners map[int]int) map[int]int {
	shared := map[int]int{}

	for line := fn.StartLine; line <= fn.EndLine; line++ {
		if owner, ok := owners[lineAfter(lines, line)]; ok {
			shared[owner]++
		}
	}

	return shared
}

// lineAfter は、前の line 行目が、後の何行目かを返す。変えた行なら 0 を返す。
func lineAfter(lines []LineChange, line int) int {
	i := sort.Search(len(lines), func(i int) bool { return lines[i].Old.last() >= line })
	if i < len(lines) && lines[i].Old.Count > 0 && lines[i].Old.Start <= line {
		return 0
	}

	if i == 0 {
		return line
	}

	return line - lines[i-1].Old.last() + lines[i-1].New.last()
}

// last は、終わりの行を返す。行がなければ、Start と同じく、すぐ前の行を返す。
func (r LineRange) last() int {
	return r.Start + max(r.Count-1, 0)
}

func (f Function) lineCount() int {
	return f.EndLine - f.StartLine + 1
}
