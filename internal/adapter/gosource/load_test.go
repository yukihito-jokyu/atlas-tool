package gosource

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

const goMod = "module example.com/app\n\ngo 1.27.0\n"

func TestLoadSample(t *testing.T) {
	t.Parallel()

	sample := filepath.Join("..", "..", "..", "testdata", "sample")

	raw, err := os.ReadFile(filepath.Join(sample, "expected.json"))
	if err != nil {
		t.Fatal(err)
	}

	type packageImports struct {
		Path        string
		Dir         string
		Files       int
		TestFiles   int
		Functions   int
		Imports     []string
		Stdlib      []string
		TestImports []string
		TestStdlib  []string
	}

	var want struct {
		Packages        []packageImports
		Files           []string
		Functions       []domain.Function
		Types           []domain.Type
		Imports         []domain.Import
		Uses            []domain.Use
		Refs            []sampleRef
		Calls           []domain.Call
		Entries         []domain.Entry
		Tests           map[string][]string
		FirstFile       string
		FirstFunction   string
		FunctionMaps    []functionMapCase
		TestedFiles     []string
		FunctionImpacts []impactCase
		FileImpacts     []impactCase
		PackageImpacts  []impactCase
		Totals          totalsCase
		WidePackages    []wideCase
		ReachedEntries  map[string][]string
		EntrySteps      []entryStepsCase
		Hotspots        []hotspotCase
		Fields          []domain.Field
		NameUses        map[string][]domain.NameUse
		Tour            []domain.TourFile
		Rules           []ruleCase
	}
	if err = json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}

	var reported []domain.Progress

	got, err := LoadWithProgress(
		t.Context(),
		sample,
		domain.Scope{Skip: domain.DefaultSkippedFolders()},
		func(p domain.Progress) {
			reported = append(reported, p)
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	// ANA-11。数は、終わった段階のものだけを出す
	assertSame(t, "progress", reported, []domain.Progress{
		{Stage: domain.StageReadFiles},
		{Stage: domain.StageFindFunctions, Files: len(got.Files)},
		{Stage: domain.StageTraceCalls, Files: len(got.Files), Functions: len(got.Functions)},
		{Stage: domain.StageMatchTests, Files: len(got.Files), Functions: len(got.Functions), Calls: len(got.Calls)},
	})

	if got.GoVersion != "1.27.0" {
		t.Errorf("GoVersion = %q, want 1.27.0", got.GoVersion)
	}

	assertSame(t, "unreadable", got.Unreadable, nil)
	assertSame(t, "functions", withoutDigests(got.Functions), want.Functions)
	assertSame(t, "types", got.Types, want.Types)
	assertSame(t, "imports", got.Imports, want.Imports)
	assertSame(t, "uses", got.Uses, want.Uses)
	assertSame(t, "refs", refLines(got), sampleRefLines(want.Refs))
	assertSame(t, "calls", got.Calls, want.Calls)
	assertSame(t, "entries", entryLines(got.Entries), entryLines(want.Entries))
	assertSame(t, "tested files", testedFilesOf(got), want.TestedFiles)

	if tests := domain.Tests(got); !reflect.DeepEqual(tests, want.Tests) {
		t.Errorf("Tests() = %v, want %v", tests, want.Tests)
	}

	assertOverview(t, got, want.Totals, want.WidePackages)
	assertImpacts(t, want.FunctionImpacts, func(from []string, limit int) []impactItem {
		return functionImpactsOf(got, from, limit)
	})
	assertImpacts(t, want.FileImpacts, func(from []string, limit int) []impactItem {
		return fileImpactsOf(got, from, limit)
	})
	assertImpacts(t, want.PackageImpacts, func(from []string, limit int) []impactItem {
		return packageImpactsOf(got, from, limit)
	})
	assertFileMaps(t, got, want.Files, want.Uses)
	assertFunctionMaps(t, got, want.FunctionMaps, want.FirstFunction)

	for _, fn := range got.Functions {
		if !fn.IsTest() {
			assertSame(t, "entries reached from "+fn.FullName, reachedFrom(got, fn), want.ReachedEntries[fn.FullName])
			delete(want.ReachedEntries, fn.FullName)
		}
	}

	assertEntrySteps(t, got, want.EntrySteps)
	assertHotspots(t, got, want.Hotspots)
	assertNameUses(t, got, want.Fields, want.NameUses)
	assertSame(t, "tour", domain.Tour(got), want.Tour)
	assertRules(t, got, want.Rules)

	// サンプルのテストは、どれも HTTP のリクエストを送らない。
	assertSame(t, "entry tests", testLines(got), nil)

	if len(want.ReachedEntries) > 0 {
		t.Errorf("reached entries: unknown functions %v", want.ReachedEntries)
	}

	if len(got.Packages) != len(want.Packages) {
		t.Fatalf("packages: got %d, want %d", len(got.Packages), len(want.Packages))
	}

	var (
		wantSizes   []domain.PackageSize
		wantImports []domain.PackageImport
	)

	for _, pkg := range want.Packages {
		wantSizes = append(wantSizes, domain.PackageSize{
			Package: domain.Package{Path: pkg.Path, Dir: pkg.Dir}, Files: pkg.Files, Functions: pkg.Functions,
			TestFiles: pkg.TestFiles, TestImports: othersOf(pkg.Path, pkg.TestImports),
		})
		for _, to := range pkg.Imports {
			wantImports = append(wantImports, domain.PackageImport{From: pkg.Path, To: to})
		}
	}

	packageMap := domain.PackageMapOf(got)
	assertSame(t, "package sizes", describe(packageMap.Packages), describe(wantSizes))
	assertSame(t, "package imports", packageMap.Imports, wantImports)
	assertFileSizes(t, got, want.Files, want.Functions, want.Uses)
	assertSame(t, "first file", []string{domain.MostUsedFile(domain.FileSizesOf(got))}, []string{want.FirstFile})

	for i, pkg := range got.Packages {
		assertSame(t, "path", []string{pkg.Path}, []string{want.Packages[i].Path})
		assertSame(t, pkg.Path+" imports", importsOf(got, pkg, false, true), want.Packages[i].Imports)
		assertSame(t, pkg.Path+" stdlib", importsOf(got, pkg, false, false), want.Packages[i].Stdlib)
		assertSame(t, pkg.Path+" testImports", importsOf(got, pkg, true, true), want.Packages[i].TestImports)
		assertSame(t, pkg.Path+" testStdlib", importsOf(got, pkg, true, false), want.Packages[i].TestStdlib)
	}
}

func TestLoadUses(t *testing.T) {
	t.Parallel()

	dir := writeModule(t, map[string]string{
		"go.mod": goMod,
		"core/core.go": `package core

type Box[T any] struct{ Val T }

type Base struct{ ID int }

type Runner interface{ Run() }

const Limit = 1
`,
		"core/method.go": `package core

func (b *Box[T]) Get() T { return b.Val }

func (*Base) Touch() {}
`,
		"core/impl.go": `package core

type Impl struct{}

func (Impl) Run() {}

var Default Runner = Impl{}
`,
		"core/moved.go": `//line core.go:1
package core

func Moved() {}
`,
		"core/export_test.go": `package core

func Exported() {}

func (Wrap) Touch() {}
`,
		"core/wrap.go": `package core

type Wrap struct{ Base }

func touch(w Wrap) { w.Touch() }
`,
		"mid/mid.go": `package mid

import "example.com/app/core"

type Mid struct {
	core.Base
	Box core.Box[int]
}

type Alias = core.Impl
`,
		"mid/new.go": `//line mid.go:1
package mid

func New() *Mid { return nil }
`,
		"core/outside_test.go": `package core_test

import (
	"example.com/app/core"
	"example.com/app/mid"
)

func outside() {
	core.Exported()
	mid.New().Touch()
}
`,
		"use/alias.go": `package use

import "example.com/app/mid"

func alias(a mid.Alias) { a.Run() }
`,
		"use/blank.go": `package use

import _ "example.com/app/core"
`,
		"use/dot.go": `package use

import . "example.com/app/core"

var dot = Limit
`,
		"use/generic.go": `package use

func generic() int { return mids().Box.Get() }
`,
		"use/iface.go": `package use

import c "example.com/app/core"

func iface(r c.Runner) { r.Run() }
`,
		"use/key.go": `package use

import "example.com/app/mid"

func mids() *mid.Mid { return &mid.Mid{} }

func key() { _ = pair{Left: 1} }
`,
		"use/moved.go": `package use

import "example.com/app/core"

func moved() { core.Moved() }
`,
		"use/pair.go": `package use

type pair struct{ Left int }
`,
		"use/promoted.go": `package use

func promoted() int { return mids().ID }
`,
	})

	got, err := Load(t.Context(), dir, nil)
	if err != nil {
		t.Fatal(err)
	}

	assertSame(t, "uses", got.Uses, []domain.Use{
		{File: "core/export_test.go", UsedFile: "core/wrap.go"},
		{File: "core/impl.go", UsedFile: "core/core.go"},
		{File: "core/method.go", UsedFile: "core/core.go"},
		{File: "core/outside_test.go", UsedFile: "core/export_test.go"},
		{File: "core/outside_test.go", UsedFile: "core/method.go"},
		{File: "core/outside_test.go", UsedFile: "mid/new.go"},
		{File: "core/wrap.go", UsedFile: "core/core.go"},
		{File: "core/wrap.go", UsedFile: "core/method.go"},
		{File: "mid/mid.go", UsedFile: "core/core.go"},
		{File: "mid/mid.go", UsedFile: "core/impl.go"},
		{File: "mid/new.go", UsedFile: "mid/mid.go"},
		{File: "use/alias.go", UsedFile: "core/impl.go"},
		{File: "use/alias.go", UsedFile: "mid/mid.go"},
		{File: "use/dot.go", UsedFile: "core/core.go"},
		{File: "use/generic.go", UsedFile: "core/method.go"},
		{File: "use/generic.go", UsedFile: "mid/mid.go"},
		{File: "use/generic.go", UsedFile: "use/key.go"},
		{File: "use/iface.go", UsedFile: "core/core.go"},
		{File: "use/key.go", UsedFile: "mid/mid.go"},
		{File: "use/key.go", UsedFile: "use/pair.go"},
		{File: "use/moved.go", UsedFile: "core/moved.go"},
		{File: "use/promoted.go", UsedFile: "core/core.go"},
		{File: "use/promoted.go", UsedFile: "use/key.go"},
	})
	assertSame(t, "imports", got.Imports, []domain.Import{
		{File: "core/outside_test.go", Package: "example.com/app/core", Line: 4},
		{File: "core/outside_test.go", Package: "example.com/app/mid", Line: 5},
		{File: "mid/mid.go", Package: "example.com/app/core", Line: 3},
		{File: "use/alias.go", Package: "example.com/app/mid", Line: 3},
		{File: "use/blank.go", Package: "example.com/app/core", Line: 3},
		{File: "use/dot.go", Package: "example.com/app/core", Line: 3},
		{File: "use/iface.go", Package: "example.com/app/core", Line: 3},
		{File: "use/key.go", Package: "example.com/app/mid", Line: 3},
		{File: "use/moved.go", Package: "example.com/app/core", Line: 3},
	})
}

func TestLoadModule(t *testing.T) {
	t.Parallel()

	dir := writeModule(t, map[string]string{
		"go.mod": goMod,
		"main.go": `package main

func init() {}

func init() {}

func main() {
	type local struct{}

	_ = local{}
}
`,
		"list/list.go": `package list

// Both groups two types.
type (
	// List has a comment.
	List[K comparable, V any] struct {
		key K
		val V
	}
	Plain = int
)

/*
Key returns the key.

It has two paragraphs.
*/
func (l *List[K, V]) Key() K { return l.key }

//go:noinline
func (l List[_, V]) Val() V { return l.val }

// detached

func Detached() {}
`,
		"list/list_test.go": `package list

func inside() {}
`,
		"list/outside_test.go": `package list_test

type outside struct{}
`,
		"only/only_test.go": `package only_test

func only() {}
`,
		"gen/gen.go": `// Code generated by tool. DO NOT EDIT.

package gen

//line grammar.y:100

// Parse is generated.
func Parse() {
}
`,
		"gen/top.go": `//line gen.go:1
package gen

func Top() {}
`,
	})

	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(dir, link); err != nil {
		t.Fatal(err)
	}

	got, err := Load(t.Context(), link, nil)
	if err != nil {
		t.Fatal(err)
	}

	const app = "example.com/app"

	assertSame(t, "packages", got.Packages, []domain.Package{
		{Path: app, Dir: "."},
		{Path: app + "/gen", Dir: "gen"},
		{Path: app + "/list", Dir: "list"},
		{Path: app + "/only", Dir: "only"},
	})
	assertSame(t, "files", got.Files, []domain.File{
		{Path: "gen/gen.go", Package: app + "/gen"},
		{Path: "gen/top.go", Package: app + "/gen"},
		{Path: "list/list.go", Package: app + "/list"},
		{Path: "list/list_test.go", Package: app + "/list"},
		{Path: "list/outside_test.go", Package: app + "/list"},
		{Path: "main.go", Package: app},
		{Path: "only/only_test.go", Package: app + "/only"},
	})
	assertSame(t, "functions", withoutDigests(got.Functions), []domain.Function{
		{
			FullName: app + "/gen.Parse", Name: "Parse",
			File: "gen/gen.go", StartLine: 8, EndLine: 9, Comment: "Parse is generated.",
		},
		{FullName: app + "/gen.Top", Name: "Top", File: "gen/top.go", StartLine: 4, EndLine: 4},
		{
			FullName: "(*" + app + "/list.List[K, V]).Key", Name: "Key", Receiver: "*List[K, V]",
			File: "list/list.go", StartLine: 18, EndLine: 18,
			Comment: "Key returns the key.\n\nIt has two paragraphs.",
		},
		{
			FullName: "(" + app + "/list.List[_, V]).Val", Name: "Val", Receiver: "List[_, V]",
			File: "list/list.go", StartLine: 21, EndLine: 21,
		},
		{FullName: app + "/list.Detached", Name: "Detached", File: "list/list.go", StartLine: 25, EndLine: 25},
		{FullName: app + "/list.inside", Name: "inside", File: "list/list_test.go", StartLine: 3, EndLine: 3},
		{FullName: app + ".init", Name: "init", File: "main.go", StartLine: 3, EndLine: 3},
		{FullName: app + ".init", Name: "init", File: "main.go", StartLine: 5, EndLine: 5},
		{FullName: app + ".main", Name: "main", File: "main.go", StartLine: 7, EndLine: 11},
		{FullName: app + "/only_test.only", Name: "only", File: "only/only_test.go", StartLine: 3, EndLine: 3},
	})
	assertSame(t, "types", got.Types, []domain.Type{
		{Name: "List", File: "list/list.go", Line: 6, Comment: "List has a comment."},
		{Name: "Plain", File: "list/list.go", Line: 10},
		{Name: "outside", File: "list/outside_test.go", Line: 3},
	})
}

func TestLoadCgo(t *testing.T) {
	t.Parallel()

	if _, err := exec.LookPath("cc"); err != nil {
		t.Skip("C のコンパイラがないと、go は cgo のファイルを対象から外す")
	}

	dir := writeModule(t, map[string]string{
		"go.mod": goMod,
		"c.go": `package app

// static int one(void) { return 1; }
import "C"

// One calls C.
func One() int {
	return int(C.one())
}
`,
		"gen.go": `//line grammar.y:100
package app

// static int sum(void *a, int b) { return b; }
import "C"

import "unsafe"

//line grammar.y:200

// Sum calls C.
func Sum(a *int) int {
	return int(C.sum(
		unsafe.Pointer(a),

		2,
	))
}

// Num is generated.
type Num int

func (n *Num) Add() {}
`,
	})

	got, err := Load(t.Context(), dir, nil)
	if err != nil {
		t.Fatal(err)
	}

	assertSame(t, "files", got.Files, []domain.File{
		{Path: "c.go", Package: "example.com/app"},
		{Path: "gen.go", Package: "example.com/app"},
	})
	assertSame(t, "functions", withoutDigests(got.Functions), []domain.Function{
		{
			FullName: "example.com/app.One", Name: "One",
			File: "c.go", StartLine: 7, EndLine: 9, Comment: "One calls C.",
		},
		{
			FullName: "example.com/app.Sum", Name: "Sum",
			File: "gen.go", StartLine: 12, EndLine: 18, Comment: "Sum calls C.",
		},
		{
			FullName: "(*example.com/app.Num).Add", Name: "Add", Receiver: "*Num",
			File: "gen.go", StartLine: 23, EndLine: 23,
		},
	})
	assertSame(t, "types", got.Types, []domain.Type{
		{Name: "Num", File: "gen.go", Line: 21, Comment: "Num is generated."},
	})
}

// -trimpath があると、go は cgo の写しを置き場所によらず使い回し、写しの //line が先に写したフォルダを指す。
func TestLoadCgoTrimpath(t *testing.T) {
	if _, err := exec.LookPath("cc"); err != nil {
		t.Skip("C のコンパイラがないと、go は cgo のファイルを対象から外す")
	}

	t.Setenv("GOFLAGS", "-trimpath")

	files := map[string]string{
		"go.mod": goMod,
		"c.go": `package app

// static int one(void) { return 1; }
import "C"

func One() int { return int(C.one()) }
`,
	}

	for _, dir := range []string{writeModule(t, files), writeModule(t, files)} {
		got, err := Load(t.Context(), dir, nil)
		if err != nil {
			t.Fatal(err)
		}

		assertSame(t, "functions", withoutDigests(got.Functions), []domain.Function{
			{FullName: "example.com/app.One", Name: "One", File: "c.go", StartLine: 6, EndLine: 6},
		})
	}
}

func TestLoadCgoUses(t *testing.T) {
	t.Parallel()

	if _, err := exec.LookPath("cc"); err != nil {
		t.Skip("C のコンパイラがないと、go は cgo のファイルを対象から外す")
	}

	dir := writeModule(t, map[string]string{
		"go.mod": goMod,
		"c.go": `package app

// static int one(void) { return 1; }
import "C"

import "fmt"

// One calls C.
func One() int {
	fmt.Print(limit)

	return int(C.one())
}
`,
		"limit.go": `package app

const limit = 1

var _ = One
`,
		"c_test.go": `package app

func inside() { One() }
`,
		"outside_test.go": `package app_test

import "example.com/app/user"

func outside() { user.Two() }
`,
		"user/c.go": `package user

// static int two(void) { return 2; }
import "C"

import "example.com/app"

func Two() int { return app.One() + int(C.two()) }
`,
	})

	got, err := Load(t.Context(), dir, nil)
	if err != nil {
		t.Fatal(err)
	}

	assertSame(t, "imports", got.Imports, []domain.Import{
		{File: "c.go", Package: "C", Line: 4},
		{File: "c.go", Package: "fmt", Line: 6},
		{File: "outside_test.go", Package: "example.com/app/user", Line: 3},
		{File: "user/c.go", Package: "C", Line: 4},
		{File: "user/c.go", Package: "example.com/app", Line: 6},
	})
	assertSame(t, "uses", got.Uses, []domain.Use{
		{File: "c.go", UsedFile: "limit.go"},
		{File: "c_test.go", UsedFile: "c.go"},
		{File: "limit.go", UsedFile: "c.go"},
		{File: "outside_test.go", UsedFile: "user/c.go"},
		{File: "user/c.go", UsedFile: "c.go"},
	})
	// MAP-11。cgo のファイルは、型を調べた構文木が写しで行と列がずれるので、名前も定義も Refs に入れない
	assertSame(t, "refs", refLines(got), nil)
}

func TestLoadMissing(t *testing.T) {
	t.Parallel()

	parent := writeModule(t, map[string]string{"go.mod": goMod, "child/a.go": "package child\n"})

	tests := []struct {
		name string
		dir  string
		want error
	}{
		{"go.mod がない", writeModule(t, map[string]string{"a.go": "package a\n"}), domain.ErrNoGoMod},
		{"go.mod が親のフォルダにだけある", filepath.Join(parent, "child"), domain.ErrNoGoMod},
		{"フォルダがない", filepath.Join(parent, "none"), fs.ErrNotExist},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := Load(t.Context(), tc.dir, nil)
			if got != nil || !errors.Is(err, tc.want) {
				t.Errorf("Load() = %v, %v, want %v", got, err, tc.want)
			}
		})
	}
}

