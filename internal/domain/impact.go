package domain

import (
	"cmp"
	"maps"
	"slices"
)

// Impact は、選んだものを直すと影響を受けるもの。
type Impact[T, L any] struct {
	Target T
	// Depth は、段。1 なら直接に、2 以上なら間接に影響を受ける。
	Depth int
	// Links は、Target から 1 つ手前の段へのつながりのすべて。
	Links []L
}

// FileImpact は、選んだファイルを直すと影響を受けるファイル。
type FileImpact struct {
	File File
	// Depth は、Functions の段のうち、いちばん小さいもの。
	Depth     int
	Functions []Impact[Function, Call]
	// Links は、Functions が 1 つ手前の段で呼ぶ関数のあるファイルの Path。自分のファイルは除き、Path の順に並べる。
	// ファイルの段は関数の段のいちばん小さいものなので、段が同じか大きいファイルも入ることがある。
	Links []string
}

type user[L any] struct {
	index int
	link  L
}

// ImpactOfFunctions は、from の関数を呼んでいる側へたどり、影響を受ける関数を返す。
//
// limit は、たどる段の上限で、0 ならすべてたどる。段は、最も近い from の関数から数える。from の関数は、結果に入れない。
// CallFuncValue はたどらない。
// テストの関数からは、テストの関数にだけ進む。
// 並びは、段、FullName、File、行の順にする。
func ImpactOfFunctions(a *Analysis, from []Function, limit int) []Impact[Function, Call] {
	byName := map[string][]int{}
	for i, fn := range a.Functions {
		byName[fn.FullName] = append(byName[fn.FullName], i)
	}

	var starts []int

	for _, fn := range from {
		for _, i := range byName[fn.FullName] {
			if a.Functions[i] == fn {
				starts = append(starts, i)
			}
		}
	}

	impacts := climb(a.Functions, callersOf(a, byName), starts, limit)
	for _, impact := range impacts {
		slices.SortStableFunc(impact.Links, func(x, y Call) int {
			return cmp.Or(cmp.Compare(x.Line, y.Line), cmp.Compare(x.Order, y.Order), cmp.Compare(x.Callee, y.Callee))
		})
	}

	slices.SortStableFunc(impacts, func(x, y Impact[Function, Call]) int {
		return cmp.Or(
			cmp.Compare(x.Depth, y.Depth),
			cmp.Compare(x.Target.FullName, y.Target.FullName),
			cmp.Compare(x.Target.File, y.Target.File),
			cmp.Compare(x.Target.StartLine, y.Target.StartLine),
		)
	})

	return impacts
}

// ImpactOfFiles は、Path が paths にあるファイルの関数から ImpactOfFunctions と同じようにたどり、ファイルごとにまとめて返す。型や定数だけを使うファイルは、入らない。
// 並びは、段、Path の順にする。
func ImpactOfFiles(a *Analysis, paths []string, limit int) []FileImpact {
	var from []Function

	for _, fn := range a.Functions {
		if slices.Contains(paths, fn.File) {
			from = append(from, fn)
		}
	}

	functions := ImpactOfFunctions(a, from, limit)
	filesAt := filesOfSteps(from, functions)

	byFile := map[string][]Impact[Function, Call]{}
	for _, impact := range functions {
		byFile[impact.Target.File] = append(byFile[impact.Target.File], impact)
	}

	var impacts []FileImpact

	for _, file := range a.Files {
		if found := byFile[file.Path]; found != nil {
			impacts = append(impacts, FileImpact{file, found[0].Depth, found, linkedFiles(file.Path, found, filesAt)})
		}
	}

	slices.SortFunc(impacts, func(x, y FileImpact) int {
		return cmp.Or(cmp.Compare(x.Depth, y.Depth), cmp.Compare(x.File.Path, y.File.Path))
	})

	return impacts
}

// ImpactOfPackages は、Path が paths にあるパッケージを import している側へたどり、影響を受けるパッケージを返す。
// limit と段の意味は、ImpactOfFunctions と同じ。テストのファイルの import はたどらない。並びは、段、Path の順にする。
func ImpactOfPackages(a *Analysis, paths []string, limit int) []Impact[Package, Import] {
	byPath, users := packageUsers(a)

	var starts []int

	for _, path := range paths {
		if i, ok := byPath[path]; ok {
			starts = append(starts, i)
		}
	}

	return climbPackages(a, users, starts, limit)
}

