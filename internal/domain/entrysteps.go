package domain

import (
	"cmp"
	"slices"
)

// EntryStep は、入口から呼ばれる関数を、呼ばれる順に並べた 1 行（ENT-02）。
type EntryStep struct {
	// Number は、上から数えた通し番号で、1 から始まる。
	Number int
	// Depth は、呼び出しの深さ。入口のいちばん外側の関数を 0 とする。
	Depth int
	// Function は、関数の FullName。
	Function string
	// File と Line は、呼んでいる行。入口の Middleware と Handler では、登録の行にする。
	File string
	Line int
	// Via は、interface 越しに呼ぶときの、interface のメソッドの FullName。
	Via string
	// First は、同じ関数が前の行にあるときの、その行の Number。その行と同じなので、中は並べない（ENT-06）。初めて出たときは 0。
	First int
}

// EntrySteps は、entry が受け付けたときに呼ばれる関数を、呼ばれる順に並べて返す。
//
// Middleware を外側から順に、最後に Handler を、1 つ手前の関数の中に置く。手前の関数の Call に次の関数があればその所に、
// なければ（標準ライブラリか外の部品を通して呼ぶときなど）手前の関数の呼び出しの後に置く。
// 関数の中は、Call の Order の順に並べる。呼び出しは、関数の図の呼ばれる側（FUN-01）と同じく、名前で呼ぶもの、interface を通すもの、
// 値として書くものをたどり、受け取った関数の呼び出しはたどらない。テストの関数と、リポジトリの外の関数は入れない（ENT-07）。
// Handler か Middleware が Literals のリテラルなら、その関数の中では、リテラルの中の呼び出しだけを並べる。
func EntrySteps(a *Analysis, entry Entry) []EntryStep {
	chain := slices.Clone(entry.Middleware)
	if entry.Handler != "" {
		chain = append(chain, entry.Handler)
	}

	if len(chain) == 0 {
		return nil
	}

	isTest := map[string]bool{}

	for _, fn := range a.Functions {
		if fn.IsTest() {
			isTest[fn.FullName] = true
		}
	}

	callsOf := map[string][]Call{}

	for _, call := range a.Calls {
		if !isTest[call.Callee] {
			callsOf[call.Caller] = append(callsOf[call.Caller], call)
		}
	}

	for _, calls := range callsOf {
		slices.SortFunc(calls, func(x, y Call) int {
			return cmp.Or(cmp.Compare(x.Order, y.Order), cmp.Compare(x.Line, y.Line), cmp.Compare(x.Callee, y.Callee))
		})
	}

	s := entrySteps{entry: entry, chain: chain, callsOf: callsOf, first: map[string]int{}}
	s.visit(EntryStep{Function: chain[0], File: entry.File, Line: entry.Line}, 0)

	return s.steps
}

type entrySteps struct {
	entry   Entry
	chain   []string
	callsOf map[string][]Call
	first   map[string]int
	steps   []EntryStep
}

// visit は、step と、その関数が呼ぶ関数を並べる。link は、step が chain の何番目かで、chain になければ -1。
func (s *entrySteps) visit(step EntryStep, link int) {
	step.Number = len(s.steps) + 1
	step.First = s.first[step.Function]
	s.steps = append(s.steps, step)

	next := EntryStep{Depth: step.Depth + 1, File: s.entry.File, Line: s.entry.Line}
	if link >= 0 && link+1 < len(s.chain) {
		next.Function = s.chain[link+1]
	}

	// 2 回目の行でも中は開かないが、次の Middleware と受け付ける関数は、ここにしか置けない。
	if step.First == 0 {
		s.first[step.Function] = step.Number
		next.Function = s.visitCalls(step, link, next)
	}

	if next.Function != "" {
		s.visit(next, link+1)
	}
}

// visitCalls は、step の関数が呼ぶ関数を並べる。途中で next を置いたら空を、置かなければ next の関数を返す。
func (s *entrySteps) visitCalls(step EntryStep, link int, next EntryStep) string {
	for _, call := range s.callsOf[step.Function] {
		switch {
		case link >= 0 && s.entry.isOutsideLiterals(step.Function, call):
		case next.Function != "" && call.Callee == next.Function:
			s.visit(next, link+1)

			next.Function = ""

		case call.Kind != CallFuncValue:
			s.visit(EntryStep{
				Depth: step.Depth + 1, Function: call.Callee, File: call.File, Line: call.Line, Via: call.Via,
			}, -1)
		}
	}

	return next.Function
}

// isOutsideLiterals は、function が e の Literals のリテラルを持ち、call がそのどれの中にもないかを返す。
func (e Entry) isOutsideLiterals(function string, call Call) bool {
	literals := slices.DeleteFunc(
		slices.Clone(e.Literals),
		func(l Literal) bool { return l.Function != function },
	)

	return len(literals) > 0 && !Entry{Literals: literals}.isInLiterals(call)
}

// WidestEntry は、読む順番（TUR-01）と同じく、呼ばれる関数のファイルが最も多い入口を返す。
// どの入口からも、リポジトリの関数が呼ばれなければ false を返す。
func WidestEntry(a *Analysis) (Entry, bool) {
	entry, files := newTour(a).widestEntry()

	return entry, len(files) > 0
}

// FunctionsOfSteps は、steps の関数の宣言を、steps と同じ並びで返す。解析結果になければ、ゼロ値にする。
// init のように同じ名前の関数がいくつもあれば、step の行か、literals のうちその関数のリテラルを含むものにする。
// 入口の Middleware と Handler の行は登録の行なので、別の init のリテラルで登録していれば、literals で決まる。
// 含むものがなければ、ファイル、行の順で先のものにする。
func FunctionsOfSteps(a *Analysis, literals []Literal, steps []EntryStep) []Function {
	byName := functionsByName(a)
	found := make([]Function, len(steps))

	for i, step := range steps {
		var candidates []Function

		for _, index := range byName[step.Function] {
			candidates = append(candidates, a.Functions[index])
		}

		if len(candidates) == 0 {
			continue
		}

		at := slices.IndexFunc(candidates, func(fn Function) bool {
			return fn.contains(Call{File: step.File, Line: step.Line}) ||
				slices.ContainsFunc(literals, func(l Literal) bool {
					return l.Function == step.Function && fn.contains(Call{File: l.File, Line: l.StartLine})
				})
		})
		if at < 0 {
			found[i] = slices.MinFunc(candidates, comparePlaces)
		} else {
			found[i] = candidates[at]
		}
	}

	return found
}
