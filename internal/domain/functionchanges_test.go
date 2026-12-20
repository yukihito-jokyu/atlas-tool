package domain

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
)

type functionChangesCase struct {
	files         []ChangedFile
	before, after string
	// beforeOnly と afterOnly は、関数のないファイル。
	beforeOnly, afterOnly string
	want                  []string
	unread                []string
}

// DIF-05
func TestFunctionChangesFindFunctionsWithChangedLines(t *testing.T) {
	t.Parallel()

	const two = "app a.go 3-6 A; app a.go 8-11 B"

	runFunctionChanges(t, map[string]functionChangesCase{
		"first line": {files: modified("a.go", 3, 1, 3, 1), before: two, after: two, want: []string{"modified A"}},
		"last line":  {files: modified("a.go", 6, 1, 6, 1), before: two, after: two, want: []string{"modified A"}},
		"outside": {
			files: modified("a.go", 1, 2, 1, 2, 7, 1, 7, 1, 12, 1, 12, 1), before: two, after: two,
		},
		"both": {
			files:  modified("a.go", 6, 3, 6, 3),
			before: two,
			after:  two,
			want:   []string{"modified A", "modified B"},
		},
		"several places": {
			files:  modified("a.go", 1, 1, 1, 1, 9, 1, 9, 1),
			before: two,
			after:  two,
			want:   []string{"modified B"},
		},
		"only deleted, inside": {
			files:  modified("a.go", 4, 1, 3, 0),
			before: two,
			after:  "app a.go 3-5 A; app a.go 7-10 B",
			want:   []string{"modified A"},
		},
		"only deleted, just before and after": {
			files: modified("a.go", 2, 1, 1, 0, 7, 1, 5, 0), before: two, after: "app a.go 2-5 A; app a.go 6-9 B",
		},
		"only added, inside": {
			files:  modified("a.go", 3, 0, 4, 1),
			before: two,
			after:  "app a.go 3-7 A; app a.go 9-12 B",
			want:   []string{"modified A"},
		},
		"only added, just before and after": {
			files: modified("a.go", 2, 0, 3, 1, 6, 0, 8, 1), before: two, after: "app a.go 4-7 A; app a.go 10-13 B",
		},
		"inside before, outside after": {
			files: modified(
				"a.go",
				5,
				3,
				5,
				3,
			),
			before: two,
			after:  "app a.go 3-4 A; app a.go 8-11 B",
			want:   []string{"modified A"},
		},
		"on the same line": {
			files: modified(
				"a.go",
				3,
				1,
				3,
				1,
			),
			before: "app a.go 3-3 A; app a.go 3-3 B",
			after:  "app a.go 3-3 A; app a.go 3-3 B",
			want:   []string{"modified A", "modified B"},
		},
		"mode of the file": {files: []ChangedFile{{Path: "a.go", Status: ChangeModified}}, before: two, after: two},
		"outside of a project": {
			files:  modified("../a.go", 3, 1, 3, 1),
			before: two,
			after:  two,
			unread: []string{"../a.go"},
		},
	})
}

