package gosource

import (
	"archive/zip"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

func TestLoadModules(t *testing.T) {
	const app = "module example.com/app\n\ngo 1.27.0\n"

	code := map[string]string{
		"lib/go.mod": "module example.com/lib\n\ngo 1.26.0\n",
		"lib/lib.go": `package lib

type Store interface{ Save() }

func Run(s Store) { s.Save() }
`,
		"app/main.go": `package main

import "example.com/lib"

type db struct{}

func (db) Save() {}

func main() { lib.Run(db{}) }
`,
		"lib/tools/go.mod": "module example.com/tools\n\ngo 1.27.0\n",
		"lib/tools/tools.go": `package tools

import "example.com/lib"

func Use(s lib.Store) { lib.Run(s) }
`,
	}

	tests := []struct {
		name  string
		files map[string]string
	}{
		{"つなぐものがない", map[string]string{"app/go.mod": app}},
		{"replace でつなぐ", map[string]string{
			"app/go.mod": app + "require example.com/lib v0.0.0\nreplace example.com/lib => ../lib\n",
		}},
		{"公開していない版を require し、外の依存もある", map[string]string{
			"app/go.mod": app + "require (\n\texample.com/lib v0.1.0\n\texample.com/dep v1.0.0\n)\n" +
				"replace example.com/dep => ./testdata/dep\n",
			"app/dep.go":              "package main\n\nimport _ \"example.com/dep\"\n",
			"app/testdata/dep/go.mod": "module example.com/dep\n\ngo 1.27.0\n",
			"app/testdata/dep/dep.go": "package dep\n",
		}},
		{"go.work が全部を含む", map[string]string{
			"app/go.mod": app, "go.work": "go 1.27.0\n\nuse (\n\t./app\n\t./lib\n\t./lib/tools\n)\n",
		}},
		{"go.work が一部だけを含み、replace と低い go の版を持つ", map[string]string{
			"app/go.mod":        app + "require example.com/dep v1.0.0\n",
			"app/dep.go":        "package main\n\nimport _ \"example.com/dep\"\n",
			"testdata/d/go.mod": "module example.com/dep\n",
			"testdata/d/dep.go": "package dep\n",
			"go.work": "go 1.26.0\n\nuse ./lib\n\nreplace example.com/dep => ./testdata/d\n\n" +
				"replace example.com/app => ./app\n",
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("GOPROXY", "off")
			t.Setenv("GOFLAGS", "-mod=mod")

			temp := t.TempDir()
			t.Setenv("TMPDIR", temp)

			files := maps.Clone(code)
			maps.Copy(files, tc.files)

			dir := writeModule(t, files)
			before := contents(t, dir)

			got, err := Load(t.Context(), dir, domain.DefaultSkippedFolders())
			if err != nil {
				t.Fatal(err)
			}

			if after := contents(t, dir); !maps.Equal(before, after) {
				t.Errorf("folder = %v, want %v", after, before)
			}

			if left := contents(t, temp); len(left) > 0 {
				t.Errorf("temporary files = %v, want none", left)
			}

			assertSame(t, "unreadable", got.Unreadable, nil)
			assertSame(t, "packages", got.Packages, []domain.Package{
				{Path: "example.com/app", Dir: "app"},
				{Path: "example.com/lib", Dir: "lib"},
				{Path: "example.com/tools", Dir: "lib/tools"},
			})
			assertSame(t, "uses", got.Uses, []domain.Use{
				{File: "app/main.go", UsedFile: "lib/lib.go"},
				{File: "lib/tools/tools.go", UsedFile: "lib/lib.go"},
			})
			assertSame(t, "calls", got.Calls, []domain.Call{
				{
					Caller: "example.com/app.main", Callee: "example.com/lib.Run",
					File: "app/main.go", Line: 9, Order: 1, Kind: domain.CallDirect,
				},
				{
					Caller: "example.com/lib.Run", Callee: "(example.com/app.db).Save",
					File: "lib/lib.go", Line: 5, Order: 1, Kind: domain.CallInterface,
					Via: "(example.com/lib.Store).Save",
				},
				{
					Caller: "example.com/tools.Use", Callee: "example.com/lib.Run",
					File: "lib/tools/tools.go", Line: 5, Order: 1, Kind: domain.CallDirect,
				},
			})
		})
	}
}

func TestLoadGoVersion(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"ファイルを解析したモジュールのうち最も新しい版", map[string]string{
			"a/go.mod": "module example.com/a\n\ngo 1.25.0\n", "a/a.go": "package a\n",
			"b/go.mod": "module example.com/b\n\ngo 1.26.0\n", "b/b.go": "package b\n",
			"c/go.mod": "module example.com/c\n\ngo 1.27.0\n", "c/c.go": "//go:build ignore\n\npackage c\n",
			"d/go.mod": "module example.com/d\n\ngo 1.27.0\n", "d/d_test.go": "package d\n\nvar _ int = \"\"\n",
		}, "1.26.0"},
		{"go の版を書いていない", map[string]string{
			"go.mod": "module example.com/app\n", "app.go": "package app\n",
		}, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := Load(t.Context(), writeModule(t, tc.files), nil)
			if err != nil {
				t.Fatal(err)
			}

			if got.GoVersion != tc.want {
				t.Errorf("GoVersion = %q, want %q", got.GoVersion, tc.want)
			}
		})
	}
}

