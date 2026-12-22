package domain

// untestedFactor は、テストがないファイルの注意度に掛ける数（HOT-01）。
const untestedFactor = 1.5

// Hotspot は、注意するファイルの 1 行の数（HOT-01、HOT-02）。
type Hotspot struct {
	Path string
	// Users は、このファイルで宣言した名前を使っている、テスト以外の別のファイルの数（FileSize の Users）。
	Users int
	// Changes は、期間内にこのファイルを変えたコミットの数（HOT-03、HOT-10）。
	Changes int
	// Tested は、テストありの関数が 1 つでもあること（TestedFiles）。
	Tested bool
}

// Score は、注意度。使っているファイルの数 × 変更回数で、テストがなければ 1.5 倍にする。
// 1.5 倍で半端になる値は、丸めずに返す。
func (h Hotspot) Score() float64 {
	score := float64(h.Users * h.Changes)
	if !h.Tested {
		score *= untestedFactor
	}

	return score
}

// HotspotsOf は、a のテスト以外のファイルの注意度の数を、Path の順に返す。
// changes は、解析したフォルダからのパスごとの変更回数。changes にないファイルは 0 回とし、a にないパスは使わない。
func HotspotsOf(a *Analysis, changes map[string]int) []Hotspot {
	tested := TestedFiles(a)

	var hotspots []Hotspot

	for _, size := range FileSizesOf(a) {
		if size.File.IsTest() {
			continue
		}

		hotspots = append(hotspots, Hotspot{
			Path:    size.File.Path,
			Users:   size.Users,
			Changes: changes[size.File.Path],
			Tested:  tested[size.File.Path],
		})
	}

	return hotspots
}
