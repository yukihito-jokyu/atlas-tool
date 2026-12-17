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
func FolderCycles(a *Analysis) [][]string {
	var cycles [][]string

	graph := newFolderGraph(a)
	for from, next := range graph {
		for to := range next {
			if way := graph.shortest(to, from); way != nil {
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
		if !ok || from == to || strings.HasSuffix(imp.File, "_test.go") {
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

func (g folderGraph) shortest(from, to string) []string {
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
			if _, ok := previous[next]; !ok {
				previous[next] = queue[0]
				queue = append(queue, next)
			}
		}
	}

	return nil
}

func closed(way []string) []string {
	first := slices.Index(way, slices.Min(way))

	return slices.Concat(way[first:], way[:first+1])
}