// DIF-06
func TestFunctionChangesTellAddedDeletedAndRenamed(t *testing.T) {
	t.Parallel()

	const two = "app a.go 3-6 A; app a.go 8-11 B"

	runFunctionChanges(t, map[string]functionChangesCase{
		"commented out": {
			files:  modified("a.go", 2, 0, 3, 1, 6, 0, 8, 1),
			before: two,
			after:  "app a.go 10-13 B",
			want:   []string{"deleted A"},
		},
		"no longer commented out": {
			files:  modified("a.go", 3, 1, 2, 0, 8, 1, 6, 0),
			before: "app a.go 10-13 B",
			after:  two,
			want:   []string{"added A"},
		},
		"one of several init, with many lines added": {
			files:  modified("a.go", 4, 0, 5, 9),
			before: "app a.go 3-5 init; app a.go 7-9 init",
			after:  "app a.go 3-14 init; app a.go 16-18 init",
			want:   []string{"deleted init", "added init"},
		},
		"added and deleted": {
			files:  modified("a.go", 3, 4, 2, 0, 12, 0, 9, 4),
			before: "app a.go 3-5 A; app a.go 7-9 B", after: "app a.go 3-5 B; app a.go 9-11 C",
			want: []string{"deleted A", "added C"},
		},
		"file added and deleted": {
			files: []ChangedFile{
				{Path: "a.go", Status: ChangeDeleted, Lines: lineChanges(1, 5, 0, 0)},
				{Path: "b.go", Status: ChangeAdded, Lines: lineChanges(0, 0, 1, 5)},
			},
			before: "app a.go 3-5 A", after: "app b.go 3-5 B", want: []string{"deleted A", "added B"},
		},
		"renamed": {
			files:  modified("a.go", 3, 1, 3, 1),
			before: "app a.go 3-5 A", after: "app a.go 3-5 B", want: []string{"renamed A > B"},
		},
		"renamed with a longer body": {
			files:  modified("a.go", 3, 1, 3, 1, 5, 0, 6, 1),
			before: "app a.go 3-7 A", after: "app a.go 3-8 B", want: []string{"renamed A > B"},
		},
		"half of the lines are the same": {
			files:  modified("a.go", 3, 2, 3, 2),
			before: "app a.go 3-6 A", after: "app a.go 3-6 B", want: []string{"deleted A", "added B"},
		},
		"a short function inside a long one": {
			files:  modified("a.go", 3, 1, 3, 1, 5, 0, 5, 5),
			before: "app a.go 3-5 A", after: "app a.go 3-10 B", want: []string{"deleted A", "added B"},
		},
		"a long function cut short": {
			files:  modified("a.go", 3, 1, 3, 1, 5, 5, 4, 0),
			before: "app a.go 3-10 A", after: "app a.go 3-5 B", want: []string{"deleted A", "added B"},
		},
		"the most similar one is the renamed one": {
			files:  modified("a.go", 3, 1, 3, 1, 10, 1, 10, 4),
			before: "app a.go 3-13 A",
			after:  "app a.go 3-11 B; app a.go 12-16 C",
			want:   []string{"renamed A > B", "added C"},
		},
		"a function keeps its name when its body goes to another": {
			files:  modified("a.go", 3, 1, 3, 5),
			before: "app a.go 3-9 A", after: "app a.go 3-5 A; app a.go 7-13 B", want: []string{"modified A", "added B"},
		},
		"type of methods renamed": {
			files:  modified("a.go", 3, 1, 3, 1, 7, 1, 7, 1),
			before: "app a.go 3-5 *T.A; app a.go 7-9 *T.B", after: "app a.go 3-5 *U.A; app a.go 7-9 *U.B",
			want: []string{"renamed *T.A > *U.A", "renamed *T.B > *U.B"},
		},
		"pointer and type parameters of a receiver": {
			files:  modified("a.go", 3, 3, 3, 3, 7, 3, 7, 3),
			before: "app a.go 3-5 T.A; app a.go 7-9 *L[K].B", after: "app a.go 3-5 *T.A; app a.go 7-9 *L[V].B",
			want: []string{"modified T.A > *T.A", "modified *L[K].B > *L[V].B"},
		},
		"same method of two types": {
			files:  modified("a.go", 3, 4, 2, 0),
			before: "app a.go 3-5 T.A; app a.go 7-9 U.A", after: "app a.go 3-5 U.A", want: []string{"deleted T.A"},
		},
		"init": {
			files:  modified("a.go", 1, 0, 2, 4, 8, 1, 12, 1),
			before: "app a.go 3-5 init; app a.go 7-9 init",
			after:  "app a.go 3-5 init; app a.go 7-9 init; app a.go 11-13 init",
			want:   []string{"added init", "modified init"},
		},
	})
}