// PRJ-14。Go がなければ、go.mod を確かめた後で、Go がないことを返す。
func TestLoadWithoutGo(t *testing.T) {
	t.Setenv("PATH", t.TempDir())

	got, err := Load(t.Context(), writeModule(t, map[string]string{"go.mod": goMod, "a.go": "package a\n"}), nil)
	if got != nil || !errors.Is(err, domain.ErrNoGo) {
		t.Errorf("Load() = %v, %v, want %v", got, err, domain.ErrNoGo)
	}

	got, err = Load(t.Context(), writeModule(t, map[string]string{"a.go": "package a\n"}), nil)
	if got != nil || !errors.Is(err, domain.ErrNoGoMod) {
		t.Errorf("Load() without go.mod = %v, %v, want %v", got, err, domain.ErrNoGoMod)
	}
}

func TestLoadUnreadable(t *testing.T) {
	t.Parallel()

	const (
		app  = "example.com/app"
		body = "package b\n\nfunc B() {}\n"
	)

	tests := []struct {
		name  string
		files map[string]string
		want  domain.Unreadable
		rest  []string
	}{
		{
			"構文が壊れている",
			map[string]string{
				"b/b.go": "package b\n\nfunc B() { leaked extra }\n",
				"b/c.go": "package b\n\ntype C int\n",
			},
			domain.Unreadable{Package: app + "/b", Reason: domain.ReasonSyntax, File: "b/b.go", Line: 3},
			nil,
		},
		{
			"package の行が壊れている",
			map[string]string{"b/b.go": "leaked b\n"},
			domain.Unreadable{Package: app + "/b", Reason: domain.ReasonSyntax, File: "b/b.go", Line: 1},
			nil,
		},
		{
			"型が合わず、テストは正しい",
			map[string]string{
				"b/b.go":       "package b\n\nvar x int = \"leaked\"\n",
				"b/b_test.go":  "package b\n\nfunc in() {}\n",
				"b/bx_test.go": "package b_test\n\nfunc out() {}\n",
			},
			domain.Unreadable{Package: app + "/b", Reason: domain.ReasonType, File: "b/b.go", Line: 3},
			nil,
		},
		{
			"import したパッケージがない",
			map[string]string{"b/b.go": "package b\n\nimport _ \"example.com/leaked\"\n"},
			domain.Unreadable{Package: app + "/b", Reason: domain.ReasonType, File: "b/b.go", Line: 3},
			nil,
		},
		{
			"埋め込むファイルがない",
			map[string]string{"b/b.go": "package b\n\nimport _ \"embed\"\n\n//go:embed leaked\nvar s string\n"},
			domain.Unreadable{Package: app + "/b", Reason: domain.ReasonList, File: "b/b.go", Line: 5},
			nil,
		},
		{
			"埋め込むファイルがなく、その名前がテストのファイルと同じ形",
			map[string]string{"b/b.go": "package b\n\nimport _ \"embed\"\n\n//go:embed leaked_test.go\nvar s string\n"},
			domain.Unreadable{Package: app + "/b", Reason: domain.ReasonList, File: "b/b.go", Line: 5},
			nil,
		},
		{
			"go の文の中だけに、テストのファイルと同じ形の名前がある",
			map[string]string{
				"b/b.go": "package b\n\nimport _ \"embed\"\n\n//go:embed \"leaked_test.go\nvar s string\n",
			},
			domain.Unreadable{Package: app + "/b", Reason: domain.ReasonList},
			nil,
		},
		{
			"誤りの場所が //line でほかの名前になっている",
			map[string]string{"b/b.go": "//line leaked.y:9\npackage b\n\nvar x int = \"\"\n"},
			domain.Unreadable{Package: app + "/b", Reason: domain.ReasonType},
			nil,
		},
		{
			"テストだけが壊れている",
			map[string]string{"b/b.go": body, "b/b_test.go": "package b\n\nfunc b() { leaked( }\n"},
			domain.Unreadable{
				Package: app + "/b", Test: true, Reason: domain.ReasonSyntax, File: "b/b_test.go", Line: 3,
			},
			[]string{"b/b.go"},
		},
		{
			"テストの package の行だけが壊れている",
			map[string]string{"b/b.go": body, "b/b_test.go": "leaked b\n"},
			domain.Unreadable{
				Package: app + "/b", Test: true, Reason: domain.ReasonSyntax, File: "b/b_test.go", Line: 1,
			},
			[]string{"b/b.go"},
		},
		{
			"テストのパッケージの名前だけが違う",
			map[string]string{"b/b.go": body, "b/b_test.go": "package leaked\n"},
			domain.Unreadable{
				Package: app + "/b", Test: true, Reason: domain.ReasonType, File: "b/b_test.go", Line: 1,
			},
			[]string{"b/b.go"},
		},
		{
			"テストの import のパスだけが正しくない",
			map[string]string{"b/b.go": body, "b/b_test.go": "package b\n\nimport _ \"lea ked\"\n"},
			domain.Unreadable{
				Package: app + "/b", Test: true, Reason: domain.ReasonType, File: "b/b_test.go", Line: 3,
			},
			[]string{"b/b.go"},
		},
		{
			"テストだけが cgo を使っている",
			map[string]string{"b/b.go": body, "b/b_test.go": "package b\n\nimport \"C\"\n"},
			domain.Unreadable{
				Package: app + "/b", Test: true, Reason: domain.ReasonType, File: "b/b_test.go", Line: 3,
			},
			[]string{"b/b.go"},
		},
		{
			"外部テストだけが壊れている",
			map[string]string{
				"b/b.go":       body,
				"b/b_test.go":  "package b\n\nfunc in() {}\n",
				"b/bx_test.go": "package b_test\n\nvar x int = \"leaked\"\n",
			},
			domain.Unreadable{
				Package: app + "/b", Test: true, Reason: domain.ReasonType, File: "b/bx_test.go", Line: 3,
			},
			[]string{"b/b.go", "b/b_test.go"},
		},
		{
			"フォルダの名前に空白があり、空白の前が同じ名前のフォルダは正しい",
			map[string]string{"b/b.go": body, "b d/b.go": "package b\n"},
			domain.Unreadable{Package: app + "/b d", Reason: domain.ReasonList},
			[]string{"b/b.go"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			files := map[string]string{"go.mod": goMod, "a/a.go": "package a\n\nfunc A() {}\n"}
			maps.Copy(files, tc.files)

			got, err := Load(t.Context(), writeModule(t, files), nil)
			if err != nil {
				t.Fatal(err)
			}

			want := append([]string{"a/a.go"}, tc.rest...)

			assertSame(t, "unreadable", got.Unreadable, []domain.Unreadable{tc.want})
			assertSame(t, "files", filesOf(got), want)

			for _, fn := range got.Functions {
				if !slices.Contains(want, fn.File) {
					t.Errorf("function %s is in the unreadable file %s", fn.FullName, fn.File)
				}
			}

			if len(got.Types) > 0 || len(got.Imports) > 0 {
				t.Errorf("Load() has the types %v and the imports %v of the unreadable package", got.Types, got.Imports)
			}
		})
	}
}

