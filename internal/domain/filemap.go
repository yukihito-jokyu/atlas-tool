package domain

import (
	"cmp"
	"slices"
)

// FileMap は、ファイルの図に描く、選んだファイルの前後（MAP-06）。
type FileMap struct {
	// Users は、選んだファイルを直すと影響を受けるファイル。ImpactOfFiles で段の上限なくたどったもの。
	Users []FileImpact
	// Used は、選んだファイルが名前を使っているファイルのうち、選んだファイルと Users にないもの。Path の順に並べる。
	Used []File
}

// FileMapOf は、Path が path のファイルの前後を返す。解析の結果にないファイルなら、空を返す。
// 使っている側は、段を列にするので、Uses でなく関数のつながりでたどる（ANA-06）。型や定数だけを使うファイルは入らない。
func FileMapOf(a *Analysis, path string) FileMap {
	if !slices.ContainsFunc(a.Files, func(f File) bool { return f.Path == path }) {
		return FileMap{}
	}

	users := ImpactOfFiles(a, []string{path}, 0)
	drawn := map[string]bool{path: true}

	for _, impact := range users {
		drawn[impact.File.Path] = true
	}

	used := map[string]bool{}

	for _, use := range a.Uses {
		if use.File == path && !drawn[use.UsedFile] {
			used[use.UsedFile] = true
		}
	}

	var files []File

	for _, file := range a.Files {
		if used[file.Path] {
			files = append(files, file)
		}
	}

	slices.SortFunc(files, func(x, y File) int { return cmp.Compare(x.Path, y.Path) })

	return FileMap{Users: users, Used: files}
}
