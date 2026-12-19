package domain

import (
	"cmp"
	"slices"
)

// Totals は、リポジトリの全体の数（DIR-03）。
type Totals struct {
	Packages int
	// Files は、テストのファイルも含めた数。
	Files int
	// Functions は、テスト以外の関数とメソッドの数。
	Functions int
}

// TotalsOf は、a の全体の数を返す。図の箱に出す PackageMapOf の数を足したものと同じにする。
func TotalsOf(a *Analysis) Totals {
	sizes := PackageMapOf(a).Packages

	totals := Totals{Packages: len(sizes)}
	for _, size := range sizes {
		totals.Files += size.Files
		totals.Functions += size.Functions
	}

	return totals
}

// WidePackage は、直すと影響が広いパッケージ（DIR-04）。
type WidePackage struct {
	Package Package
	// Impacts は、ImpactOfPackages で、Package から段の上限なくたどったもの。数が、届くパッケージの数になる。
	Impacts []Impact[Package, Import]
}

// WidePackagesOf は、届くパッケージの数が多い順に、limit 件までを返す。limit が 0 なら、すべて返す。
// 数が同じなら Path の順にし、どこにも届かないパッケージは入れない。
//
// 数えるのはパッケージごとに 1 回たどる幅優先の探索で、時間は、パッケージの数と、パッケージの組ごとにまとめた import の数の積に比例する。
func WidePackagesOf(a *Analysis, limit int) []WidePackage {
	_, users := packageUsers(a)

	importers := make([][]int, len(a.Packages))

	for used, list := range users {
		for _, u := range list {
			importers[used] = append(importers[used], u.index)
		}

		slices.Sort(importers[used])

		importers[used] = slices.Compact(importers[used])
	}

	reach := make([]int, len(a.Packages))
	seen := make([]int, len(a.Packages))

	for start := range a.Packages {
		reach[start] = count(importers, start, seen)
	}

	order := make([]int, 0, len(a.Packages))

	for i := range a.Packages {
		if reach[i] > 0 {
			order = append(order, i)
		}
	}

	slices.SortFunc(order, func(x, y int) int {
		return cmp.Or(cmp.Compare(reach[y], reach[x]), cmp.Compare(a.Packages[x].Path, a.Packages[y].Path))
	})

	if limit > 0 && len(order) > limit {
		order = order[:limit]
	}

	wide := make([]WidePackage, len(order))
	for i, at := range order {
		wide[i] = WidePackage{Package: a.Packages[at], Impacts: climbPackages(a, users, []int{at}, 0)}
	}

	return wide
}

// count は、start から importers をたどって届くパッケージの数を返す。seen には、たどったパッケージに start+1 を書く。
func count(importers [][]int, start int, seen []int) int {
	mark := start + 1
	seen[start] = mark
	reached := 0

	for queue := []int{start}; len(queue) > 0; queue = queue[1:] {
		for _, next := range importers[queue[0]] {
			if seen[next] == mark {
				continue
			}

			seen[next] = mark
			reached++

			queue = append(queue, next)
		}
	}

	return reached
}