func TestLoadModulesSkip(t *testing.T) {
	t.Parallel()

	files := map[string]string{
		"only/top/a/go.mod": "module example.com/only\n",
		"only/top/a/p/p.go": "package p\n\nfunc\n",
		"only/top/a/q/q.go": "package q\n\nimport _ \"embed\"\n\n//go:embed none\nvar s string\n",
		"old/a/go.mod":      "module example.com/a\n",
		"old/a/p/p.go":      "package p\n",
		"old/b/go.mod":      "broken\n",
		"mark/go.mod":       "module example.com/mark\n",
		"mark/p/p.go":       "package p\n",
		"mark/out/go.mod":   "",
		"mark/out/p/p.go":   "package p\n",
		"mark/note/go.mod":  "\r\n\t// module example.com/note\n",
		"mark/note/p/p.go":  "package p\n",
	}

	for dir, path := range map[string]string{
		".": "", "a": "/first", "a/b": "/first/b", "z": "/third",
		"vendor/v": "/v", "testdata/t": "/t", "_u": "/u", ".d": "/d",
	} {
		files["all/"+dir+"/go.mod"] = "module example.com" + path + "\n\ngo 1.27.0\n"
		files["all/"+dir+"/p/p.go"] = "package p\n"
		files["all/"+dir+"/q q/q.go"] = "package q\n"
	}

	root := writeModule(t, files)

	const com = "example.com"

	tests := []struct {
		name       string
		dir        string
		skip       []string
		want       []string
		unreadable []domain.Unreadable
	}{
		{
			"go が ./... に含めないフォルダの go.mod は読まない", "all", nil,
			[]string{"p", "a/p", "a/b/p", "z/p"},
			[]domain.Unreadable{
				{Package: com + "/first/b/q q", Reason: domain.ReasonList},
				{Package: com + "/first/q q", Reason: domain.ReasonList},
				{Package: com + "/q q", Reason: domain.ReasonList},
				{Package: com + "/third/q q", Reason: domain.ReasonList},
			},
		},
		{"モジュールのフォルダを除く", "all", []string{"a/", "q q"}, []string{"p", "z/p"}, nil},
		{
			"モジュールの中のフォルダを除く", "all",
			[]string{"/a/b/p", "/a/q q", "/z/q q", "/q q"},
			[]string{"p", "a/p", "z/p"},
			[]domain.Unreadable{{Package: com + "/first/b/q q", Reason: domain.ReasonList}},
		},
		{"中身のない go.mod があるフォルダは読まない", "mark", nil, []string{"p"}, nil},
		{"壊れた go.mod も、除けば読まない", "old", []string{"b/"}, []string{"a/p"}, nil},
		{
			"1 つだけの go.mod が一番上にない", "only", nil, nil,
			[]domain.Unreadable{
				{Package: com + "/only/p", Reason: domain.ReasonSyntax, File: "top/a/p/p.go", Line: 3},
				{Package: com + "/only/q", Reason: domain.ReasonList, File: "top/a/q/q.go", Line: 5},
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := Load(t.Context(), filepath.Join(root, tc.dir), tc.skip)
			if err != nil {
				t.Fatal(err)
			}

			var dirs []string
			for _, pkg := range got.Packages {
				dirs = append(dirs, pkg.Dir)
			}

			slices.Sort(dirs)
			slices.Sort(tc.want)
			assertSame(t, "folders", dirs, tc.want)
			assertSame(t, "unreadable", got.Unreadable, tc.unreadable)
		})
	}
}

