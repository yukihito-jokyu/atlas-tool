package gosource

import (
	"reflect"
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

	// 型パラメーターのある interface と、名前だけが合うメソッドは、求められていないとする
	want := map[string]bool{
		"(example.com/app/core.Name).String":  true,
		"(*example.com/app/core.Name).Error":  true,
		"(example.com/app/core.Name).Run":     true,
		"(example.com/app/core.Name).Left":    false,
		"(example.com/app/core.Count).String": false,
		"example.com/app/core.Run":            false,
	}
	if !reflect.DeepEqual(satisfies, want) {
		t.Errorf("Satisfies = %v, want %v", satisfies, want)
	}
}
