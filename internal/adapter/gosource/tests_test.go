package gosource

import (
	"maps"
	"reflect"
	"slices"
	"testing"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

func TestLoadTests(t *testing.T) {
	t.Parallel()

	dir := writeModule(t, map[string]string{
		"go.mod": goMod,
		"app.go": `package app

type Saver interface{ Save() }

type DB struct{}

func (DB) Save() {}

func (*DB) Close() {}

type Box[T any] struct{ v T }

func (b Box[T]) Get() T { return b.v }

func Map[T any](v T) T { return deep(v) }

func deep[T any](v T) T { return v }

func Run(s Saver) { s.Save() }

func Both() {}

func Literal() {}
`,
		"helped.go": `package app

func Helped() {}

func Faked() {}
`,
		"init.go": `package app

func init() { atStart() }

func init() { atStart() }

func _() { unchecked() }

func atStart() {}

func unchecked() {}
`,
		"setup.go": `package app

func Setup() {}
`,
		"latest.go": `package app

type Failure struct{}

func (Failure) Error() string { return "" }

func Check() error { return Failure{} }

func Passed() {}

func Value() {}
`,
		"types.go": `package app

type Plain int
`,
		"app_test.go": `package app

import "testing"

type fake struct{}

func (fake) Save() { Faked() }

func init() { Setup() }

func _() {}

func TestInside(t *testing.T) {
	Run(fake{})
	Run(DB{})
	(&DB{}).Close()
	Both()
	help(t)

	for _, s := range []Saver{DB{}, fake{}} {
		s.Save()
	}

	t.Cleanup(Passed)

	f := Value
	f()
}

func help(t *testing.T) {
	t.Helper()
	Helped()
}
`,
		"outside_test.go": `package app_test

import (
	"testing"

	"example.com/app"
)

func TestOutside(t *testing.T) {
	app.Both()
	app.Map(app.Box[int]{}.Get())
	app.Both()
	t.Run("literal", func(t *testing.T) { app.Literal() })

	var err error = app.Failure{}
	_ = err.Error()
}

func BenchmarkOutside(b *testing.B) { app.Both() }
`,
	})

	got, err := Load(t.Context(), dir, nil)
	if err != nil {
		t.Fatal(err)
	}

	const (
		app     = "example.com/app"
		inside  = app + ".TestInside"
		outside = app + "_test.TestOutside"
	)

	want := map[string][]string{
		"(*" + app + ".DB).Close":  {inside},
		"(" + app + ".Box[T]).Get": {outside},
		app + ".Both":              {inside, app + "_test.BenchmarkOutside", outside},
		app + ".Faked":             {"(" + app + ".fake).Save"},
		app + ".Helped":            {app + ".help"},
		app + ".Literal":           {outside},
		app + ".Map":               {outside},
		app + ".Run":               {inside},
		app + ".Setup":             {app + ".init"},
	}
	if tests := domain.Tests(got); !reflect.DeepEqual(tests, want) {
		t.Errorf("Tests() = %v, want %v", tests, want)
	}

	assertSame(t, "tested files", testedFilesOf(got), []string{"app.go", "helped.go", "setup.go"})
	assertSame(t, "test files", testFilesOf(got), []string{"app_test.go", "outside_test.go"})
	assertSame(t, "test functions", testFunctionsOf(got), []string{
		"(" + app + ".fake).Save",
		app + ".init",
		app + "._",
		inside,
		app + ".help",
		outside,
		app + "_test.BenchmarkOutside",
	})
}

func testedFilesOf(a *domain.Analysis) []string {
	return slices.Sorted(maps.Keys(domain.TestedFiles(a)))
}

func testFilesOf(a *domain.Analysis) []string {
	var found []string

	for _, file := range a.Files {
		if file.IsTest() {
			found = append(found, file.Path)
		}
	}

	return found
}

func testFunctionsOf(a *domain.Analysis) []string {
	var found []string

	for _, fn := range a.Functions {
		if fn.IsTest() {
			found = append(found, fn.FullName)
		}
	}

	return found
}
