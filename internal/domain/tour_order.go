package domain

import "slices"

// TourOrder は、利用者が変えた読む順番（TUR-05、TUR-06）。
type TourOrder struct {
	// Files は、残したファイルのパス。読む順に並べる。
	Files []string
	// Removed は、外したファイルのパス。解析し直して増えたファイルと見分けるために持つ。
	Removed []string
}

// NewTourOrder は、tour のうち files を残し、この順に読むとした TourOrder を返す。
// files が空か、tour にないパスか、同じパスを 2 度含めば、false を返す。
func NewTourOrder(tour []TourFile, files []string) (TourOrder, bool) {
	if len(files) == 0 {
		return TourOrder{}, false
	}

	kept := make(map[string]bool, len(files))
	for _, path := range files {
		if kept[path] || !slices.ContainsFunc(tour, func(f TourFile) bool { return f.Path == path }) {
			return TourOrder{}, false
		}

		kept[path] = true
	}

	order := TourOrder{Files: slices.Clone(files)}

	for _, f := range tour {
		if !kept[f.Path] {
			order.Removed = append(order.Removed, f.Path)
		}
	}

	return order, true
}

// Arrange は、tour を order の順に並べ替え、外したファイルを除く。
// order にないファイル（解析し直して増えたもの）は、tour の順のまま後ろに置き、tour にないファイルは捨てる。
// 残るファイルがなければ、tour を返す。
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

	for _, path := range order.Removed {
		placed[path] = true
	}

	for _, f := range tour {
		if !placed[f.Path] {
			arranged = append(arranged, f)
		}
	}

	// 残したファイルがどれも解析し直して消えたときは、読むものがなくならないよう、tour のままにする
	if len(arranged) == 0 {
		return tour
	}

	return arranged
}
