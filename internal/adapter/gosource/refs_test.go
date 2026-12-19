package gosource

import (
	"fmt"
	"testing"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// MAP-11。リポジトリの中で定義した関数、メソッド、型の名前だけを、書いた場所と定義の組で集める。
// 標準ライブラリ、外の部品（replace の先がフォルダの外）、変数、定数、フィールド、パッケージの名前は入れない。
func TestLoadRefs(t *testing.T) {
	t.Setenv("GOPROXY", "off")
	t.Setenv("GOFLAGS", "-mod=mod")

	root := writeModule(t, map[string]string{
		"repo/go.mod": goMod + "\nrequire (\n\texample.com/dep v0.0.0\n\texample.com/lib v0.0.0\n)\n\n" +
			"replace example.com/dep => ../dep\n\nreplace example.com/lib => ./lib\n",
		"repo/a.go": `package app

import (
	"context"
	"fmt"

	d "example.com/dep"
	"example.com/lib"
)

// T は型。
type T struct{ n int }

const c = 1

var v = 2

// M は、T のメソッド。
func (t T) M(ctx context.Context) error { return fmt.Errorf("%d", t.n+c+v) }

func F() {
	/* 注 */ lib.G[int]()
	_ = lib.List[int]{}.Len()
	var t T
	_ = t.M(nil)
	var i lib.I = nil
	i.Do()
	d.D()
	local := func() {}
	local()
}
`,
		"repo/a_test.go":   "package app\n\nfunc use() { F() }\n",
		"repo/ext_test.go": "package app_test\n\nimport \"example.com/app\"\n\nfunc use() { app.F() }\n",
		"repo/lib/go.mod":  "module example.com/lib\n\ngo 1.27.0\n",
		"repo/lib/lib.go": `package lib

// G は汎用の関数。
func G[X any]() {}

// List は汎用の型。
type List[X any] struct{ Base }

// Base は埋め込む型。
type Base struct{}

// Len は長さ。
func (Base) Len() int { return 0 }

// I は interface。
type I interface {
	Do()
}
`,
		"dep/go.mod": "module example.com/dep\n\ngo 1.27.0\n",
		"dep/dep.go": "package dep\n\n// D は外の部品の関数。\nfunc D() {}\n",
	})

	got, err := Load(t.Context(), root+"/repo", nil)
	if err != nil {
		t.Fatal(err)
	}

	assertSame(t, "unreadable", got.Unreadable, nil)
	assertSame(t, "refs", refLines(got), []string{
		"a.go:19:9 T -> a.go:12",
		"a.go:22:16 G -> lib/lib.go:4 example.com/lib.G",
		"a.go:23:10 List -> lib/lib.go:7",
		"a.go:23:22 Len -> lib/lib.go:13 (example.com/lib.Base).Len",
		"a.go:24:8 T -> a.go:12",
		"a.go:25:8 M -> a.go:19 (example.com/app.T).M",
		"a.go:26:12 I -> lib/lib.go:16",
		"a.go:27:4 Do -> lib/lib.go:17",
		"a_test.go:3:14 F -> a.go:21 example.com/app.F",
		"ext_test.go:5:18 F -> a.go:21 example.com/app.F",
		"lib/lib.go:7:26 Base -> lib/lib.go:10",
		"lib/lib.go:13:7 Base -> lib/lib.go:10",
	})

	if len(got.Definitions) != 9 {
		t.Errorf("definitions = %d, want 9 without duplicates", len(got.Definitions))
	}
}

// refLines は、Refs を、ファイルの順に、書いた場所と定義の組の文字にする。
func refLines(a *domain.Analysis) []string {
	var lines []string

	for _, file := range a.Refs {
		for _, ref := range file.Refs {
			def := a.Definitions[ref.Definition]
			line := fmt.Sprintf("%s:%d:%d %s -> %s:%d", file.File, ref.Line, ref.Column, def.Name, def.File, def.Line)

			if def.Function != "" {
				line += " " + def.Function
			}

			lines = append(lines, line)
		}
	}

	return lines
}

// sampleRef は、expected.json の refs の 1 件。
type sampleRef struct {
	File        string
	Line        int
	Column      int
	Name        string
	DefinedIn   string
	DefinedLine int
	Function    string
}

func sampleRefLines(refs []sampleRef) []string {
	a := &domain.Analysis{}

	for _, ref := range refs {
		if len(a.Refs) == 0 || a.Refs[len(a.Refs)-1].File != ref.File {
			a.Refs = append(a.Refs, domain.FileRefs{File: ref.File})
		}

		last := &a.Refs[len(a.Refs)-1]
		last.Refs = append(last.Refs, domain.Ref{Line: ref.Line, Column: ref.Column, Definition: len(a.Definitions)})
		a.Definitions = append(a.Definitions, domain.Definition{
			Name: ref.Name, File: ref.DefinedIn, Line: ref.DefinedLine, Function: ref.Function,
		})
	}

	return refLines(a)
}