func TestFunctionChangesOfMovedFunctions(t *testing.T) {
	t.Parallel()

	moved := []ChangedFile{
		{Path: "a.go", Status: ChangeModified, Lines: lineChanges(3, 4, 2, 0)},
		{Path: "b.go", Status: ChangeModified, Lines: lineChanges(2, 0, 3, 4)},
	}

	runFunctionChanges(t, map[string]functionChangesCase{
		"to another file of the package": {
			files:  moved,
			before: "app a.go 3-5 A; app a.go 7-9 B; app b.go 3-5 C",
			after:  "app a.go 3-5 B; app b.go 3-5 A; app b.go 7-9 C",
			want:   []string{"modified A"},
		},
		"to another package": {
			files:  moved,
			before: "app a.go 3-5 A; app a.go 7-9 B; app/b b.go 3-5 C",
			after:  "app a.go 3-5 B; app/b b.go 3-5 A; app/b b.go 7-9 C",
			want:   []string{"deleted A", "added A"},
		},
		"file renamed": {
			files: []ChangedFile{
				{Path: "b.go", OldPath: "a.go", Status: ChangeRenamed, Lines: lineChanges(8, 1, 8, 1)},
			},
			before: "app a.go 3-5 A; app a.go 7-9 B",
			after:  "app b.go 3-5 A; app b.go 7-9 B",
			want:   []string{"modified B"},
		},
		"file moved to another package": {
			files: []ChangedFile{
				{
					Path:    "b/a.go",
					OldPath: "a/a.go",
					Status:  ChangeRenamed,
					Lines:   lineChanges(7, 1, 7, 1, 11, 2, 11, 2),
				},
			},
			before: "app/a a/a.go 3-5 A; app/a a/a.go 7-9 B; app/a a/a.go 11-13 C",
			after:  "app/b b/a.go 3-5 A; app/b b/a.go 7-9 D; app/b b/a.go 11-13 C",
			want:   []string{"renamed B > D", "modified C"},
		},
		"file moved into the project": {
			files: []ChangedFile{
				{Path: "a.go", OldPath: "../a.go", Status: ChangeRenamed, Lines: lineChanges(4, 1, 4, 1)},
			},
			after:  "app a.go 3-5 A; app a.go 7-9 B",
			want:   []string{"modified  > A"},
			unread: []string{"a.go"},
		},
		"module renamed": {
			files:  modified("a.go", 1, 1, 1, 1, 8, 1, 8, 1),
			before: "old a.go 3-5 A; old a.go 7-9 B; old b.go 3-5 C",
			after:  "new a.go 3-5 A; new a.go 7-9 B; new b.go 3-5 C",
			want:   []string{"modified B"},
		},
		"package takes the place of another": {
			files: []ChangedFile{
				{Path: "b/a.go", OldPath: "a/a.go", Status: ChangeRenamed},
				{Path: "a/a.go", OldPath: "c/a.go", Status: ChangeRenamed},
			},
			before: "app/a a/a.go 3-5 A; app/c c/a.go 3-5 A", after: "app/b b/a.go 3-5 A; app/a a/a.go 3-5 A",
		},
		"replaced by a function of the same name in a test": {
			files: []ChangedFile{
				{Path: "a.go", Status: ChangeModified, Lines: lineChanges(3, 4, 2, 0)},
				{Path: "a_test.go", Status: ChangeModified, Lines: lineChanges(2, 0, 3, 4)},
			},
			before: "app a.go 3-5 T.Run; app a.go 7-9 B; app_test a_test.go 3-5 TestB",
			after:  "app a.go 3-5 B; app_test a_test.go 3-5 T.Run; app_test a_test.go 7-9 TestB",
			want:   []string{"deleted T.Run", "added T.Run"},
		},
		"tests moved to the external test package": {
			files: append(
				modified("a_test.go", 1, 1, 1, 1),
				ChangedFile{Path: "b_test.go", Status: ChangeDeleted, Lines: lineChanges(1, 5, 0, 0)},
				ChangedFile{Path: "c_test.go", Status: ChangeAdded, Lines: lineChanges(0, 0, 1, 5)},
			),
			before: "app a_test.go 3-5 TestA; app b_test.go 3-5 TestB",
			after:  "app_test a_test.go 3-5 TestA; app_test c_test.go 3-5 TestB",
			want:   []string{"modified TestB"},
		},
	})
}

