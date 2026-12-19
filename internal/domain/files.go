package domain

import (
	"cmp"
	"slices"
)

// FileSize は、フォルダとファイルの木に出すファイルと、その中の数（DIR-02）。
type FileSize struct {
	File File
	// Functions は、ファイルに書いた、本体のある関数とメソッドの数。テストのファイルでは、テストの関数も数える。
	Functions int
	// Users は、このファイルで宣言した名前を使っている、テスト以外の別のファイルの数（MAP-14）。
	Users int
}

// FileSizesOf は、a のファイルを Path の順に返す。
func FileSizesOf(a *Analysis) []FileSize {
	functions := map[string]int{}
	for _, fn := range a.Functions {
		functions[fn.File]++
	}

	users := map[string]map[string]bool{}

	for _, use := range a.Uses {
		if use.File == use.UsedFile || isTestFile(use.File) {
			continue
		}

		if users[use.UsedFile] == nil {
			users[use.UsedFile] = map[string]bool{}
		}

		users[use.UsedFile][use.File] = true
	}

	sizes := make([]FileSize, len(a.Files))
	for i, file := range a.Files {
		sizes[i] = FileSize{File: file, Functions: functions[file.Path], Users: len(users[file.Path])}
	}

	slices.SortFunc(sizes, func(x, y FileSize) int { return cmp.Compare(x.File.Path, y.File.Path) })

	return sizes
}

// MostUsedFile は、sizes のうち Users が最も多いファイルの Path を返す。同じ数なら Path の順で先のものにする。
// どのファイルも使われていなければ、空を返す。
func MostUsedFile(sizes []FileSize) string {
	most := FileSize{}

	for _, size := range sizes {
		if size.Users > most.Users || size.Users == most.Users && size.Users > 0 && size.File.Path < most.File.Path {
			most = size
		}
	}

	return most.File.Path
}