func TestLoadModulesUnjoinable(t *testing.T) {
	t.Parallel()

	const (
		a    = "module example.com/a\n\ngo 1.27.0\n"
		b    = "module example.com/b\n\ngo 1.27.0\n"
		leak = "example.com/leaked"
	)

	tests := []struct {
		name  string
		files map[string]string
		want  []string
	}{
		{
			"go.mod が壊れている",
			map[string]string{"a/go.mod": a, "b/go.mod": b + "\n" + leak + "\n"},
			[]string{"b/go.mod"},
		},
		{
			"go.mod に中身があるのに、module の行がない",
			map[string]string{"a/go.mod": a, "b/go.mod": "toolchain go1.27.0\n"},
			[]string{"b/go.mod"},
		},
		{
			"go.mod の module の名前が空",
			map[string]string{"a/go.mod": a, "b/go.mod": "module \"\"\n"},
			[]string{"b/go.mod"},
		},
		{
			"1 つだけの go.mod に、module の行がない",
			map[string]string{"b/go.mod": "go 1.27.0\n"},
			[]string{"b/go.mod"},
		},
		{
			"モジュールの名前が重なっている",
			map[string]string{"a/go.mod": "module " + leak + "\n", "b/go.mod": "module " + leak + "\n"},
			[]string{"a/go.mod", "b/go.mod"},
		},
		{
			"replace が食い違う",
			map[string]string{
				"a/go.mod": a + "replace " + leak + " => ../x\n", "b/go.mod": b + "replace " + leak + " => ../y\n",
			},
			[]string{"a/go.mod", "b/go.mod"},
		},
		{
			"go.work が決めていない版の replace が食い違う",
			map[string]string{
				"go.work":  "go 1.27.0\n\nuse (\n\t./a\n\t./b\n)\n\nreplace " + leak + " v1.0.0 => ./z\n",
				"a/go.mod": a + "require " + leak + " v1.1.0\nreplace " + leak + " v1.1.0 => ../x\n",
				"b/go.mod": b + "replace " + leak + " v1.1.0 => ../y\n",
			},
			[]string{"a/go.mod", "b/go.mod"},
		},
		{
			"手元のモジュールを、別の名前で置き換えている",
			map[string]string{"a/go.mod": a + "replace " + leak + " => ../b\n", "b/go.mod": b},
			[]string{"b/go.mod"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := Load(t.Context(), writeModule(t, tc.files), nil)
			if got != nil || err == nil {
				t.Fatalf("Load() = %v, %v, want error", got, err)
			}

			for _, name := range tc.want {
				if !strings.Contains(err.Error(), name) {
					t.Errorf("Load() error = %q, want the place %s", err, name)
				}
			}

			if strings.Contains(err.Error(), leak) {
				t.Errorf("Load() error = %q, want no contents of go.mod", err)
			}
		})
	}
}

func TestLoadModulesUnused(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		work string
		dir  string
		skip []string
		at   string
	}{
		{"除いたモジュールだけを use している", "go 1.27.0\n\nuse ./b\n", ".", []string{"b/"}, "a/"},
		{"渡したフォルダの外のモジュールだけを use している", "go 1.27.0\n\nuse ./b\n", "a", nil, ""},
		{"何も use していない", "go 1.27.0\n", ".", []string{"b/"}, "a/"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			root := writeModule(t, map[string]string{
				"go.work":  tc.work,
				"a/go.mod": "module example.com/a\n\ngo 1.27.0\n",
				"a/a.go":   "package a\n\nfunc F() { g() }\n\nfunc g() {}\n",
				"a/q/q.go": "package q\n\nimport _ \"embed\"\n\n//go:embed none\nvar s string\n",
				"b/go.mod": "module example.com/b\n\ngo 1.27.0\n",
				"b/b.go":   "package b\n",
			})
			before := contents(t, root)

			got, err := Load(t.Context(), filepath.Join(root, tc.dir), tc.skip)
			if err != nil {
				t.Fatal(err)
			}

			assertSame(t, "files", filesOf(got), []string{tc.at + "a.go"})
			assertSame(t, "calls", got.Calls, []domain.Call{{
				Caller: "example.com/a.F", Callee: "example.com/a.g",
				File: tc.at + "a.go", Line: 3, Order: 1, Kind: domain.CallDirect,
			}})
			assertSame(t, "unreadable", got.Unreadable, []domain.Unreadable{
				{Package: "example.com/a/q", Reason: domain.ReasonList, File: tc.at + "q/q.go", Line: 5},
			})

			if after := contents(t, root); !maps.Equal(before, after) {
				t.Errorf("folder = %v, want %v", after, before)
			}
		})
	}
}

