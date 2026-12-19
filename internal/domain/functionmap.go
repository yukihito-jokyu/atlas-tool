package domain

import (
	"cmp"
	"slices"
	"strings"
)

// CalleeDepth は、呼ばれる側だけの関数の Depth。段は、呼んでいる側にだけある。
const CalleeDepth = -1

// FunctionMap は、関数の図に描く、選んだ関数の前後（FUN-01）。
type FunctionMap struct {
	// Functions は、描く関数。初めが選んだ関数で、呼んでいる側を段の順に、その後に呼ばれる側だけの関数を並べる。
	Functions []MapFunction
	// Links は、Functions の中の呼び出し。同じ組は 1 つにする。呼んでいる側と選んだ関数どうしのすべてと、選んだ関数が呼ぶもの。
	Links []FunctionLink
}

// MapFunction は、図に描く関数。Depth は、選んだ関数を 0 とし、呼んでいる側の段か、CalleeDepth。
type MapFunction struct {
	Function

	Depth int
	// Callers は、自分を除く、テスト以外の呼ぶ関数の数。図の段の先にあるものも数える。
	Callers int
}

// FunctionLink は、From が To を呼ぶこと。どちらも FunctionMap の Functions の番号。
type FunctionLink struct {
	From int
	To   int
	// Lines は、呼び出しを書いた行。From のファイルの行で、小さい順に並べる。
	Lines []int
}

// FunctionCounts は、コードの下に出す、選んだ関数とじかにつながる関数の数（FUN-06）。自分は数えない。
type FunctionCounts struct {
	// Callers は、選んだ関数を呼ぶ、テスト以外の関数の数。Tests は、呼ぶテストの関数の数。
	Callers int
	Tests   int
	// Callees は、選んだ関数が呼ぶ関数の数。呼んでいる側にもある関数も数える。
	Callees int
}

// FunctionMapOf は、selected の前後を返す。呼んでいる側は、ImpactOfFunctions と同じくたどり、limit も同じ意味にする。
// 呼ばれる側も、同じ呼び出しだけを使う。A の右に B を出すなら、B の左に A を出すためである。
func FunctionMapOf(a *Analysis, selected Function, limit int) FunctionMap {
	start := slices.Index(a.Functions, selected)
	if start < 0 {
		return FunctionMap{}
	}

	users := callersOf(a, functionsByName(a))

	numbers := make([]int, len(a.Functions))
	for i := range numbers {
		numbers[i] = i
	}

	callers := climb(numbers, users, []int{start}, limit)
	isCaller := map[int]bool{start: true}

	for _, caller := range callers {
		isCaller[caller.Target] = true
	}

	var callees []Impact[int, Call]

	for callee := range a.Functions {
		if !isCaller[callee] && isUsedBy(users[callee], start) {
			callees = append(callees, Impact[int, Call]{Target: callee, Depth: CalleeDepth})
		}
	}

	byDepth := func(x, y Impact[int, Call]) int {
		return cmp.Or(cmp.Compare(x.Depth, y.Depth), compareFunctions(a.Functions[x.Target], a.Functions[y.Target]))
	}
	slices.SortFunc(callers, byDepth)
	slices.SortFunc(callees, byDepth)

	m := FunctionMap{Functions: []MapFunction{{selected, 0, countCallers(a, start, users[start])}}}
	indexes := []int{start}

	for _, drawn := range slices.Concat(callers, callees) {
		count := countCallers(a, drawn.Target, users[drawn.Target])
		m.Functions = append(m.Functions, MapFunction{a.Functions[drawn.Target], drawn.Depth, count})
		indexes = append(indexes, drawn.Target)
	}

	m.Links = linksAmong(m.Functions, indexes, users)

	return m
}

// Counts は、選んだ関数に出入りする Links を数える。図の線と、いつも同じ数になる。
func (m FunctionMap) Counts() FunctionCounts {
	var counts FunctionCounts

	for _, link := range m.Links {
		switch {
		case link.From == link.To:
		case link.From == 0:
			counts.Callees++
		case link.To == 0 && m.Functions[link.From].IsTest():
			counts.Tests++
		case link.To == 0:
			counts.Callers++
		}
	}

	return counts
}

// LinksTo は、entry につながる Links の番号を、小さい順に返す。
// 登録する関数から、受け付ける関数か通る Middleware への呼び出しと、受け付けるリテラルの中の呼び出しにする。
// Gin の Use のように、登録する関数とは別の関数で付けた Middleware は、使う関数がリポジトリに 1 つのときだけ、そこからの呼び出しにする。
// entry は、ReachedEntries が選んだ関数に返したもの。登録する関数が図になければ、空になる。
func (m FunctionMap) LinksTo(entry Entry) []int {
	var numbers []int

	for number, link := range m.Links {
		if m.Functions[link.To].Depth != CalleeDepth && len(entry.Literals) > 0 &&
			slices.ContainsFunc(link.Lines, func(line int) bool {
				return entry.isInLiterals(Call{File: m.Functions[link.From].File, Line: line})
			}) {
			numbers = append(numbers, number)
		}
	}

	for i, name := range append([]string{entry.Handler}, entry.Middleware...) {
		if slices.ContainsFunc(entry.Literals, func(l Literal) bool { return l.Function == name }) {
			continue
		}

		registered, elsewhere := m.linksToNamed(name, entry)
		if len(registered) > 0 {
			numbers = append(numbers, registered...)
		} else if i > 0 && len(elsewhere) == 1 && m.Functions[m.Links[elsewhere[0]].To].Callers == 1 {
			numbers = append(numbers, elsewhere...)
		}
	}

	slices.Sort(numbers)

	return slices.Compact(numbers)
}

