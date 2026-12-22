package domain

import (
	"cmp"
	"fmt"
	"math/bits"
	"slices"
	"strings"
)

// manyThreshold 以上なら、多くの所から使われる、多くの関数を呼ぶとする（TUR-01、TUR-02）。
const manyThreshold = 3

// TourFile は、読む順番の 1 件（TUR-01、TUR-02）。
type TourFile struct {
	Path string
	// Reason は、読む理由。ファイルのコメントと定型文だけで作る。
	Reason string
}

// Tour は、初めて読む人がファイルを読む順番を返す（TUR-01、TUR-02、TUR-03）。
//
// 呼ばれる関数のファイルが最も多い入口を 1 つ選び、その入口を登録するファイルを先頭に置く。
// 続けて、その入口から呼ばれる関数のファイルと、それと同じパッケージで manyThreshold 以上のファイルから使われるファイルを、
// パッケージは呼ばれる順に、パッケージの中は使われる数の多い順、呼ばれる順、パスの順に並べる。
// 入口がないか、入口から呼ばれる関数がリポジトリにないときは、テスト以外のファイルを、使われる数の多い順、パスの順に並べ、
// 先頭が 1 つ以上のファイルから使われていれば、それを先頭に置く。
// 先頭のほかは、コメントのあるファイルだけを残す。残るものがなければ、コメントのないファイルも残す。
func Tour(a *Analysis) []TourFile {
	t := newTour(a)

	var order []TourFile

	var flow []string

	if entry, files := t.widestEntry(); len(files) > 0 {
		entries := 0

		for _, e := range a.Entries {
			if e.File == entry.File {
				entries++
			}
		}

		order = append(order, TourFile{Path: entry.File, Reason: fmt.Sprintf("入口を%dつ登録しています", entries)})
		flow = t.byPackage(files, entry.File)
	} else if flow = t.byUsers(); len(flow) > 0 && t.users[flow[0]] > 0 {
		order = append(order, TourFile{Path: flow[0], Reason: t.reason(flow[0])})
		flow = flow[1:]
	}

	commented := slices.DeleteFunc(slices.Clone(flow), func(path string) bool { return t.comment[path] == "" })
	if len(commented) > 0 {
		flow = commented
	}

	for _, path := range flow {
		order = append(order, TourFile{Path: path, Reason: t.reason(path)})
	}

	return order
}

type tour struct {
	a       *Analysis
	files   []FileSize
	users   map[string]int
	defs    map[string][]Function
	comment map[string]string
	callees map[string]int
}

func newTour(a *Analysis) *tour {
	t := &tour{
		a:     a,
		files: slices.DeleteFunc(FileSizesOf(a), func(size FileSize) bool { return isTestFile(size.File.Path) }),
		users: map[string]int{}, defs: map[string][]Function{}, comment: map[string]string{}, callees: map[string]int{},
	}

	for _, size := range t.files {
		t.users[size.File.Path] = size.Users
	}

	type declaration struct {
		file    string
		line    int
		comment string
	}

	var declarations []declaration

	for _, typ := range a.Types {
		declarations = append(declarations, declaration{typ.File, typ.Line, typ.Comment})
	}

	for _, fn := range a.Functions {
		t.defs[fn.FullName] = append(t.defs[fn.FullName], fn)
		declarations = append(declarations, declaration{fn.File, fn.StartLine, fn.Comment})
	}

	slices.SortFunc(declarations, func(x, y declaration) int {
		return cmp.Or(cmp.Compare(x.file, y.file), cmp.Compare(x.line, y.line), cmp.Compare(x.comment, y.comment))
	})

	for _, d := range declarations {
		if line, _, _ := strings.Cut(strings.TrimSpace(d.comment), "\n"); line != "" && t.comment[d.file] == "" {
			t.comment[d.file] = strings.TrimSpace(line)
		}
	}

	called := map[string]map[string]bool{}

	for _, call := range a.Calls {
		isCalled := call.Kind == CallDirect || call.Kind == CallInterface
		if !isCalled || isTestFile(call.File) || isTestFile(t.fileOf(call.Callee, call.File, call.Line)) {
			continue
		}

		if called[call.File] == nil {
			called[call.File] = map[string]bool{}
		}

		called[call.File][call.Callee] = true
	}

	for file, callees := range called {
		t.callees[file] = len(callees)
	}

	return t
}

