package domain

import (
	"cmp"
	"slices"
)

// FileFunctions は、File の差分にある、変更した関数。File は、ChangedFile の ShownPath。
type FileFunctions struct {
	File      string
	Functions []ChangedFunction
}

// ChangedFunction は、変更した関数を、差分の行と合わせて見せるためのもの。
type ChangedFunction struct {
	// ID は、ReviewPlace の Callees が指す番号。移した関数は、両方のファイルに同じ番号で出る。
	ID int
	// Name は、ShortName。OldName は、名前を変えたときの前の名前で、ほかでは空にする。
	Name    string
	OldName string
	Status  ChangeStatus
	// Test は、テストのファイルの関数であること。ChangeReview の Changed には数えない。
	Test bool
	// Line と OldLine は、File にある関数の、後と前の始まる行。その側になければ 0 にする。
	Line    int
	OldLine int
	// OtherFile は、別のファイルへ移したときの、もう片側のファイル。移した関数は、両方のファイルに出し、Changed には 1 度だけ数える。
	OtherFile string
}

// functionsByFile は、changed を changes のファイルごとに分け、File の順に並べる。
func functionsByFile(changes Changes, changed []FunctionChange) []FileFunctions {
	olds, news := map[string]string{}, map[string]string{}

	for _, file := range changes.Files {
		oldPath, newPath := goPaths(file)
		olds[oldPath], news[newPath] = file.ShownPath(), file.ShownPath()
	}

	found := map[string][]ChangedFunction{}

	for id, change := range changed {
		fn := ChangedFunction{ID: id, Status: change.Status, Test: cmp.Or(change.After, change.Before).IsTest()}

		var oldFile, newFile string

		if change.Before != nil {
			oldFile = olds[change.Before.File]
			fn.Name, fn.OldLine = change.Before.ShortName(), change.Before.StartLine
		}

		if change.After != nil {
			newFile = news[change.After.File]
			if change.Status == ChangeRenamed {
				fn.OldName = fn.Name
			}

			fn.Name, fn.Line = change.After.ShortName(), change.After.StartLine
		}

		if oldFile == "" || newFile == "" || oldFile == newFile {
			file := cmp.Or(newFile, oldFile)
			found[file] = append(found[file], fn)

			continue
		}

		from, to := fn, fn
		from.Line, from.OtherFile = 0, newFile
		to.OldLine, to.OtherFile = 0, oldFile
		found[oldFile], found[newFile] = append(found[oldFile], from), append(found[newFile], to)
	}

	files := make([]FileFunctions, 0, len(found))
	for file, functions := range found {
		slices.SortStableFunc(functions, func(x, y ChangedFunction) int {
			return cmp.Compare(cmp.Or(x.Line, x.OldLine), cmp.Or(y.Line, y.OldLine))
		})

		files = append(files, FileFunctions{file, functions})
	}

	slices.SortFunc(files, func(x, y FileFunctions) int { return cmp.Compare(x.File, y.File) })

	return files
}
