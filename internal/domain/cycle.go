package domain

import (
	"maps"
	"path"
	"slices"
	"strings"
)

type folderGraph map[string]map[string]bool

// FolderCycles は、フォルダを上の階層でまとめたときに循環する import の経路を返す。
//
// 同じフォルダの直下にある子のフォルダを、中を全部まとめて 1 つと数え、その間の import をたどる。
// 子のフォルダと並んでパッケージもあるときは、そのパッケージを、入っているフォルダのパスで表して 1 つと数える。
// テストのファイルの import はたどらない。
//
// 循環に入る import ごとに、それを通る最も短い経路を選び、同じ循環は 1 回だけ返す。
// 経路は、パスが文字の順で最初のものから始まり、そこに戻るまでを並べる。
//
// 経路を探すのは、強連結成分の中の import だけにする。循環のないフォルダでは探さずに済み、時間がフォルダと import の数に比例する。
func FolderCycles(a *Analysis) [][]string {
	var cycles [][]string

	graph := newFolderGraph(a)
	component := graph.components()

	for from, next := range graph {
		for to := range next {
			if component[from] != component[to] {
				continue
			}

			if way := graph.shortest(to, from, component); way != nil {
				cycles = append(cycles, closed(way))
			}
		}
	}

	slices.SortFunc(cycles, slices.Compare)

	return slices.CompactFunc(cycles, slices.Equal)
}

func newFolderGraph(a *Analysis) folderGraph {
	dirs := map[string]string{}
	for _, pkg := range a.Packages {
		dirs[pkg.Path] = pkg.Dir
	}

	graph := folderGraph{}

	for _, imp := range a.Imports {
		from := path.Dir(imp.File)

		to, ok := dirs[imp.Package]
		if !ok || from == to || isTestFile(imp.File) {
			continue
		}

		from, to = siblings(from, to)

		if graph[from] == nil {
			graph[from] = map[string]bool{}
		}

		graph[from][to] = true
	}

	return graph
}

func siblings(from, to string) (string, string) {
	x, y := names(from), names(to)

	depth := 0
	for depth < min(len(x), len(y)) && x[depth] == y[depth] {
		depth++
	}

	return folder(x, depth+1), folder(y, depth+1)
}

func names(dir string) []string {
	if dir == "." {
		return nil
	}

	return strings.Split(dir, "/")
}

func folder(names []string, depth int) string {
	return path.Clean(path.Join(names[:min(depth, len(names))]...))
}

func (g folderGraph) shortest(from, to string, component map[string]int) []string {
	previous := map[string]string{from: ""}

	for queue := []string{from}; len(queue) > 0; queue = queue[1:] {
		if queue[0] == to {
			var way []string
			for at := to; at != ""; at = previous[at] {
				way = append(way, at)
			}

			slices.Reverse(way)

			return way
		}

		for _, next := range slices.Sorted(maps.Keys(g[queue[0]])) {
			if _, ok := previous[next]; !ok && component[next] == component[from] {
				previous[next] = queue[0]
				queue = append(queue, next)
			}
		}
	}

	return nil
}

// components は、Tarjan の方法で、フォルダごとに強連結成分の番号を返す。
func (g folderGraph) components() map[string]int {
	t := tarjan{
		graph:     g,
		order:     map[string]int{},
		low:       map[string]int{},
		stacked:   map[string]bool{},
		component: map[string]int{},
	}

	for at := range g {
		if _, ok := t.order[at]; !ok {
			t.visit(at)
		}
	}

	return t.component
}

type tarjan struct {
	graph     folderGraph
	order     map[string]int
	low       map[string]int
	stacked   map[string]bool
	stack     []string
	component map[string]int
}

func (t *tarjan) visit(at string) {
	t.order[at] = len(t.order)
	t.low[at] = t.order[at]
	t.stack = append(t.stack, at)
	t.stacked[at] = true

	for next := range t.graph[at] {
		if _, ok := t.order[next]; !ok {
			t.visit(next)
		}

		if t.stacked[next] {
			t.low[at] = min(t.low[at], t.low[next])
		}
	}

	if t.low[at] != t.order[at] {
		return
	}

	for {
		top := t.stack[len(t.stack)-1]
		t.stack = t.stack[:len(t.stack)-1]
		t.stacked[top] = false
		t.component[top] = t.order[at]

		if top == at {
			return
		}
	}
}

func closed(way []string) []string {
	first := slices.Index(way, slices.Min(way))

	return slices.Concat(way[first:], way[:first+1])
}
