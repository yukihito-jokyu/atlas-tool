package domain

import (
	"cmp"
	"slices"
)

// NameUse は、ファイルで宣言した名前と、それを使っているファイルの数（HOT-08）。
type NameUse struct {
	Name string
	// Line は、名前の行。関数とメソッドでは func の行にする。
	Line int
	// Users は、名前を書いた、テスト以外の別のファイルの数。注意度の、使っているファイルの数と同じく数える（HOT-02）。
	Users int
	// Unused は、関数かメソッドが、テストも含めてどこからも使われていないこと。
	Unused bool
}

// NameUsesOf は、a の path のファイルで宣言した、型、関数、メソッド、interface のメソッド、フィールドのうち、
// 別のファイルで使われているものと、使われていない関数とメソッドを、行と名前の順に返す（HOT-08）。
func NameUsesOf(a *Analysis, path string) []NameUse {
	users, named := definitionUsers(a, path)

	var uses []NameUse

	for i, files := range users {
		def := a.Definitions[i]
		uses = append(uses, NameUse{Name: def.Name, Line: def.Line, Users: len(files)})
	}

	uses = append(uses, fieldUses(a, path)...)

	if !isTestFile(path) {
		uses = append(uses, unusedFunctions(a, path, named)...)
	}

	slices.SortFunc(uses, func(x, y NameUse) int {
		return cmp.Or(cmp.Compare(x.Line, y.Line), cmp.Compare(x.Name, y.Name))
	})

	return uses
}

// definitionUsers は、path で宣言した定義の番号ごとに、その名前を書いた、テスト以外の別のファイルを返す。
// named には、どこかのファイルで名前を書いた、path の関数とメソッドの FullName を入れる。
func definitionUsers(a *Analysis, path string) (map[int]map[string]bool, map[string]bool) {
	declared := map[int]bool{}

	for i, def := range a.Definitions {
		declared[i] = def.File == path
	}

	users := map[int]map[string]bool{}
	named := map[string]bool{}

	for _, refs := range a.Refs {
		counted := refs.File != path && !isTestFile(refs.File)

		for _, ref := range refs.Refs {
			if !declared[ref.Definition] {
				continue
			}

			named[a.Definitions[ref.Definition].Function] = true

			if !counted {
				continue
			}

			if users[ref.Definition] == nil {
				users[ref.Definition] = map[string]bool{}
			}

			users[ref.Definition][refs.File] = true
		}
	}

	return users, named
}

// fieldUses は、path で宣言したフィールドのうち、テスト以外の別のファイルで名前を書いたものを返す。
func fieldUses(a *Analysis, path string) []NameUse {
	var uses []NameUse

	for _, field := range a.Fields {
		if field.File != path {
			continue
		}

		n := 0

		for _, file := range field.Users {
			if !isTestFile(file) {
				n++
			}
		}

		if n > 0 {
			uses = append(uses, NameUse{Name: field.Name, Line: field.Line, Users: n})
		}
	}

	return uses
}

// unusedFunctions は、path のファイルの関数とメソッドのうち、named にも、呼び出しにも、入口にもないものを返す。
// 名前を書かずに interface 越しに呼ぶメソッドと、変数で受け取って呼ぶ関数は、呼び出しにある。
func unusedFunctions(a *Analysis, path string, named map[string]bool) []NameUse {
	used := map[string]bool{}

	for _, call := range a.Calls {
		used[call.Callee] = true
	}

	for _, entry := range a.Entries {
		used[entry.Handler] = true

		for _, fn := range entry.Middleware {
			used[fn] = true
		}
	}

	var unused []NameUse

	for _, fn := range a.Functions {
		if fn.File != path || named[fn.FullName] || used[fn.FullName] || fn.Satisfies || isCalledByGo(fn) {
			continue
		}

		unused = append(unused, NameUse{Name: fn.Name, Line: fn.StartLine, Unused: true})
	}

	return unused
}

// isCalledByGo は、名前を書かなくても Go が呼ぶか、呼べない関数かを返す。
func isCalledByGo(fn Function) bool {
	return fn.Name == "init" || fn.Name == "_" || (fn.Name == "main" && fn.Receiver == "")
}