func TestLoadUsesUnreadable(t *testing.T) {
	t.Parallel()

	const app = "example.com/app"

	dir := writeModule(t, map[string]string{
		"go.mod": goMod,
		"b/b.go": "package b\n\ntype W struct{ missing }\n\nfunc B() {}\n",
		"good/good.go": `package good

import "example.com/app/b"

func Good() b.W {
	b.B()

	return b.W{}
}
`,
		"next/next.go": `package next

import "example.com/app/good"

func Next() { good.Good().Run() }
`,
		"last/last.go": `package last

import "example.com/app/next"

func Last() { next.Next() }
`,
	})

	got, err := Load(t.Context(), dir, nil)
	if err != nil {
		t.Fatal(err)
	}

	assertSame(t, "unreadable", got.Unreadable, []domain.Unreadable{
		{Package: app + "/b", Reason: domain.ReasonType, File: "b/b.go", Line: 3},
		{Package: app + "/next", Reason: domain.ReasonType, File: "next/next.go", Line: 5, Cause: app + "/b"},
	})
	assertSame(t, "files", filesOf(got), []string{"good/good.go", "last/last.go"})
	assertSame(t, "imports", got.Imports, []domain.Import{
		{File: "good/good.go", Package: app + "/b", Line: 3},
		{File: "last/last.go", Package: app + "/next", Line: 3},
	})
	assertSame(t, "uses", got.Uses, nil)
}

