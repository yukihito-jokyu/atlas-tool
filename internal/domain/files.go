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
}

// FileSizesOf は、a のファイルを Path の順に返す。
func FileSizesOf(a *Analysis) []FileSize {
	functions := map[string]int{}
	for _, fn := range a.Functions {
		functions[fn.File]++
	}

	sizes := make([]FileSize, len(a.Files))
	for i, file := range a.Files {
		sizes[i] = FileSize{File: file, Functions: functions[file.Path]}
	}

	slices.SortFunc(sizes, func(x, y FileSize) int { return cmp.Compare(x.File.Path, y.File.Path) })

	return sizes
}