func TestLoadModulesStopped(t *testing.T) {
	const (
		a     = "module example.com/a\n\ngo 1.27.0\n"
		lib   = "module example.com/lib\n\ngo 1.27.0\n"
		newer = "go 1.99999.0\n"
		need  = "\nrequire example.com/leaked v1.0.0\n"
	)

	tests := []struct {
		name  string
		files map[string]string
	}{
		{"手元の go より新しい版を書いている", map[string]string{
			"b/go.mod": "module example.com/leaked\n\n" + newer,
		}},
		{"ほかのモジュールが、止まるモジュールを require している", map[string]string{
			"a/go.mod": a + need, "b/go.mod": "module example.com/leaked\n\n" + newer,
			"a/use/use.go": "package use\n\nimport _ \"example.com/leaked\"\n",
		}},
		{"go.work も、手元の go より新しい版を書いている", map[string]string{
			"go.work": newer, "b/go.mod": "module example.com/leaked\n\n" + newer,
		}},
		{"replace の先が、手元の go より新しい版を書いている", map[string]string{
			"b/go.mod": "module example.com/b\n\ngo 1.27.0\n" + need +
				"replace example.com/leaked => ./testdata/x\n",
			"b/b.go":              "package b\n\nimport _ \"example.com/leaked\"\n",
			"b/testdata/x/go.mod": "module example.com/leaked\n\n" + newer,
			"b/testdata/x/x.go":   "package x\n",
		}},
		{"go が受け付けない名前を書いている", map[string]string{
			"b/go.mod": "module example.com/leaked/é\n",
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("GOPROXY", "off")
			t.Setenv("GOTOOLCHAIN", "local")

			assertNoTelemetry := watchTelemetry(t)
			defer assertNoTelemetry()

			files := map[string]string{
				"a/go.mod": a, "a/a.go": "package a\n",
				"b/b.go":     "package b\n",
				"lib/go.mod": lib, "lib/lib.go": "package lib\n",
			}
			maps.Copy(files, tc.files)

			dir := writeModule(t, files)

			got, err := Load(t.Context(), dir, nil)
			if got != nil || !errors.Is(err, errList) || !strings.HasSuffix(err.Error(), ": b/go.mod") {
				t.Fatalf("Load() = %v, %v, want %v with b/go.mod", got, err, errList)
			}

			if tc.files["go.work"] != "" {
				return
			}

			got, err = Load(t.Context(), dir, []string{"b/", "use/"})
			if err != nil {
				t.Fatal(err)
			}

			assertSame(t, "unreadable", got.Unreadable, nil)
			assertSame(t, "files", filesOf(got), []string{"a/a.go", "lib/lib.go"})
		})
	}
}