func TestLoadTestUsesUnreadable(t *testing.T) {
	t.Parallel()

	const (
		app    = "example.com/app"
		b      = "package b\n\ntype W struct{ missing }\n"
		a      = "package a\n\nimport \"example.com/app/b\"\n\nfunc A() b.W { return b.W{} }\n"
		inside = "package a\n\nfunc in() { A().Run() }\n"
		out    = "package a_test\n\nimport \"example.com/app/a\"\n\nfunc out() { a.A().Run() }\n"
	)

	broken := domain.Unreadable{Package: app + "/b", Reason: domain.ReasonType, File: "b/b.go", Line: 3}

	tests := []struct {
		name  string
		files map[string]string
		want  []domain.Unreadable
	}{
		{
			"外部テストが、本体を通して使う",
			map[string]string{"b/b.go": b, "a/a.go": a, "a/ax_test.go": out},
			[]domain.Unreadable{
				{
					Package: app + "/a", Test: true, Reason: domain.ReasonType,
					File: "a/ax_test.go", Line: 5, Cause: app + "/b",
				},
				broken,
			},
		},
		{
			"内部テストが使う",
			map[string]string{"b/b.go": b, "a/a.go": a, "a/a_test.go": inside},
			[]domain.Unreadable{
				{
					Package: app + "/a", Test: true, Reason: domain.ReasonType,
					File: "a/a_test.go", Line: 3, Cause: app + "/b",
				},
				broken,
			},
		},
		{
			"外部テストが、内部テストと合わせた本体を通して使う",
			map[string]string{
				"b/b.go": b, "a/a.go": a, "a/ax_test.go": out,
				"a/a_test.go": "package a\n\nimport _ \"embed\"\n\n//go:embed leaked\nvar s string\n",
			},
			[]domain.Unreadable{
				{
					Package: app + "/a", Test: true, Reason: domain.ReasonType,
					File: "a/ax_test.go", Line: 5, Cause: app + "/b",
				},
				broken,
			},
		},
		{
			"外部テストが自分で壊れていて、使う内部テストも壊れている",
			map[string]string{
				"a/a.go":       "package a\n",
				"a/a_test.go":  "package a\n\nimport _ \"embed\"\n\n//go:embed leaked\nvar s string\n",
				"a/ax_test.go": "package a_test\n\nimport _ \"example.com/app/a\"\n\nvar x int = \"\"\n",
			},
			[]domain.Unreadable{
				{Package: app + "/a", Test: true, Reason: domain.ReasonType, File: "a/ax_test.go", Line: 5},
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			files := map[string]string{"go.mod": goMod}
			maps.Copy(files, tc.files)

			got, err := Load(t.Context(), writeModule(t, files), nil)
			if err != nil {
				t.Fatal(err)
			}

			assertSame(t, "unreadable", got.Unreadable, tc.want)
		})
	}
}