// fileOf は、name の関数を書いたファイルを返す。init のように同じ名前の関数が複数あれば、file の line を含むものにする。
// 入口の Handler と Middleware の行は登録の行なので、init の中のリテラルで登録していれば、その init が見つかる。
func (t *tour) fileOf(name, file string, line int) string {
	defs := t.defs[name]
	if len(defs) == 1 {
		return defs[0].File
	}

	for _, fn := range defs {
		if fn.contains(Call{File: file, Line: line}) {
			return fn.File
		}
	}

	return ""
}

// widestEntry は、呼ばれる関数のファイルが最も多い入口と、そのファイルを呼ばれる順に返す。同じ数なら compareEntries の順で先のものにする。
func (t *tour) widestEntry() (Entry, []string) {
	entries := slices.Clone(t.a.Entries)
	slices.SortStableFunc(entries, func(x, y Entry) int {
		return cmp.Or(
			compareEntries(x, y),
			cmp.Compare(x.Handler, y.Handler),
			slices.Compare(x.Middleware, y.Middleware),
		)
	})

	r := t.newReach()

	var widest Entry

	most := 0

	for _, entry := range entries {
		if n := r.count(entry); n > most {
			widest, most = entry, n
		}
	}

	if most == 0 {
		return Entry{}, nil
	}

	var files []string

	seen := map[string]bool{}

	for _, step := range EntrySteps(t.a, widest) {
		if file := t.fileOf(step.Function, step.File, step.Line); r.has(file) && !seen[file] {
			seen[file] = true
			files = append(files, file)
		}
	}

	return widest, files
}

// reach は、入口から呼ばれる関数のファイルを数える。入口ごとに EntrySteps でたどると、入口の数だけ呼び出しをたどり直すので、
// 呼び出しの強連結成分ごとに、そこから呼ばれる関数のファイルを 1 度だけ求めて覚えておく。
// Literals のある Handler か Middleware を、ほかの関数が名前で呼ぶときだけ、リテラルの外の呼び出しも数えるので、EntrySteps と数が違うことがある。
type reach struct {
	t         *tour
	bit       map[string]int
	calls     map[string][]Call
	component map[string]int
	members   map[int][]string
	next      map[int][]int
	files     map[int]fileSet
}

func (t *tour) newReach() *reach {
	r := &reach{
		t: t, bit: map[string]int{}, calls: map[string][]Call{},
		members: map[int][]string{}, next: map[int][]int{}, files: map[int]fileSet{},
	}

	for i, size := range t.files {
		r.bit[size.File.Path] = i
	}

	graph := nameGraph{}

	for _, call := range t.a.Calls {
		if call.Kind == CallFuncValue || isTestFile(t.fileOf(call.Callee, call.File, call.Line)) {
			continue
		}

		r.calls[call.Caller] = append(r.calls[call.Caller], call)
		graph[call.Caller] = append(graph[call.Caller], call.Callee)
	}

	r.component = graph.components()

	for name, c := range r.component {
		r.members[c] = append(r.members[c], name)
	}

	for from, callees := range graph {
		for _, to := range callees {
			if r.component[from] != r.component[to] {
				r.next[r.component[from]] = append(r.next[r.component[from]], r.component[to])
			}
		}
	}

	return r
}

func (r *reach) has(file string) bool {
	_, ok := r.bit[file]

	return ok
}

func (r *reach) count(entry Entry) int {
	chain := slices.Clone(entry.Middleware)
	if entry.Handler != "" {
		chain = append(chain, entry.Handler)
	}

	files := r.newFileSet()

	for _, name := range chain {
		files.add(r.bit, r.t.fileOf(name, entry.File, entry.Line))

		for _, call := range r.calls[name] {
			if slices.Contains(chain, call.Callee) || entry.isOutsideLiterals(name, call) {
				continue
			}

			files.union(r.filesOf(r.component[call.Callee]))
		}
	}

	return files.len()
}

