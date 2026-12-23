package domain

import "slices"

// TourOrder は、利用者が変えた読む順番（TUR-05、TUR-06）。
type TourOrder struct {
	// Files は、残したファイルのパス。読む順に並べる。
	Files []string
	// Removed は、外したファイルのパス。解析し直して増えたファイルと見分けるために持つ。
	Removed []string
}

// NewTourOrder は、tour のうち files をこの順に読み、removed を外すとした TourOrder を返す。
// どちらにもないファイルは、外さずに、Arrange が後ろに足す。removed のうち tour にないファイル（解析し直して消えたもの）は持たない。
// files が空か、tour にないパスか、同じパスを 2 度含むか、removed に files と同じパスか同じパスを 2 度含めば、false を返す。
func NewTourOrder(tour []TourFile, files, removed []string) (TourOrder, bool) {
	if len(files) == 0 {
		return TourOrder{}, false
	}

	inTour := func(path string) bool {
		return slices.ContainsFunc(tour, func(f TourFile) bool { return f.Path == path })
	}
	seen := make(map[string]bool, len(files)+len(removed))

	for _, path := range files {
		if seen[path] || !inTour(path) {
			return TourOrder{}, false
		}

		seen[path] = true
	}

	order := TourOrder{Files: slices.Clone(files)}

	for _, path := range removed {
		if seen[path] {
			return TourOrder{}, false
		}

		seen[path] = true

		if inTour(path) {
			order.Removed = append(order.Removed, path)
		}
	}

	return order, true
}

// Arrange は、tour を order の順に並べ替え、外したファイルを除く。
// order にないファイル（解析し直して増えたもの）は、tour の順のまま後ろに置き、tour にないファイルは捨てる。
// 残したファイルがどれも tour になければ、tour を返す。
func Arrange(tour []TourFile, order TourOrder) []TourFile {
	byPath := make(map[string]TourFile, len(tour))
	for _, f := range tour {
		byPath[f.Path] = f
	}

	arranged := make([]TourFile, 0, len(tour))
	placed := make(map[string]bool, len(tour))

	for _, path := range order.Files {
		if f, ok := byPath[path]; ok && !placed[path] {
			arranged = append(arranged, f)
			placed[path] = true
		}
	}

	// 残したファイルがどれも解析し直して消えたときは、増えたファイルだけにせず、tour のままにする
	if len(arranged) == 0 {
		return tour
	}

	for _, path := range order.Removed {
		placed[path] = true
	}

	for _, f := range tour {
		if !placed[f.Path] {
			arranged = append(arranged, f)
		}
	}

	return arranged
}