func TestLoadAllUnreadable(t *testing.T) {
	t.Parallel()

	got, err := Load(t.Context(), writeModule(t, map[string]string{
		"go.mod": goMod,
		"a/a.go": "",
		"b/b.go": "package b\n\nfunc B() {\n",
	}), nil)
	if err != nil {
		t.Fatal(err)
	}

	assertSame(t, "files", filesOf(got), nil)
	assertSame(t, "unreadable", got.Unreadable, []domain.Unreadable{
		{Package: "example.com/app/a", Reason: domain.ReasonSyntax, File: "a/a.go", Line: 1},
		{Package: "example.com/app/b", Reason: domain.ReasonSyntax, File: "b/b.go", Line: 3},
	})
}

func TestLoadBrokenGoMod(t *testing.T) {
	t.Parallel()

	got, err := Load(t.Context(), writeModule(t, map[string]string{
		"go.mod": goMod + "\nleaked\n",
		"a/a.go": "package a\n",
	}), nil)
	if got != nil || err == nil {
		t.Fatalf("Load() = %v, %v, want error", got, err)
	}

	if strings.Contains(err.Error(), "leaked") {
		t.Errorf("Load() error = %q, want no contents of go.mod", err)
	}
}

func TestLoadUnlistedFolder(t *testing.T) {
	t.Parallel()

	if os.Geteuid() == 0 {
		t.Skip("root は、権限のないフォルダも開ける")
	}

	tests := []struct {
		name  string
		files map[string]string
		skip  []string
	}{
		{"go.mod が 1 つ", map[string]string{"go.mod": goMod}, nil},
		{"go.mod が 1 つで、開けないフォルダを除く", map[string]string{"go.mod": goMod}, []string{"closed/"}},
		{
			"go.mod が 2 つで、開けないフォルダを除く",
			map[string]string{"a/go.mod": goMod, "b/go.mod": "module example.com/b\n"},
			[]string{"closed/"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			files := map[string]string{"a/a.go": "package a\n", "a/z/z.go": "package z\n"}
			maps.Copy(files, tc.files)

			dir := writeModule(t, files)
			if err := os.Mkdir(filepath.Join(dir, "a", "closed"), 0); err != nil {
				t.Fatal(err)
			}

			if got, err := Load(t.Context(), dir, tc.skip); got != nil || err == nil {
				t.Errorf("Load() = %v, %v, want error because z is not listed", got, err)
			}
		})
	}
}

func TestLoadKeepsGoMod(t *testing.T) {
	const modulesTxt = "# example.com/dep v0.0.0 => ../dep\n## explicit; go 1.27.0\nexample.com/dep\n" +
		"# example.com/dep => ../dep\n"

	mod := goMod + "\nreplace example.com/dep => ../dep\n"

	tests := []struct {
		name   string
		vendor map[string]string
	}{
		{"vendor がない", nil},
		{"vendor がある", map[string]string{
			"app/vendor/modules.txt":            modulesTxt,
			"app/vendor/example.com/dep/dep.go": "package dep\n",
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("GOFLAGS", "-mod=mod")

			assertNoTelemetry := watchTelemetry(t)
			defer assertNoTelemetry()

			files := map[string]string{
				"app/go.mod": mod,
				"app/a.go":   "package app\n\nimport _ \"example.com/dep\"\n",
				"dep/go.mod": "module example.com/dep\n\ngo 1.27.0\n",
				"dep/dep.go": "package dep\n",
			}
			maps.Copy(files, tc.vendor)

			dir := filepath.Join(writeModule(t, files), "app")

			loaded, err := Load(t.Context(), dir, nil)
			if err == nil && len(loaded.Unreadable) == 0 {
				t.Error("Load() without the requirement has no unreadable package")
			}

			got, err := os.ReadFile(filepath.Join(dir, "go.mod"))
			if err != nil {
				t.Fatal(err)
			}

			if string(got) != mod {
				t.Errorf("go.mod = %q, want %q", got, mod)
			}
		})
	}
}