func TestLoadModulesReplaced(t *testing.T) {
	t.Parallel()

	const (
		lib  = "example.com/lib"
		dep  = "example.com/dep"
		use  = "go 1.27.0\n\nuse (\n\t./a\n\t./b\n)\n\n"
		fake = " => ./testdata/fake\n"
	)

	tests := []struct {
		name string
		path string
		work string
		a, b string
	}{
		{
			name: "手元のモジュールの版を書いた replace が、食い違いを決めている", path: lib,
			work: use + "use ./lib\nreplace " + lib + " v0.1.0 => ./lib\n",
			a:    "replace " + lib + " v0.1.0" + fake, b: "replace " + lib + " v0.1.0 => ./testdata/other\n",
		},
		{
			name: "手元のモジュールの require した版を、別の手元のモジュールに置き換えている", path: lib,
			work: use + "use (\n\t./lib\n\t./fork\n)\nreplace " + lib + " v0.1.0 => ./fork\n",
			a:    "require " + lib + " v0.1.0\n",
		},
		{
			name: "use していない手元のモジュールの、版のない食い違いを決めている", path: lib,
			work: use + "replace " + lib + " => ./lib\n",
			a:    "replace " + lib + fake, b: "replace " + lib + " => ./testdata/other\n",
		},
		{
			name: "use していない手元のモジュールの、版のある食い違いを決めている", path: lib,
			work: use + "replace " + lib + " => ./lib\n",
			a:    "replace " + lib + " v0.1.0" + fake, b: "replace " + lib + " v0.1.0 => ./testdata/other\n",
		},
		{
			name: "名前に v2 が付く手元のモジュールの食い違いを決めている", path: lib + "/v2",
			work: use + "replace " + lib + "/v2 => ./lib\n",
			a:    "replace " + lib + "/v2" + fake, b: "replace " + lib + "/v2 => ./testdata/other\n",
		},
		{
			name: "外の依存の版のない replace が、版のある食い違いを決めている", path: dep,
			work: use + "replace " + dep + " => ./testdata/dep\n",
			a:    "require " + dep + " v1.0.0\nreplace " + dep + " v1.0.0" + fake,
			b:    "require " + dep + " v1.0.0\nreplace " + dep + " v1.0.0 => ./testdata/other\n",
		},
		{
			name: "外の依存の版のある replace が、版のない食い違いを決めている", path: dep,
			work: use + "replace " + dep + " v1.0.0 => ./testdata/dep\n",
			a:    "require " + dep + " v1.0.0\nreplace " + dep + fake,
			b:    "require " + dep + " v1.0.0\nreplace " + dep + " => ./testdata/other\n",
		},
		{
			name: "外の依存の版のある replace が、同じ版の食い違いを決めている", path: dep,
			work: use + "replace " + dep + " v1.0.0 => ./testdata/dep\n",
			a:    "require " + dep + " v1.0.0\nreplace " + dep + " v1.0.0" + fake,
			b:    "require " + dep + " v1.0.0\nreplace " + dep + " v1.0.0 => ./testdata/other\n",
		},
		{
			name: "外の依存だけが require する手元のモジュールの版を、go.work が置き換えている", path: dep,
			work: use + "use ./lib\nreplace (\n\t" + dep + " => ./testdata/old\n\t" + lib + " v0.9.0 => ./lib\n)\n",
			a:    "require " + dep + " v1.0.0\n",
		},
		{
			name: "外の依存の、require していない版だけが食い違う", path: dep,
			work: use + "replace " + dep + " v1.0.0 => ./testdata/dep\n",
			a:    "require " + dep + " v1.0.0\nreplace " + dep + " v0.9.0" + fake,
			b:    "replace " + dep + " v0.9.0 => ./testdata/other\n",
		},
		{
			name: "手元のモジュールを指す別の名前の replace を、go.work が上書きしている", path: dep,
			work: use + "replace " + dep + " => ./testdata/dep\n",
			a:    "require " + dep + " v1.0.0\nreplace " + dep + " => ../lib\n",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			libPath := lib
			if tc.path != dep {
				libPath = tc.path
			}

			code := "package p\n\nimport p \"" + tc.path + "\"\n\nvar V int = p.V\n"
			dir := writeModule(t, map[string]string{
				"go.work":             tc.work,
				"a/go.mod":            "module example.com/a\n\ngo 1.27.0\n\n" + tc.a,
				"a/a.go":              code,
				"b/go.mod":            "module example.com/b\n\ngo 1.27.0\n\n" + tc.b,
				"b/b.go":              code,
				"lib/go.mod":          "module " + libPath + "\n\ngo 1.27.0\n",
				"lib/lib.go":          "package p\n\nvar V int\n",
				"fork/go.mod":         "module example.com/fork\n\ngo 1.27.0\n",
				"fork/fork.go":        "package p\n",
				"testdata/dep/go.mod": "module " + dep + "\n\ngo 1.27.0\n",
				"testdata/dep/dep.go": "package p\n\nvar V int\n",
				"testdata/old/go.mod": "module " + dep + "\n\ngo 1.16\n\nrequire " + lib + " v0.9.0\n",
				"testdata/old/old.go": "package p\n\nimport p \"" + lib + "\"\n\nvar V int = p.V\n",
			})

			got, err := Load(t.Context(), dir, nil)
			if err != nil {
				t.Fatal(err)
			}

			assertSame(t, "unreadable", got.Unreadable, nil)
			assertSame(t, "files", filesOf(got), []string{"a/a.go", "b/b.go", "fork/fork.go", "lib/lib.go"})

			if tc.path == dep {
				return
			}

			assertSame(t, "uses", got.Uses, []domain.Use{
				{File: "a/a.go", UsedFile: "lib/lib.go"}, {File: "b/b.go", UsedFile: "lib/lib.go"},
			})
		})
	}
}

