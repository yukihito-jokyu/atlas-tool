package gosource

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// HOT-08。フィールドは、別のファイルで名前を書いたものだけを、書いたファイルとともに入れる。
func TestLoadFields(t *testing.T) {
	t.Parallel()

	dir := writeModule(t, map[string]string{
		"go.mod": goMod,
		"core/core.go": `package core

type Box[T any] struct{ Val T }

type Base struct {
	ID, Code int
	Note     string
}

type Mid struct {
	Base
	Box Box[int]
}

func (b Base) self() string { return b.Note }
`,
		"core/core_test.go": `package core

func id(b Base) int { return b.ID }
`,
		"use/use.go": `package use

import "example.com/app/core"

func generic(m core.Mid) int { return m.Box.Val }

func promoted(m core.Mid) int { return m.ID }

func embedded(m core.Mid) core.Base { return m.Base }

func key() core.Base { return core.Base{Code: 1} }

func local() int {
	v := struct{ N int }{N: 1}
	return v.N
}
`,
		"use/outside_test.go": `package use_test

import "example.com/app/core"

func outside(b core.Base) int { return b.ID }
`,
	})

	got, err := Load(t.Context(), dir, nil)
	if err != nil {
		t.Fatal(err)
	}

	// 同じファイルの中だけで書く Note と、関数の中の構造体の N は入らない。型の名前の Base は、型として Refs に入る
	want := []domain.Field{
		{Name: "Val", File: "core/core.go", Line: 3, Users: []string{"use/use.go"}},
		{Name: "Code", File: "core/core.go", Line: 6, Users: []string{"use/use.go"}},
		{
			Name:  "ID",
			File:  "core/core.go",
			Line:  6,
			Users: []string{"core/core_test.go", "use/outside_test.go", "use/use.go"},
		},
		{Name: "Base", File: "core/core.go", Line: 11, Users: []string{"use/use.go"}},
		{Name: "Box", File: "core/core.go", Line: 12, Users: []string{"use/use.go"}},
	}
	if !reflect.DeepEqual(got.Fields, want) {
		t.Errorf("Fields = %+v, want %+v", got.Fields, want)
	}
}

// HOT-08。読んだパッケージの直下の interface と error のメソッドとして求められるメソッドに、印を付ける。
func TestLoadSatisfies(t *testing.T) {
	t.Parallel()

	dir := writeModule(t, map[string]string{
		"go.mod": goMod,
		"core/core.go": `package core

import "fmt"

type Runner interface{ Run() }

type Pair[T any] interface{ Left() T }

var _ fmt.Stringer = Name("")

type Name string

func (Name) String() string { return "" }

func (*Name) Error() string { return "" }

func (Name) Run() {}

func (Name) Left() int { return 0 }

type Count int

func (Count) String() int { return 0 }

func Run() {}

type Worker interface {
	Work() int
	Ready()
}

type Base struct{}

func (Base) Work() int { return 1 }

type Job struct{ Base }

func (Job) Ready() {}

var _ Worker = Job{}

type Reader interface{ Read() int }

type Box[T any] struct{ value T }

func (b Box[T]) Read() T { return b.value }

var _ Reader = Box[int]{}

type Waiter = interface{ Wait() }

func (Name) Wait() {}

type Getter[T any] = interface{ Get() T }

func (Name) Get() int { return 0 }
`,
	})

	got, err := Load(t.Context(), dir, nil)
	if err != nil {
		t.Fatal(err)
	}

	satisfies := map[string]bool{}
	for _, fn := range got.Functions {
		satisfies[fn.FullName] = fn.Satisfies
	}

	// 型パラメーターのある interface と、名前だけが合うメソッドは、求められていないとする。エイリアスで宣言した interface も同じに扱う。
	// 埋め込んだ型のメソッドは、埋め込み先の型に求められても、型引数を決めた型に求められても、求められているとする
	want := map[string]bool{
		"(example.com/app/core.Name).String":  true,
		"(*example.com/app/core.Name).Error":  true,
		"(example.com/app/core.Name).Run":     true,
		"(example.com/app/core.Name).Left":    false,
		"(example.com/app/core.Count).String": false,
		"example.com/app/core.Run":            false,
		"(example.com/app/core.Base).Work":    true,
		"(example.com/app/core.Job).Ready":    true,
		"(example.com/app/core.Box[T]).Read":  true,
		"(example.com/app/core.Name).Wait":    true,
		"(example.com/app/core.Name).Get":     false,
	}
	if !reflect.DeepEqual(satisfies, want) {
		t.Errorf("Satisfies = %v, want %v", satisfies, want)
	}
}

// HOT-08。同じ名前のメソッドを持つ interface が多くても、メソッドの数と interface の数の積で遅くならない。
// どの型も、名前だけが合う interface を満たさない。
func BenchmarkLoadSameMethodName(b *testing.B) {
	files := map[string]string{"go.mod": goMod}

	for f := range 200 {
		var src strings.Builder

		src.WriteString("package p\n")

		for i := f * 4; i < f*4+4; i++ {
			fmt.Fprintf(&src, "type I%d interface {\n\tRead() int\n\tUnique%d()\n}\n", i, i)
			fmt.Fprintf(&src, "type T%d struct{}\n\nfunc (T%d) Read() int { return 0 }\n", i, i)
		}

		files[fmt.Sprintf("p/f%03d.go", f)] = src.String()
	}

	dir := writeModule(b, files)

	for b.Loop() {
		if _, err := Load(b.Context(), dir, nil); err != nil {
			b.Fatal(err)
		}
	}
}