func TestLoadVendor(t *testing.T) {
	const (
		mod        = goMod + "\nrequire example.com/dep v1.0.0\n"
		code       = "package app\n\nimport _ \"example.com/dep\"\n"
		modulesTxt = "# example.com/dep v1.0.0\n## explicit; go 1.27.0\nexample.com/dep\n"
		work       = "go 1.27.0\n\nuse ./app\n"
		dep        = "package dep\n"
		depGoMod   = "module example.com/dep\n\ngo 1.27.0\n"
		replaced   = mod + "\nreplace example.com/dep => ../dep\n"
	)

	tests := []struct {
		name  string
		files map[string]string
	}{
		{"依存が vendor にだけある", map[string]string{
			"app/go.mod": mod, "app/a.go": code,
			"app/vendor/modules.txt": modulesTxt, "app/vendor/example.com/dep/dep.go": dep,
		}},
		{"vendor が go mod vendor で作ったものではない", map[string]string{
			"app/go.mod": replaced, "app/a.go": code, "app/vendor/README": "",
			"dep/go.mod": depGoMod, "dep/dep.go": dep,
		}},
		{"go.work の下のモジュールに vendor がある", map[string]string{
			"go.work": work, "app/go.mod": replaced, "app/a.go": code,
			"dep/go.mod": depGoMod, "dep/dep.go": dep,
			"app/vendor/modules.txt": modulesTxt, "app/vendor/example.com/dep/dep.go": dep,
		}},
		{"依存が go.work の隣の vendor にだけある", map[string]string{
			"go.work": work, "app/go.mod": mod, "app/a.go": code, "app/vendor/README": "",
			"vendor/modules.txt": "## workspace\n" + modulesTxt, "vendor/example.com/dep/dep.go": dep,
		}},
		{"依存が go.work の隣の vendor にだけあり、モジュールに vendor がない", map[string]string{
			"go.work": work, "app/go.mod": mod, "app/a.go": code,
			"vendor/modules.txt": "## workspace\n" + modulesTxt, "vendor/example.com/dep/dep.go": dep,
		}},
		{"go.work の隣の vendor が go work vendor で作ったものではない", map[string]string{
			"go.work": work, "app/go.mod": replaced, "app/a.go": code,
			"dep/go.mod": depGoMod, "dep/dep.go": dep,
			"vendor/modules.txt": modulesTxt, "vendor/example.com/dep/dep.go": dep,
		}},
	}
	for _, goflags := range []string{"", "-mod=mod"} {
		for _, tc := range tests {
			t.Run(tc.name+" GOFLAGS="+goflags, func(t *testing.T) {
				t.Setenv("GOFLAGS", goflags)

				got, err := Load(t.Context(), filepath.Join(writeModule(t, tc.files), "app"), nil)
				if err != nil {
					t.Fatal(err)
				}

				assertSame(t, "unreadable", got.Unreadable, nil)
			})
		}
	}
}

func TestLoadSkip(t *testing.T) {
	t.Parallel()

	all := []string{".", "db", "dbx", "internal/db", "internal/db/sub", "internal/dbx", "x/internal/db"}

	files := map[string]string{"go.mod": goMod}
	for _, dir := range all {
		files[dir+"/a.go"] = "package a\n"
	}

	root := writeModule(t, files)

	tests := []struct {
		name string
		skip string
		want []string
	}{
		{"名前は、どの階層のフォルダにも当たる", "db/", []string{".", "dbx", "internal/dbx"}},
		{"名前の最後に / がなくてもよい", "db", []string{".", "dbx", "internal/dbx"}},
		{"場所は、一番上から数える", "internal/db/", []string{".", "db", "dbx", "internal/dbx", "x/internal/db"}},
		{"場所の最後に / がなくてもよい", "internal/db", []string{".", "db", "dbx", "internal/dbx", "x/internal/db"}},
		{
			"先頭に / があれば、一番上のフォルダにだけ当たる", "/db",
			[]string{".", "dbx", "internal/db", "internal/db/sub", "internal/dbx", "x/internal/db"},
		},
		{
			"先頭に ./ がある名前は、一番上のフォルダにだけ当たる", "./db",
			[]string{".", "dbx", "internal/db", "internal/db/sub", "internal/dbx", "x/internal/db"},
		},
		{"先頭に ./ がある場所も、一番上から数える", "./internal/db/", []string{".", "db", "dbx", "internal/dbx", "x/internal/db"}},
		{"空の指定は、何も除かない", "", all},
		{"/ だけの指定は、何も除かない", "/", all},
		{". だけの指定は、何も除かない", ".", all},
		{"外を指す指定は、何も除かない", "../db", all},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := Load(t.Context(), root, []string{"none/", tc.skip})
			if err != nil {
				t.Fatal(err)
			}

			var dirs []string
			for _, pkg := range got.Packages {
				dirs = append(dirs, pkg.Dir)
			}

			assertSame(t, "folders", dirs, tc.want)
		})
	}
}

// SET-03。テストを解析しなければ、テストのファイルも、テストの関数も、テストからの呼び出しも結果に入らない
func TestLoadSkipTests(t *testing.T) {
	t.Parallel()

	root := writeModule(t, map[string]string{
		"go.mod":    goMod,
		"a.go":      "package a\n\nfunc F() {}\n",
		"a_test.go": "package a\n\nimport \"testing\"\n\nfunc TestF(t *testing.T) { F() }\n",
	})

	for _, tc := range []struct {
		skipTests bool
		want      []string
	}{
		{false, []string{"a.go", "a_test.go"}},
		{true, []string{"a.go"}},
	} {
		got, err := LoadWithProgress(t.Context(), root, domain.Scope{SkipTests: tc.skipTests}, func(domain.Progress) {})
		if err != nil {
			t.Fatal(err)
		}

		var files []string
		for _, f := range got.Files {
			files = append(files, f.Path)
		}

		assertSame(t, fmt.Sprintf("files with SkipTests %v", tc.skipTests), files, tc.want)

		if tc.skipTests && (slices.ContainsFunc(got.Functions, domain.Function.IsTest) || len(got.Calls) != 0) {
			t.Errorf("functions = %v, calls = %v, want no tests", got.Functions, got.Calls)
		}
	}
}

// テストを解析しなければ、テストのファイルが壊れていても、読めなかったものに入れない。入れると、毎回解析し直す（ANA-17）
func TestLoadSkipTestsIgnoresBrokenTests(t *testing.T) {
	t.Parallel()

	// go は、名前の順で最初のファイルからパッケージの名前を決めるので、違う名前のテストのファイルが先の場合も確かめる
	for _, test := range []map[string]string{
		{"a.go": "package a\n", "b_test.go": "package b\n"},
		{"z.go": "package a\n", "b_test.go": "package b\n"},
		{"z.go": "package a\n", "b_test.go": "package a\n\nfunc {\n"},
		{"z.go": "package a\n", "b_test.go": "package a\n\nimport \"C\"\n"},
	} {
		test["go.mod"] = goMod
		root := writeModule(t, test)

		got, err := LoadWithProgress(t.Context(), root, domain.Scope{SkipTests: true}, func(domain.Progress) {})
		if err != nil {
			t.Fatal(err)
		}

		if len(got.Unreadable) != 0 || len(got.Files) != 1 || strings.HasSuffix(got.Files[0].Path, "_test.go") {
			t.Errorf("files = %v, unreadable = %v, want one file and nothing unreadable", got.Files, got.Unreadable)
		}
	}
}