func TestLoadModulesLinked(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		path    string
		calls   []domain.Call
		wantErr bool
	}{
		{"同じ名前で置き換えている", "example.com/lib", []domain.Call{{
			Caller: "example.com/app.Run", Callee: "example.com/lib.Run",
			File: "app/a.go", Line: 5, Order: 1, Kind: domain.CallDirect,
		}}, false},
		{"別の名前で置き換えている", "example.com/alias", nil, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			dir := writeModule(t, map[string]string{
				"app/go.mod": "module example.com/app\n\ngo 1.27.0\n\nrequire " + tc.path + " v0.0.0\n\n" +
					"replace " + tc.path + " => ../lib-link\n",
				"app/a.go":   "package app\n\nimport lib \"" + tc.path + "\"\n\nfunc Run() { lib.Run() }\n",
				"lib/go.mod": "module example.com/lib\n\ngo 1.27.0\n",
				"lib/lib.go": "package lib\n\nfunc Run() {}\n",
			})
			if err := os.Symlink("lib", filepath.Join(dir, "lib-link")); err != nil {
				t.Fatal(err)
			}

			got, err := Load(t.Context(), dir, nil)
			if tc.wantErr {
				if got != nil || !errors.Is(err, errRenamed) || !strings.Contains(err.Error(), "lib/go.mod") {
					t.Errorf("Load() = %v, %v, want %v with lib/go.mod", got, err, errRenamed)
				}

				return
			}

			if err != nil {
				t.Fatal(err)
			}

			assertSame(t, "unreadable", got.Unreadable, nil)
			assertSame(t, "files", filesOf(got), []string{"app/a.go", "lib/lib.go"})
			assertSame(t, "calls", got.Calls, tc.calls)
		})
	}
}

func TestLoadKeepsGoWorkSum(t *testing.T) {
	t.Setenv("GOPROXY", writeProxy(t))
	t.Setenv("GOSUMDB", "off")
	t.Setenv("GOMODCACHE", t.TempDir())
	t.Setenv("GOFLAGS", "-modcacherw")

	dir := writeModule(t, map[string]string{
		"go.work":    "go 1.27.0\n\nuse (\n\t./app\n\t./lib\n)\n",
		"app/go.mod": goMod + "\nrequire example.com/dep v1.0.0\n",
		"app/a.go":   "package app\n\nimport _ \"example.com/dep\"\n",
		"lib/go.mod": "module example.com/lib\n",
		"lib/lib.go": "package lib\n",
	})
	before := contents(t, dir)

	got, err := Load(t.Context(), dir, nil)
	if err != nil {
		t.Fatal(err)
	}

	assertSame(t, "unreadable", got.Unreadable, nil)

	if after := contents(t, dir); !maps.Equal(before, after) {
		t.Errorf("folder = %v, want %v", after, before)
	}
}

//nolint:paralleltest // watchTelemetry が環境を替える
func TestGoDoesNotStartTelemetry(t *testing.T) {
	assertNoTelemetry := watchTelemetry(t)

	if _, _, err := readEnv(t.Context(), t.TempDir()); err != nil {
		t.Fatal(err)
	}

	assertNoTelemetry()
}