// filesOf は、強連結成分 c の関数と、そこから呼ばれる関数のファイルを返す。
func (r *reach) filesOf(c int) fileSet {
	if files, ok := r.files[c]; ok {
		return files
	}

	files := r.newFileSet()

	for _, name := range r.members[c] {
		files.add(r.bit, r.t.fileOf(name, "", 0))
	}

	for _, next := range r.next[c] {
		files.union(r.filesOf(next))
	}

	r.files[c] = files

	return files
}

func (r *reach) newFileSet() fileSet {
	return make(fileSet, (len(r.bit)+bits.UintSize-1)/bits.UintSize)
}

// fileSet は、ファイルの集まり。i 番目のファイルを、i 番目のビットで表す。
type fileSet []uint

func (s fileSet) add(bit map[string]int, path string) {
	if i, ok := bit[path]; ok {
		s[i/bits.UintSize] |= 1 << (i % bits.UintSize)
	}
}

func (s fileSet) union(other fileSet) {
	for i, word := range other {
		s[i] |= word
	}
}

func (s fileSet) len() int {
	n := 0
	for _, word := range s {
		n += bits.OnesCount(word)
	}

	return n
}

// byPackage は、called と、同じパッケージで多くのファイルから使われるファイルを、start を除いて並べる。
func (t *tour) byPackage(called []string, start string) []string {
	calledAt := map[string]int{}
	for i, file := range called {
		calledAt[file] = i
	}

	at := func(path string) int {
		if i, ok := calledAt[path]; ok {
			return i
		}

		return len(called)
	}

	filesOf := map[string][]string{}

	for _, size := range t.files {
		path := size.File.Path
		if _, ok := calledAt[path]; path != start && (ok || size.Users >= manyThreshold) {
			filesOf[size.File.Package] = append(filesOf[size.File.Package], path)
		}
	}

	packageOf := map[string]string{}
	for _, size := range t.files {
		packageOf[size.File.Path] = size.File.Package
	}

	var flow []string

	for _, file := range called {
		files, ok := filesOf[packageOf[file]]
		if !ok {
			continue
		}

		delete(filesOf, packageOf[file])
		slices.SortFunc(files, func(x, y string) int {
			return cmp.Or(cmp.Compare(t.users[y], t.users[x]), cmp.Compare(at(x), at(y)), cmp.Compare(x, y))
		})

		flow = append(flow, files...)
	}

	return flow
}

func (t *tour) byUsers() []string {
	files := slices.Clone(t.files)
	slices.SortStableFunc(files, func(x, y FileSize) int { return cmp.Compare(y.Users, x.Users) })

	var paths []string
	for _, size := range files {
		paths = append(paths, size.File.Path)
	}

	return paths
}

// reason は、ファイルの最初のコメントの 1 行目に、多くの関数を呼ぶことと、多くのファイルから使われることを続ける。
// コメントがなければ、使われる数を書く。
func (t *tour) reason(path string) string {
	var facts []string

	if n := t.callees[path]; n >= manyThreshold {
		facts = append(facts, fmt.Sprintf("%dつの関数を呼びます", n))
	}

	n := t.users[path]

	switch {
	case n >= manyThreshold || t.comment[path] == "" && n > 0:
		facts = append(facts, fmt.Sprintf("%dファイルが使っています", n))
	case t.comment[path] == "":
		facts = append(facts, "ほかのファイルからは使われていません")
	}

	comment := t.comment[path]

	switch {
	case comment == "" || len(facts) == 0 || strings.HasSuffix(comment, "。"):
	case strings.ContainsAny(comment[len(comment)-1:], ".!?"):
		comment += " "
	default:
		comment += "。"
	}

	return comment + strings.Join(facts, "。")
}