func TestLoadSkipContents(t *testing.T) {
	t.Parallel()

	dir := writeModule(t, map[string]string{
		"go.mod": goMod,
		"a/one/one.go": `package one

import "example.com/app/b/one"

func A() { one.B() }
`,
		"a/two/two.go": `package two

func A() {}
`,
		"b/one/one.go": `package one

type T struct{}

func B() {}

var broken int = ""
`,
		"b/one/one_test.go": `package one_test

import "example.com/app/a/two"

func test() { two.A() }
`,
		"b/two/two.go": `package two

import "example.com/app/a/two"

func B() { two.A() }
`,
		"b/one/unused/unused.go": "package unused\n\nvar broken int = \"\"\n",
		"b/one/s p/sp.go":        "package sp\n",
	})

	got, err := Load(t.Context(), dir, []string{"b/one/"})
	if err != nil {
		t.Fatal(err)
	}

	const app = "example.com/app"

	assertSame(t, "unreadable", got.Unreadable, []domain.Unreadable{
		{Package: app + "/b/one", Reason: domain.ReasonType, File: "b/one/one.go", Line: 7, Skipped: true},
	})
	assertSame(t, "packages", got.Packages, []domain.Package{
		{Path: app + "/a/one", Dir: "a/one"},
		{Path: app + "/a/two", Dir: "a/two"},
		{Path: app + "/b/two", Dir: "b/two"},
	})
	assertSame(t, "files", got.Files, []domain.File{
		{Path: "a/one/one.go", Package: app + "/a/one"},
		{Path: "a/two/two.go", Package: app + "/a/two"},
		{Path: "b/two/two.go", Package: app + "/b/two"},
	})
	assertSame(t, "functions", withoutDigests(got.Functions), []domain.Function{
		{FullName: app + "/a/one.A", Name: "A", File: "a/one/one.go", StartLine: 5, EndLine: 5},
		{FullName: app + "/a/two.A", Name: "A", File: "a/two/two.go", StartLine: 3, EndLine: 3},
		{FullName: app + "/b/two.B", Name: "B", File: "b/two/two.go", StartLine: 5, EndLine: 5},
	})
	assertSame(t, "types", got.Types, nil)
	assertSame(t, "imports", got.Imports, []domain.Import{
		{File: "a/one/one.go", Package: app + "/b/one", Line: 3},
		{File: "b/two/two.go", Package: app + "/a/two", Line: 3},
	})
	assertSame(t, "uses", got.Uses, []domain.Use{
		{File: "b/two/two.go", UsedFile: "a/two/two.go"},
	})
	assertSame(t, "calls", got.Calls, []domain.Call{
		{
			Caller: app + "/b/two.B",
			Callee: app + "/a/two.A",
			File:   "b/two/two.go",
			Line:   5,
			Order:  1,
			Kind:   domain.CallDirect,
		},
	})

	if cycles := domain.FolderCycles(got); len(cycles) > 0 {
		t.Errorf("FolderCycles() = %v, want none", cycles)
	}
}

func TestLoadSkipUnlistable(t *testing.T) {
	t.Parallel()

	const app = "example.com/testdata/app"

	dir := writeModule(t, map[string]string{
		"go.mod":   "module " + app + "\n\ngo 1.27.0\n",
		"b d/b.go": "package b\n",
	})

	listed := []domain.Unreadable{{Package: app + "/b d", Reason: domain.ReasonList}}

	tests := []struct {
		name string
		skip []string
		want []domain.Unreadable
	}{
		{"モジュールの名前の一部には当たらない", domain.DefaultSkippedFolders(), listed},
		{"一番上からの場所で除ける", []string{"/b d"}, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := Load(t.Context(), dir, tc.skip)
			if err != nil {
				t.Fatal(err)
			}

			assertSame(t, "unreadable", got.Unreadable, tc.want)
		})
	}
}

// DIF-11。解析した中身の指紋は、行がずれても変わらず、中身を変えると変わる
func TestLoadDigestsFunctionBodies(t *testing.T) {
	t.Parallel()

	digests := func(code string) map[string]string {
		got, err := Load(t.Context(), writeModule(t, map[string]string{"go.mod": goMod, "a.go": code}), nil)
		if err != nil {
			t.Fatal(err)
		}

		found := map[string]string{}
		for _, fn := range got.Functions {
			found[fn.Name] = fn.Digest
		}

		return found
	}

	before := digests("package app\n\nfunc Kept() int { return 1 }\n\nfunc Edited() int { return 1 }\n")
	after := digests("package app\n\n// Kept moved down.\nfunc Other() {}\n\n" +
		"func Kept() int { return 1 }\n\nfunc Edited() int { return 2 }\n")

	if sum := sha256.Sum256([]byte("func Kept() int { return 1 }")); before["Kept"] != hex.EncodeToString(sum[:]) {
		t.Errorf("Kept = %s, want the digest of its text", before["Kept"])
	}

	if after["Kept"] != before["Kept"] {
		t.Errorf("Kept after moving = %s, want %s", after["Kept"], before["Kept"])
	}

	if after["Edited"] == before["Edited"] {
		t.Errorf("Edited after editing = %s, want another digest", after["Edited"])
	}
}

// DIF-11。確認する場所の指紋は、変更した関数を通って届く関数と、前のコードの段で並ぶ関数が後のコードで届く関数の、
// 中身が変わると変わる
func TestLoadDigestsWhatPlacesReach(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct{ before, after string }{
		"through the changed function": {
			"package app\n\nfunc H() int { return 10 }\n\n" +
				"func C() int { return H() + 1 }\n\nfunc A() int { return C() }\n",
			"package app\n\nfunc H() int { return 10 }\n\n" +
				"func C() int { return H() + 2 }\n\nfunc A() int { return C() }\n",
		},
		"in the code after": {
			"package app\n\ntype Runner interface {\n\tRun() int\n\tTag() string\n}\n\ntype S1 struct{}\n\n" +
				"func (S1) Run() int { return 1 }\nfunc (S1) Tag() string { return \"s1\" }\n\ntype S2 struct{}\n\n" +
				"func (S2) Run() int { return H() }\nfunc (S2) Other() {}\n\nfunc H() int { return 10 }\n\n" +
				"func A(r Runner) int { return r.Run() }\n\nfunc Use() int { return A(S1{}) }\n",
			"package app\n\ntype Runner interface {\n\tRun() int\n\tTag() string\n}\n\ntype S1 struct{}\n\n" +
				"func (S1) Gone() {}\nfunc (S1) Tag() string { return \"s1\" }\n\ntype S2 struct{}\n\n" +
				"func (S2) Run() int { return H() }\nfunc (S2) Tag() string { return \"s2\" }\n\n" +
				"func H() int { return 10 }\n\n" +
				"func A(r Runner) int { return r.Run() }\n\nfunc Use() int { return A(S2{}) }\n",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			edited := strings.Replace(tc.after, "return 10", "return 99", 1)
			if first, second := digestOfA(t, tc.before, tc.after), digestOfA(t, tc.before, edited); first == second {
				t.Errorf("A after editing H = %s, want another digest", second)
			}
		})
	}
}

// digestOfA は、before から after への変更で、確認する場所の A の指紋を返す。before と after は、同じ行の数にする。
func digestOfA(t *testing.T, before, after string) string {
	t.Helper()

	var analyses []*domain.Analysis

	for _, code := range []string{before, after} {
		a, err := Load(t.Context(), writeModule(t, map[string]string{"go.mod": goMod, "a.go": code}), nil)
		if err != nil {
			t.Fatal(err)
		}

		analyses = append(analyses, a)
	}

	file := domain.ChangedFile{Path: "a.go", Status: domain.ChangeModified}
	olds, news := strings.Split(before, "\n"), strings.Split(after, "\n")

	for i := range olds {
		if olds[i] != news[i] {
			lines := domain.LineRange{Start: i + 1, Count: 1}
			file.Lines = append(file.Lines, domain.LineChange{Old: lines, New: lines})
		}
	}

	review := domain.ReviewOf(domain.Changes{Files: []domain.ChangedFile{file}}, analyses[0], analyses[1], 0)
	for _, place := range review.Places {
		if place.Name == "A" {
			return place.Digest
		}
	}

	t.Fatalf("A is not a place: %+v", review.Places)

	return ""
}

func filesOf(a *domain.Analysis) []string {
	var found []string
	for _, file := range a.Files {
		found = append(found, file.Path)
	}

	return found
}

func importsOf(a *domain.Analysis, pkg domain.Package, test, inside bool) []string {
	var found []string

	for _, imp := range a.Imports {
		if filepath.ToSlash(filepath.Dir(imp.File)) == pkg.Dir &&
			strings.HasSuffix(imp.File, "_test.go") == test &&
			strings.HasPrefix(imp.Package, "shop-api/") == inside {
			found = append(found, imp.Package)
		}
	}

	slices.Sort(found)

	return slices.Compact(found)
}