func TestFindGoMod(t *testing.T) {
	t.Parallel()

	const mod = "module example.com/app\n"

	tests := []struct {
		name  string
		files map[string]string
		skip  []string
		want  error
	}{
		{"直下にある", map[string]string{"go.mod": mod}, nil, nil},
		{"下のフォルダにある", map[string]string{"app/go.mod": mod}, nil, nil},
		{"解析しないフォルダにだけある", map[string]string{"tools/go.mod": mod}, []string{"tools/"}, domain.ErrNoGoMod},
		{"go が含めないフォルダにだけある", map[string]string{
			"vendor/go.mod": mod, "testdata/go.mod": mod, "_old/go.mod": mod, ".git/go.mod": mod,
		}, nil, domain.ErrNoGoMod},
		{"中身のない印だけがある", map[string]string{"go.mod": "// 外す印\n"}, nil, domain.ErrNoGoMod},
		{"ない", map[string]string{"main.go": "package main\n"}, nil, domain.ErrNoGoMod},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := FindGoMod(writeModule(t, tt.files), tt.skip)
			if !errors.Is(err, tt.want) || (tt.want == nil) != (err == nil) {
				t.Errorf("FindGoMod() = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestFindGoModFollowsLinkedFolder(t *testing.T) {
	t.Parallel()

	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(writeModule(t, map[string]string{"go.mod": "module example.com/app\n"}), link); err != nil {
		t.Fatal(err)
	}

	if err := FindGoMod(link, nil); err != nil {
		t.Errorf("FindGoMod(link) = %v, want nil", err)
	}

	if err := FindGoMod(filepath.Join(link, "missing"), nil); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("FindGoMod(missing) = %v, want %v", err, fs.ErrNotExist)
	}
}

// DIF-12。流すテストのコマンドに GOWORK=off を付けるフォルダは、効く go.work の use にないモジュールのものだけにする。
func TestOutsideWorkspace(t *testing.T) {
	t.Setenv("GOWORK", "")

	parent := writeModule(t, map[string]string{
		"project/go.mod":       "module example.com/root\n\ngo 1.22\n",
		"project/go.work":      "go 1.22\n\nuse (\n\t.\n\t./lib\n)\n",
		"project/a/a.go":       "package a\n",
		"project/lib/go.mod":   "module example.com/lib\n\ngo 1.22\n",
		"project/tools/go.mod": "module example.com/tools\n\ngo 1.22\n",
		"project/tools/x/x.go": "package x\n",
		"other/go.mod":         "module example.com/other\n\ngo 1.22\n",
	})
	dir := filepath.Join(parent, "project")

	got := OutsideWorkspace(t.Context(), dir, []string{".", "a", "lib", "tools/x", "missing"})
	if want := []string{"tools/x"}; !slices.Equal(got, want) {
		t.Errorf("OutsideWorkspace = %q, want %q", got, want)
	}

	if err := os.Remove(filepath.Join(dir, "go.work")); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(parent, "go.work"), []byte("go 1.22\n\nuse ./other\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	got = OutsideWorkspace(t.Context(), dir, []string{".", "lib"})
	if want := []string{".", "lib"}; !slices.Equal(got, want) {
		t.Errorf("OutsideWorkspace, go.work above = %q, want %q", got, want)
	}

	t.Setenv("GOWORK", "off")

	if got := OutsideWorkspace(t.Context(), dir, []string{".", "lib"}); len(got) != 0 {
		t.Errorf("OutsideWorkspace, GOWORK=off = %q, want none", got)
	}
}

func writeProxy(t *testing.T) string {
	t.Helper()

	const (
		version  = "example.com/dep/@v/v1.0.0"
		depGoMod = "module example.com/dep\n\ngo 1.27.0\n"
	)

	proxy := writeModule(t, map[string]string{
		"example.com/dep/@v/list": "v1.0.0\n",
		version + ".info":         `{"Version":"v1.0.0"}`,
		version + ".mod":          depGoMod,
	})

	archive, err := os.Create(filepath.Join(proxy, filepath.FromSlash(version+".zip")))
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()

	zipped := zip.NewWriter(archive)

	for name, content := range map[string]string{"go.mod": depGoMod, "dep.go": "package dep\n"} {
		file, createErr := zipped.Create("example.com/dep@v1.0.0/" + name)
		if createErr != nil {
			t.Fatal(createErr)
		}

		if _, err = file.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}

	if err = zipped.Close(); err != nil {
		t.Fatal(err)
	}

	return "file://" + filepath.ToSlash(proxy)
}

func contents(t *testing.T, dir string) map[string]string {
	t.Helper()

	found := map[string]string{}
	folder := os.DirFS(dir)

	err := fs.WalkDir(folder, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || name == "." {
			return err
		}

		if entry.IsDir() {
			found[name] = ""

			return nil
		}

		raw, readErr := fs.ReadFile(folder, name)
		if readErr != nil {
			t.Fatal(readErr)
		}

		found[name] = string(raw)

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	return found
}

func watchTelemetry(t *testing.T) func() {
	t.Helper()

	dir := t.TempDir()
	t.Setenv("TEST_TELEMETRY_DIR", dir)

	return func() {
		t.Helper()

		if _, err := os.Stat(filepath.Join(dir, "local")); err != nil {
			t.Fatalf("go did not count in TEST_TELEMETRY_DIR: %v", err)
		}

		// go は、送る役のプロセスを立てる前に、この札を作る。
		if _, err := os.Stat(filepath.Join(dir, "local", "upload.token")); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("go started the telemetry uploader: stat upload.token = %v, want not exist", err)
		}
	}
}
