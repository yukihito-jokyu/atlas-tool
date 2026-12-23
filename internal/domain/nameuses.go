package domain

import (
	"cmp"
	"slices"
)

// NameUse は、ファイルで宣言した名前と、それを使っているファイルの数（HOT-08）。
type NameUse struct {
	// File は、名前を宣言したファイル。
	File string
	Name string
	// Line は、名前の行。関数とメソッドでは func の行にする。
	Line int
	// Users は、名前を書いた、テスト以外の別のファイルの数。注意度の、使っているファイルの数と同じく数える（HOT-02）。
	Users int
	// Unused は、関数かメソッドが、テストも含めてどこからも使われていないこと。
	Unused bool
	// Function は、Unused のときの、関数とメソッドの FullName。ほかは空にする。
	// 同じ行に、同じ名前で別の型のメソッドを書けるので、名前と行だけでは関数を決められない。
	Function string
}

// NameUses は、a のファイルで宣言した、型、関数、メソッド、interface のメソッド、フィールドのうち、
// 別のファイルで使われているものと、テスト以外のファイルの使われていない関数とメソッドを、ファイル、行、名前の順に返す（HOT-08）。
// すべての参照と呼び出しをたどるので、解析の後に 1 度だけ数えて、Analysis の NameUses に入れる。
func NameUses(a *Analysis) []NameUse {
	users, named := definitionUsers(a)

	var uses []NameUse

	for i, files := range users {
		def := a.Definitions[i]
		uses = append(uses, NameUse{File: def.File, Name: def.Name, Line: def.Line, Users: len(files)})
	}

	uses = append(uses, fieldUses(a)...)
	uses = append(uses, unusedFunctions(a, named)...)

	slices.SortFunc(uses, func(x, y NameUse) int {
		return cmp.Or(cmp.Compare(x.File, y.File), cmp.Compare(x.Line, y.Line), cmp.Compare(x.Name, y.Name))
	})

	return uses
}

// NameUsesOf は、a の NameUses のうち、path のファイルのものを返す。NameUses はファイルの順に並んでいるので、二分探索で引く。
func NameUsesOf(a *Analysis, path string) []NameUse {
	start, _ := slices.BinarySearchFunc(a.NameUses, path, func(use NameUse, file string) int {
		return cmp.Compare(use.File, file)
	})
	end := start

	for end < len(a.NameUses) && a.NameUses[end].File == path {
		end++
	}

	if start == end {
		return nil
	}

	return slices.Clone(a.NameUses[start:end])
}

// definitionUsers は、定義の番号ごとに、その名前を書いた、テスト以外の別のファイルを返す。
// named には、どこかのファイルで名前を書いた関数とメソッドの FullName を入れる。
func definitionUsers(a *Analysis) (map[int]map[string]bool, map[string]bool) {
	users := map[int]map[string]bool{}
	named := map[string]bool{}

	for _, refs := range a.Refs {
		test := isTestFile(refs.File)

		for _, ref := range refs.Refs {
			def := a.Definitions[ref.Definition]
			named[def.Function] = true

			if test || def.File == refs.File {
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

// fieldUses は、フィールドのうち、テスト以外の別のファイルで名前を書いたものを返す。
func fieldUses(a *Analysis) []NameUse {
	var uses []NameUse

	for _, field := range a.Fields {
		n := 0

		for _, file := range field.Users {
			if !isTestFile(file) {
				n++
			}
		}

		if n > 0 {
			uses = append(uses, NameUse{File: field.File, Name: field.Name, Line: field.Line, Users: n})
		}
	}

	return uses
}

// unusedFunctions は、テスト以外のファイルの関数とメソッドのうち、named にも、呼び出しにも、入口にもないものを返す。
// 名前を書かずに interface 越しに呼ぶメソッドと、変数で受け取って呼ぶ関数は、呼び出しにある。
func unusedFunctions(a *Analysis, named map[string]bool) []NameUse {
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
		if isTestFile(fn.File) || named[fn.FullName] || used[fn.FullName] || fn.Satisfies || isCalledByGo(fn) {
			continue
		}

		unused = append(
			unused,
			NameUse{File: fn.File, Name: fn.Name, Line: fn.StartLine, Unused: true, Function: fn.FullName},
		)
	}

	return unused
}

// isCalledByGo は、名前を書かなくても Go が呼ぶか、呼べない関数かを返す。Go が呼ぶ init と main は、レシーバーのない関数だけである。
func isCalledByGo(fn Function) bool {
	return fn.Name == "_" || (fn.Receiver == "" && (fn.Name == "init" || fn.Name == "main"))
}