// linksToNamed は、name を呼ぶ Links の番号を、entry を登録する関数からのものと、ほかのテスト以外の関数からのものに分ける。
func (m FunctionMap) linksToNamed(name string, entry Entry) ([]int, []int) {
	var registered, elsewhere []int

	for number, link := range m.Links {
		from, to := &m.Functions[link.From], &m.Functions[link.To]

		switch {
		case to.Depth == CalleeDepth || to.FullName != name:
		case from.File == entry.File && from.StartLine <= entry.Line && entry.Line <= from.EndLine:
			registered = append(registered, number)
		case !from.IsTest():
			elsewhere = append(elsewhere, number)
		}
	}

	return registered, elsewhere
}

// FindFunction は、file の fullName の関数のうち、line から始まるものを返す。
// 解析し直して行がずれていることがあるので、その行になければ、初めのものを返す。
func FindFunction(a *Analysis, file, fullName string, line int) (Function, bool) {
	var found []Function

	for _, fn := range a.Functions {
		if fn.File == file && fn.FullName == fullName {
			if fn.StartLine == line {
				return fn, true
			}

			found = append(found, fn)
		}
	}

	if len(found) == 0 {
		return Function{}, false
	}

	return slices.MinFunc(found, compareFunctions), true
}

// MostCalledFunction は、テスト以外のほかの関数のうち、最も多くの関数から呼ばれている関数を返す（MAP-14）。
// 同じ数なら、ファイル、行の順で先のものにする。
// file が空でなければ、そのファイルの関数から選び、どれも呼ばれていなければ、初めの関数を返す。
func MostCalledFunction(a *Analysis, file string) (Function, bool) {
	users := callersOf(a, functionsByName(a))
	best, most := -1, 0

	for i, fn := range a.Functions {
		if file != "" && fn.File != file {
			continue
		}

		count := countCallers(a, i, users[i])
		if file == "" && count == 0 {
			continue
		}

		if best < 0 || count > most || count == most && comparePlaces(fn, a.Functions[best]) < 0 {
			best, most = i, count
		}
	}

	if best < 0 {
		return Function{}, false
	}

	return a.Functions[best], true
}

// countCallers は、users のうち、index の関数そのものとテストを除いた関数の数を返す。
func countCallers(a *Analysis, index int, users []user[Call]) int {
	callers := map[int]bool{}

	for _, u := range users {
		if u.index != index && !a.Functions[u.index].IsTest() {
			callers[u.index] = true
		}
	}

	return len(callers)
}

// ShortName は、箱に出す名前。メソッドは、OrderHandler.Create のように、ポインターと型パラメーターを除いた型の名前を付ける。
func (f Function) ShortName() string {
	if f.Receiver == "" {
		return f.Name
	}

	receiver, _, _ := strings.Cut(strings.TrimPrefix(f.Receiver, "*"), "[")

	return receiver + "." + f.Name
}

// linksAmong は、functions の中の、図に描く呼び出しを返す。indexes は、functions の、解析結果の中での番号。
func linksAmong(functions []MapFunction, indexes []int, users map[int][]user[Call]) []FunctionLink {
	numberOf := map[int]int{}
	for number, index := range indexes {
		numberOf[index] = number
	}

	lines := map[[2]int][]int{}

	for to, index := range indexes {
		for _, u := range users[index] {
			from, ok := numberOf[u.index]
			if ok && (from == 0 || functions[from].Depth != CalleeDepth && functions[to].Depth != CalleeDepth) {
				lines[[2]int{from, to}] = append(lines[[2]int{from, to}], u.link.Line)
			}
		}
	}

	links := make([]FunctionLink, 0, len(lines))

	for ends, written := range lines {
		slices.Sort(written)

		links = append(links, FunctionLink{ends[0], ends[1], slices.Compact(written)})
	}

	slices.SortFunc(links, func(x, y FunctionLink) int {
		return cmp.Or(cmp.Compare(x.From, y.From), cmp.Compare(x.To, y.To))
	})

	return links
}

func functionsByName(a *Analysis) map[string][]int {
	byName := map[string][]int{}
	for i, fn := range a.Functions {
		byName[fn.FullName] = append(byName[fn.FullName], i)
	}

	return byName
}

func isUsedBy(users []user[Call], index int) bool {
	return slices.ContainsFunc(users, func(u user[Call]) bool { return u.index == index })
}

func compareFunctions(x, y Function) int {
	return cmp.Or(cmp.Compare(x.FullName, y.FullName), comparePlaces(x, y))
}

func comparePlaces(x, y Function) int {
	return cmp.Or(
		cmp.Compare(x.File, y.File),
		cmp.Compare(x.StartLine, y.StartLine),
		cmp.Compare(x.FullName, y.FullName),
	)
}