func withoutDigests(functions []domain.Function) []domain.Function {
	found := slices.Clone(functions)
	for i := range found {
		found[i].Digest = ""
	}

	return found
}

func writeModule(tb testing.TB, files map[string]string) string {
	tb.Helper()

	dir := tb.TempDir()

	for name, content := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			tb.Fatal(err)
		}

		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			tb.Fatal(err)
		}
	}

	return dir
}

// othersOf は、imports から path を除く。外部テストパッケージは、確かめる相手を import するので、testImports に自分が入る。
func othersOf(path string, imports []string) []string {
	var others []string

	for _, imp := range imports {
		if imp != path {
			others = append(others, imp)
		}
	}

	return others
}

// describe は、比べられない値を、比べられる文字にする。
func describe[T any](values []T) []string {
	described := make([]string, len(values))
	for i, v := range values {
		described[i] = fmt.Sprintf("%+v", v)
	}

	return described
}

func assertSame[T comparable](t *testing.T, name string, got, want []T) {
	t.Helper()

	if slices.Equal(got, want) {
		return
	}

	t.Errorf("%s: got %d, want %d", name, len(got), len(want))

	for _, v := range got {
		if !slices.Contains(want, v) {
			t.Errorf("%s: unexpected %+v", name, v)
		}
	}

	for _, v := range want {
		if !slices.Contains(got, v) {
			t.Errorf("%s: missing %+v", name, v)
		}
	}
}

// DIR-02。ファイルごとの関数の数は、expected.json の functions を数えたもの。
// MAP-14。使われている数は、uses で、そのファイルを使うテスト以外のファイルを数えたもの。
func assertFileSizes(
	t *testing.T, got *domain.Analysis, files []string, functions []domain.Function, uses []domain.Use,
) {
	t.Helper()

	want := make([]string, len(files))
	for i, path := range files {
		count := len(
			slices.DeleteFunc(slices.Clone(functions), func(fn domain.Function) bool { return fn.File != path }),
		)
		users := len(slices.DeleteFunc(slices.Clone(uses), func(use domain.Use) bool {
			return use.UsedFile != path || strings.HasSuffix(use.File, "_test.go")
		}))
		want[i] = fmt.Sprintf("%s %d %d", path, count, users)
	}

	var sizes []string
	for _, size := range domain.FileSizesOf(got) {
		sizes = append(sizes, fmt.Sprintf("%s %d %d", size.File.Path, size.Functions, size.Users))
	}

	assertSame(t, "file sizes", sizes, want)
}

type hotspotCase struct {
	Path    string
	Users   int
	Changes int
	Tested  bool
	Score   float64
}

func assertHotspots(t *testing.T, got *domain.Analysis, want []hotspotCase) {
	t.Helper()

	changes := map[string]int{}
	for _, hotspot := range want {
		changes[hotspot.Path] = hotspot.Changes
	}

	var hotspots []hotspotCase
	for _, h := range domain.HotspotsOf(got, changes) {
		hotspots = append(hotspots, hotspotCase{h.Path, h.Users, h.Changes, h.Tested, h.Score()})
	}

	assertSame(t, "hotspots", hotspots, want)
}

type ruleCase struct {
	Name       string
	Checked    int
	Matched    int
	Used       []string
	Violations []ruleViolationCase
}

type ruleViolationCase struct {
	Dir      string
	Imported string
	File     string
	Line     int
}

// RUL-02。sample の atlas.yml は、要件定義書の 7 章の例と同じ（atlasyml のテストで確かめる）。
func assertRules(t *testing.T, got *domain.Analysis, want []ruleCase) {
	t.Helper()

	results := domain.CheckRules(got, domain.RuleFile{
		Layers: [][]string{
			{"cmd/api"},
			{"internal/handler"},
			{"internal/order"},
			{"internal/auth", "internal/payment", "internal/db"},
			{"internal/model"},
		},
		Rules: []domain.Rule{
			{Name: "下の層から上の層を使わない", Kind: domain.RuleLayerOrder},
			{
				Name: "handler は db を直接使わない",
				Kind: domain.RuleDeny,
				Deny: domain.Deny{
					From: domain.FolderPattern{Folder: "internal/handler"},
					To:   domain.FolderPattern{Folder: "internal/db"},
				},
			},
			{
				Name: "model はほかの internal を使わない",
				Kind: domain.RuleDeny,
				Deny: domain.Deny{
					From: domain.FolderPattern{Folder: "internal/model"},
					To:   domain.FolderPattern{Folder: "internal", Below: true},
				},
			},
			{Name: "どのパッケージにもテストを置く", Kind: domain.RuleHasTest},
		},
	})

	if len(results) != len(want) {
		t.Fatalf("rules: got %d, want %d", len(results), len(want))
	}

	for i, result := range results {
		if result.Rule.Name != want[i].Name || result.Unchecked {
			t.Errorf("rule %d: got %q (unchecked %v), want %q", i, result.Rule.Name, result.Unchecked, want[i].Name)
		}

		if result.Checked != want[i].Checked {
			t.Errorf("checked by %s: got %d, want %d", want[i].Name, result.Checked, want[i].Checked)
		}

		if result.Matched != want[i].Matched {
			t.Errorf("matched by %s: got %d, want %d", want[i].Name, result.Matched, want[i].Matched)
		}

		var used []string
		for _, pkg := range result.Used {
			used = append(used, pkg.Dir)
		}

		assertSame(t, "used by "+want[i].Name, used, want[i].Used)

		var violations []ruleViolationCase
		for _, v := range result.Violations {
			violations = append(violations, ruleViolationCase{v.Package.Dir, v.Imported.Dir, v.File, v.Line})
		}

		assertSame(t, "violations of "+want[i].Name, violations, want[i].Violations)
	}
}

// HOT-08。テストのファイルは注意するファイルに出ないので、答えを書かない。答えのファイルは、uses のキーで決まるので書かない。
func assertNameUses(t *testing.T, got *domain.Analysis, fields []domain.Field, uses map[string][]domain.NameUse) {
	t.Helper()

	if !reflect.DeepEqual(got.Fields, fields) {
		t.Errorf("fields = %+v, want %+v", got.Fields, fields)
	}

	for _, file := range got.Files {
		if file.IsTest() {
			continue
		}

		want := slices.Clone(uses[file.Path])
		for i := range want {
			want[i].File = file.Path
		}

		assertSame(t, "name uses of "+file.Path, domain.NameUsesOf(got, file.Path), want)
	}
}

type entryStepsCase struct {
	Entry string
	Steps []domain.EntryStep
}

func assertEntrySteps(t *testing.T, got *domain.Analysis, want []entryStepsCase) {
	t.Helper()

	var entries []string
	for _, entry := range got.Entries {
		entries = append(entries, entry.Method+" "+entry.Path)
	}

	for _, steps := range want {
		i := slices.Index(entries, steps.Entry)
		if i < 0 {
			t.Errorf("entry steps: unknown entry %s", steps.Entry)

			continue
		}

		assertSame(t, "entry steps of "+steps.Entry, domain.EntrySteps(got, got.Entries[i]), steps.Steps)
	}

	if len(want) != len(got.Entries) {
		t.Errorf("entry steps: got %d entries, want %d", len(got.Entries), len(want))
	}
}
