package domain

import (
	"cmp"
	"slices"
	"sort"
	"strings"
)

// changeSide は、変更の前か後の片側。
type changeSide struct {
	analysis *Analysis
	// packages は、読めたファイルの Path ごとの、パッケージの Path。
	packages map[string]string
	files    map[string]changedSide
}

// changedSide は、変わったファイルの片側。
type changedSide struct {
	// other は、もう片側の Path。もう片側に Go のファイルがなければ空にする。
	other  string
	ranges []LineRange
	lines  []LineChange
}

func sidesOf(changes Changes, before, after *Analysis) (changeSide, changeSide) {
	olds, news := newChangeSide(before), newChangeSide(after)

	for _, file := range changes.Files {
		oldPath, newPath := goPaths(file)

		var oldRanges, newRanges []LineRange
		for _, change := range file.Lines {
			oldRanges, newRanges = append(oldRanges, change.Old), append(newRanges, change.New)
		}

		if oldPath != "" {
			olds.files[oldPath] = newChangedSide(newPath, oldRanges, file.Lines)
		}

		if newPath != "" {
			news.files[newPath] = newChangedSide(oldPath, newRanges, file.Lines)
		}
	}

	return olds, news
}

// goPaths は、file の前と後の Path を返す。その側に Go のファイルがなければ空にする。
func goPaths(file ChangedFile) (string, string) {
	oldPath, newPath := cmp.Or(file.OldPath, file.Path), file.Path

	if file.Submodule || file.Status == ChangeAdded || !strings.HasSuffix(oldPath, ".go") {
		oldPath = ""
	}

	if file.Submodule || file.Status == ChangeDeleted || !strings.HasSuffix(newPath, ".go") {
		newPath = ""
	}

	return oldPath, newPath
}

func newChangeSide(a *Analysis) changeSide {
	packages := map[string]string{}
	for _, file := range a.Files {
		packages[file.Path] = file.Package
	}

	return changeSide{a, packages, map[string]changedSide{}}
}

// 行のない範囲は除く。その所で変えた行は、もう片側にある。
func newChangedSide(other string, ranges []LineRange, lines []LineChange) changedSide {
	return changedSide{other, slices.DeleteFunc(ranges, func(r LineRange) bool { return r.Count == 0 }), lines}
}

// unreadFiles は、実行できるかだけを変えたファイルを除く。
func unreadFiles(changes Changes, olds, news changeSide) []string {
	var unread []string

	for _, file := range changes.Files {
		if file.Status == ChangeModified && len(file.Lines) == 0 {
			continue
		}

		if oldPath, newPath := goPaths(file); !olds.isRead(oldPath) || !news.isRead(newPath) {
			unread = append(unread, file.ShownPath())
		}
	}

	return unread
}

func (s changeSide) isRead(path string) bool {
	_, ok := s.packages[path]

	return ok || path == ""
}

// pathInOther は、path のもう片側での Path を返す。
func (s changeSide) pathInOther(path string) string {
	if file, ok := s.files[path]; ok {
		return file.other
	}

	return path
}

// isChanged は、fn に変えた行があるかを返す。fn が nil なら false を返す。もう片側に Go のファイルがなければ、すべての行を変えたものとする。
func (s changeSide) isChanged(fn *Function) bool {
	if fn == nil {
		return false
	}

	file, ok := s.files[fn.File]
	if !ok || file.other == "" {
		return ok
	}

	i := sort.Search(len(file.ranges), func(i int) bool {
		return file.ranges[i].Start+file.ranges[i].Count > fn.StartLine
	})

	return i < len(file.ranges) && file.ranges[i].Start <= fn.EndLine
}