// filesOfSteps は、from の関数を段 0 として、段と名前ごとに、その関数のあるファイルを返す。
// init は同じ名前でいくつも書けるので、名前だけでは呼ばれる関数が 1 つに決まらない。
func filesOfSteps(from []Function, impacts []Impact[Function, Call]) map[int]map[string][]string {
	files := map[int]map[string][]string{0: {}}

	for _, fn := range from {
		files[0][fn.FullName] = append(files[0][fn.FullName], fn.File)
	}

	for _, impact := range impacts {
		if files[impact.Depth] == nil {
			files[impact.Depth] = map[string][]string{}
		}

		name := impact.Target.FullName
		files[impact.Depth][name] = append(files[impact.Depth][name], impact.Target.File)
	}

	return files
}

// linkedFiles は、path の functions が 1 つ手前の段で呼ぶ関数のあるファイルを、path を除いて Path の順に返す。
func linkedFiles(path string, functions []Impact[Function, Call], filesAt map[int]map[string][]string) []string {
	var links []string

	for _, impact := range functions {
		for _, call := range impact.Links {
			links = append(links, filesAt[impact.Depth-1][call.Callee]...)
		}
	}

	slices.Sort(links)

	return slices.DeleteFunc(slices.Compact(links), func(link string) bool { return link == path })
}

// packageUsers は、Path ごとの a.Packages の番号と、パッケージの番号ごとに、それを import するテスト以外のファイルの import を返す。
func packageUsers(a *Analysis) (map[string]int, map[int][]user[Import]) {
	byPath := map[string]int{}
	for i, pkg := range a.Packages {
		byPath[pkg.Path] = i
	}

	byFile := map[string]int{}
	for _, file := range a.Files {
		byFile[file.Path] = byPath[file.Package]
	}

	users := map[int][]user[Import]{}

	for _, imp := range a.Imports {
		if used, ok := byPath[imp.Package]; ok && !isTestFile(imp.File) {
			users[used] = append(users[used], user[Import]{byFile[imp.File], imp})
		}
	}

	return byPath, users
}

func climbPackages(a *Analysis, users map[int][]user[Import], starts []int, limit int) []Impact[Package, Import] {
	impacts := climb(a.Packages, users, starts, limit)
	for _, impact := range impacts {
		slices.SortStableFunc(impact.Links, func(x, y Import) int {
			return cmp.Or(cmp.Compare(x.File, y.File), cmp.Compare(x.Line, y.Line))
		})
	}

	slices.SortFunc(impacts, func(x, y Impact[Package, Import]) int {
		return cmp.Or(cmp.Compare(x.Depth, y.Depth), cmp.Compare(x.Target.Path, y.Target.Path))
	})

	return impacts
}

func callersOf(a *Analysis, byName map[string][]int) map[int][]user[Call] {
	users := map[int][]user[Call]{}

	for _, call := range a.Calls {
		for _, callee := range byName[call.Callee] {
			if !isFollowed(call, a.Functions[callee]) {
				continue
			}

			for _, caller := range byName[call.Caller] {
				if a.Functions[caller].contains(call) {
					users[callee] = append(users[callee], user[Call]{caller, call})
				}
			}
		}
	}

	return users
}

func isFollowed(call Call, callee Function) bool {
	return call.Kind != CallFuncValue && (isTestFile(call.File) || !callee.IsTest())
}

func climb[T, L any](targets []T, users map[int][]user[L], starts []int, limit int) []Impact[T, L] {
	found := map[int]*Impact[T, L]{}

	for _, start := range starts {
		found[start] = &Impact[T, L]{}
	}

	for queue := slices.Sorted(maps.Keys(found)); len(queue) > 0; queue = queue[1:] {
		depth := found[queue[0]].Depth + 1
		if limit > 0 && depth > limit {
			break
		}

		for _, u := range users[queue[0]] {
			if found[u.index] == nil {
				found[u.index] = &Impact[T, L]{Target: targets[u.index], Depth: depth}
				queue = append(queue, u.index)
			}

			if impact := found[u.index]; impact.Depth == depth {
				impact.Links = append(impact.Links, u.link)
			}
		}
	}

	for _, start := range starts {
		delete(found, start)
	}

	var impacts []Impact[T, L]
	for _, i := range slices.Sorted(maps.Keys(found)) {
		impacts = append(impacts, *found[i])
	}

	return impacts
}

func (f Function) contains(call Call) bool {
	return f.File == call.File && f.StartLine <= call.Line && call.Line <= f.EndLine
}
