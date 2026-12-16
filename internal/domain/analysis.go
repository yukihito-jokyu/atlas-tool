// Package domain は、解析結果の形を決める。
package domain

import "errors"

// ErrNoGoMod は、解析するフォルダの直下に go.mod がないことを表す。
var ErrNoGoMod = errors.New("go.mod not found")

// Analysis は、1 つのリポジトリの解析結果。
// ファイルのパスとフォルダは、解析したフォルダからの相対パスで、区切りは / にする。
type Analysis struct {
	Packages  []Package
	Files     []File
	Functions []Function
	Types     []Type
}

// Package は、Go のパッケージ。外部テストパッケージ（auth_test など）は、確かめる相手のパッケージに含める。
type Package struct {
	Path string
	Dir  string
}

// File は、Go のファイル。
type File struct {
	Path string
	// Package は、入っているパッケージの Path。
	Package string
}

// Function は、関数かメソッド。
type Function struct {
	// FullName は、go/types の Func.FullName と同じ形の名前。
	// init と _ は同じ名前を何度でも書けるので、File と行も見て区別する。
	FullName string
	Name     string
	// Receiver は、*OrderHandler や *List[T] のように書いたレシーバの型。関数では空にする。
	Receiver string
	// File は、書かれているファイルの Path。
	File      string
	StartLine int
	EndLine   int
	Comment   string
}

// Type は、パッケージの直下で宣言した型。
type Type struct {
	Name string
	// File は、書かれているファイルの Path。
	File    string
	Line    int
	Comment string
}
