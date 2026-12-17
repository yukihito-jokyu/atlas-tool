// Package domain は、解析結果の形を決める。
package domain

import "errors"

// ErrNoGoMod は、解析するフォルダの直下に go.mod がないことを表す。
var ErrNoGoMod = errors.New("go.mod not found")

// DefaultSkippedFolders は、解析しないフォルダの初めの値を返す。
func DefaultSkippedFolders() []string {
	return []string{"vendor/", "testdata/"}
}

// Analysis は、1 つのリポジトリの解析結果。
// ファイルのパスとフォルダは、解析したフォルダからの相対パスで、区切りは / にする。
type Analysis struct {
	Packages  []Package
	Files     []File
	Functions []Function
	Types     []Type
	Imports   []Import
	Uses      []Use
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
	Receiver  string
	File      string
	StartLine int
	EndLine   int
	Comment   string
}

// Type は、パッケージの直下で宣言した型。
type Type struct {
	Name    string
	File    string
	Line    int
	Comment string
}

// Import は、ファイルに書いた import の 1 行。標準ライブラリと外の部品の import も、テストのファイルの import も含める。
type Import struct {
	File string
	// Package は、import しているパッケージの Path。cgo を使うファイルでは "C" もある。
	Package string
	Line    int
}

// Use は、File が、同じリポジトリの UsedFile で宣言した名前を使っていること。
// interface 越しの呼び出しでは、UsedFile は interface を宣言したファイルになる。
type Use struct {
	File     string
	UsedFile string
}