func TestFunctionChangesDoNotHideUnreadFiles(t *testing.T) {
	t.Parallel()

	runFunctionChanges(t, map[string]functionChangesCase{
		"after": {
			files: modified("a.go", 4, 1, 4, 1), before: "app a.go 3-5 A; app a.go 7-9 B",
			want: []string{"modified A > "}, unread: []string{"a.go"},
		},
		"before": {
			files: modified("a.go", 4, 1, 4, 1), after: "app a.go 3-5 A; app a.go 7-9 B",
			want: []string{"modified  > A"}, unread: []string{"a.go"},
		},
		"both":                     {files: modified("vendor/a.go", 4, 1, 4, 1), unread: []string{"vendor/a.go"}},
		"a name that is not UTF-8": {files: modified("\xff.go", 4, 1, 4, 1), unread: []string{`"\xff.go"`}},
		"deleted file": {
			files:  []ChangedFile{{Path: "a.go", Status: ChangeDeleted, Lines: lineChanges(1, 5, 0, 0)}},
			unread: []string{"a.go"},
		},
		"read, but without functions": {files: modified("a.go", 4, 1, 4, 1), beforeOnly: "a.go", afterOnly: "a.go"},
		"only the mode":               {files: []ChangedFile{{Path: "vendor/a.go", Status: ChangeModified}}},
		"not Go": {files: []ChangedFile{
			{Path: "a.txt", Status: ChangeModified, Added: 1},
			{Path: "sub.go", Status: ChangeAdded, Submodule: true},
			{Path: "old.go", Status: ChangeDeleted, Submodule: true},
		}},
		"turned into Go": {
			files: []ChangedFile{{Path: "a.go", OldPath: "a.go.txt", Status: ChangeRenamed}},
			after: "app a.go 3-5 A", want: []string{"added A"},
		},
		"no longer Go": {
			files:  []ChangedFile{{Path: "a.go.txt", OldPath: "a.go", Status: ChangeRenamed}},
			before: "app a.go 3-5 A", want: []string{"deleted A"},
		},
		"left out of the build by its name": {
			files:  []ChangedFile{{Path: "a_windows.go", OldPath: "a.go", Status: ChangeRenamed}},
			before: "app a.go 3-5 A", unread: []string{"a_windows.go"},
		},
	})
}

func runFunctionChanges(t *testing.T, cases map[string]functionChangesCase) {
	t.Helper()

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			before, after := analysisOf(c.before, c.beforeOnly), analysisOf(c.after, c.afterOnly)

			got := FunctionChangesOf(Changes{Files: c.files}, before, after, 0)
			if found := describeChanges(got.Functions); !reflect.DeepEqual(found, c.want) {
				t.Errorf("functions = %q, want %q", found, c.want)
			}

			if !reflect.DeepEqual(got.Unread, c.unread) {
				t.Errorf("unread = %q, want %q", got.Unread, c.unread)
			}
		})
	}
}

// analysisOf は、「パッケージ ファイル 初めの行-終わりの行 レシーバ.名前」を ; で区切ったものを読む。
func analysisOf(functions, only string) *Analysis {
	a := &Analysis{}

	for path := range strings.FieldsSeq(only) {
		a.Files = append(a.Files, File{Path: path, Package: "app"})
	}

	for line := range strings.SplitSeq(functions, "; ") {
		var (
			pkg, name string
			fn        Function
		)

		if line == "" {
			continue
		}

		_, err := fmt.Sscanf(line, "%s %s %d-%d %s", &pkg, &fn.File, &fn.StartLine, &fn.EndLine, &name)
		if err != nil {
			panic(err)
		}

		fn.FullName, fn.Name = pkg+"."+name, name

		if receiver, method, ok := strings.Cut(name, "."); ok {
			typeName, isPointer := strings.CutPrefix(receiver, "*")
			fn.Receiver, fn.Name, fn.FullName = receiver, method, "("+pkg+"."+typeName+")."+method

			if isPointer {
				fn.FullName = "(*" + pkg + "." + typeName + ")." + method
			}
		}

		a.Functions = append(a.Functions, fn)

		if file := (File{Path: fn.File, Package: strings.TrimSuffix(pkg, "_test")}); !slices.Contains(a.Files, file) {
			a.Files = append(a.Files, file)
		}
	}

	return a
}

func modified(path string, lines ...int) []ChangedFile {
	return []ChangedFile{{Path: path, Status: ChangeModified, Lines: lineChanges(lines...)}}
}

func lineChanges(lines ...int) []LineChange {
	var changes []LineChange
	for l := range slices.Chunk(lines, 4) {
		changes = append(changes, LineChange{LineRange{l[0], l[1]}, LineRange{l[2], l[3]}})
	}

	return changes
}

func describeChanges(changes []FunctionChange) []string {
	name := func(fn *Function) string {
		switch {
		case fn == nil:
			return ""
		case fn.Receiver == "":
			return fn.Name
		default:
			return fn.Receiver + "." + fn.Name
		}
	}

	var lines []string

	for _, c := range changes {
		before, after := name(c.Before), name(c.After)

		switch {
		case c.Status == ChangeAdded && before == "":
			lines = append(lines, "added "+after)
		case c.Status == ChangeDeleted && after == "":
			lines = append(lines, "deleted "+before)
		case c.Status == ChangeModified && before == after:
			lines = append(lines, "modified "+after)
		default:
			lines = append(lines, fmt.Sprintf("%s %s > %s", c.Status, before, after))
		}
	}

	return lines
}
