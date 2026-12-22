package domain

import (
	"cmp"
	"fmt"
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
		file := call.File
		isCalled := call.Kind == CallDirect || call.Kind == CallInterface
		if !isCalled || isTestFile(file) || isTestFile(t.fileOf(call.Callee, call.File, call.Line)) {
			continue
		}

		if called[file] == nil {
			called[file] = map[string]bool{}
		}

		called[file][call.Callee] = true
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

	var widest Entry

	var widestFiles []string

	for _, entry := range entries {
		var files []string

		for _, step := range EntrySteps(t.a, entry) {
			if file := t.fileOf(step.Function, step.File, step.Line); file != "" && !isTestFile(file) && !slices.Contains(files, file) {
				files = append(files, file)
			}
		}

		if len(files) > len(widestFiles) {
			widest, widestFiles = entry, files
		}
	}

	return widest, widestFiles
}

// byPackage は、called と、同じパッケージで多くのファイルから使われるファイルを、start を除いて並べる。
func (t *tour) byPackage(called []string, start string) []string {
	packageOf := map[string]string{}
	for _, size := range t.files {
		packageOf[size.File.Path] = size.File.Package
	}

	var packages []string

	for _, file := range called {
		if !slices.Contains(packages, packageOf[file]) {
			packages = append(packages, packageOf[file])
		}
	}

	var flow []string

	for _, pkg := range packages {
		var files []string

		for _, size := range t.files {
			path := size.File.Path
			if size.File.Package == pkg && path != start &&
				(slices.Contains(called, path) || size.Users >= manyThreshold) {
				files = append(files, path)
			}
		}

		calledAt := func(path string) int {
			if i := slices.Index(called, path); i >= 0 {
				return i
			}

			return len(called)
		}

		slices.SortFunc(files, func(x, y string) int {
			return cmp.Or(cmp.Compare(t.users[y], t.users[x]), cmp.Compare(calledAt(x), calledAt(y)), cmp.Compare(x, y))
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
