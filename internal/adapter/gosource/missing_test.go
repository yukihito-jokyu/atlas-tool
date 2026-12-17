package gosource

import (
	"maps"
	"os/exec"
	"testing"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

func TestLoadMissingDependency(t *testing.T) {
	const (
		app = "module example.com/app\n\ngo 1.27.0\n"
		lib = "module example.com/lib\n\ngo 1.27.0\n"
		dep = "example.com/dep"
		sum = " h1:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=\n"

		requires = app + "require " + dep + " v1.0.0\n"
		sums     = dep + " v1.0.0" + sum + dep + " v1.0.0/go.mod" + sum
		uses     = "package app\n\nimport _ \"" + dep + "\"\n"
		usesLib  = "package app\n\nimport _ \"example.com/lib/b\"\n"
	)

	missing := func(command, file string) []domain.Missing {
		return []domain.Missing{{Package: dep, Command: command, File: file}}
	}

	tests := []struct {
		name  string
		files map[string]string
		skip  []string
		want  []domain.Missing
	}{
		{
			"require がない依存を、2 つのパッケージが使っている",
			map[string]string{"go.mod": app, "a.go": uses, "b/b.go": uses},
			nil, missing("go mod tidy", "go.mod"),
		},
		{
			"名前の順に並べる",
			map[string]string{
				"go.mod": app, "a.go": "package app\n\nimport _ \"example.com/z\"\n", "b/b.go": uses,
			},
			nil,
			append(
				missing("go mod tidy", "go.mod"),
				domain.Missing{Package: "example.com/z", Command: "go mod tidy", File: "go.mod"},
			),
		},
		{
			"テストだけが使っている",
			map[string]string{"go.mod": app, "a.go": "package app\n", "a_test.go": uses},
			nil, missing("go mod tidy", "go.mod"),
		},
		{
			"go.sum に行がない",
			map[string]string{"go.mod": requires, "a.go": uses},
			nil, missing("go mod tidy", "go.mod"),
		},
		{
			"replace はあるが、require がない",
			map[string]string{
				"go.mod": app + "replace " + dep + " => ./_dep\n", "a.go": uses,
				"_dep/go.mod": "module " + dep + "\n", "_dep/dep.go": "package dep\n",
			},
			nil, missing("go mod tidy", "go.mod"),
		},
		{
			"require した版の中に、パッケージがない。新しい版にあれば直る",
			map[string]string{
				"go.mod":      requires + "replace " + dep + " => ./_dep\n",
				"a.go":        "package app\n\nimport _ \"" + dep + "/none\"\n",
				"_dep/go.mod": "module " + dep + "\n", "_dep/dep.go": "package dep\n",
			},
			nil,
			[]domain.Missing{{Package: dep + "/none", Command: "go mod tidy", File: "go.mod"}},
		},
		{
			"取得していない",
			map[string]string{"go.mod": requires, "go.sum": sums, "a.go": uses},
			nil, missing("go mod download", "go.mod"),
		},
		{
			"依存の依存が足りない",
			map[string]string{
				"go.mod":     app + "require example.com/z v1.0.0\nreplace example.com/z => ./_z\n",
				"a.go":       "package app\n\nimport _ \"example.com/z\"\n",
				"_z/go.mod":  "module example.com/z\n\ngo 1.27.0\n\nrequire " + dep + " v1.0.0\n",
				"_z/code.go": uses,
			},
			nil, missing("go mod tidy", "go.mod"),
		},
		{
			"replace の先のフォルダがない",
			map[string]string{"in/go.mod": requires + "replace " + dep + " => ../none\n", "in/a.go": uses},
			nil, missing("", "in/go.mod"),
		},
		{
			"go.work の replace の先のフォルダがない",
			map[string]string{
				"go.work":   "go 1.27.0\n\nuse ./in\n\nreplace " + dep + " => ./none\n",
				"in/go.mod": requires,
				"in/a.go":   uses,
			},
			nil,
			missing("", "go.work"),
		},
		{
			"先のフォルダがない replace は、使わない版のもの",
			map[string]string{
				"go.mod": requires + "replace " + dep + " v1.1.0 => ./none\n", "go.sum": sums, "a.go": uses,
			},
			nil, missing("go mod download", "go.mod"),
		},
		{
			"go.work の replace は、使わない版のもの",
			map[string]string{
				"go.work":   "go 1.27.0\n\nuse ./in\n\nreplace " + dep + " v1.1.0 => ./none\n",
				"in/go.mod": requires + "replace " + dep + " => ../none\n",
				"in/a.go":   uses,
			},
			nil, missing("", "in/go.mod"),
		},
		{
			"go.work の replace が、go.mod の同じ版の replace より先に使われる",
			map[string]string{
				"go.work":   "go 1.27.0\n\nuse ./in\n\nreplace " + dep + " => ./none\n",
				"in/go.mod": requires + "replace " + dep + " v1.0.0 => ../_dep\n", "in/a.go": uses,
				"_dep/go.mod": "module " + dep + "\n", "_dep/dep.go": "package dep\n",
			},
			nil, missing("", "go.work"),
		},
		{
			"使う版の replace があり、版のない replace の先のフォルダがない",
			map[string]string{
				"go.mod": requires + "replace " + dep + " => ./none\n" +
					"replace " + dep + " v1.0.0 => " + dep + " v1.0.1\n",
				"a.go": uses,
			},
			nil, missing("go mod tidy", "go.mod"),
		},
		{
			"2 つの go.mod の replace の先がどちらもない。go は、後のモジュールのものを使う",
			map[string]string{
				"app/go.mod": requires + "replace " + dep + " v1.0.0 => ../none\n", "app/a.go": uses,
				"lib/go.mod": lib + "replace " + dep + " => ../nothing\n", "lib/l.go": "package lib\n",
			},
			nil, missing("", "lib/go.mod"),
		},
		{
			"利用者の go.work をそのまま使うと、go は、use の並びで後のモジュールの replace を使う",
			map[string]string{
				"go.work":    "go 1.27.0\n\nuse (\n\t./lib\n\t./app\n)\n",
				"app/go.mod": requires + "replace " + dep + " => ../none\n", "app/a.go": uses,
				"lib/go.mod": lib + "replace " + dep + " v1.0.0 => ../nothing\n", "lib/l.go": "package lib\n",
			},
			[]string{"lib/"},
			missing("", "app/go.mod"),
		},
		{
			"go.work を作り直すと、go は、use の並びに依らず、見つけた順で後のモジュールの replace を使う",
			map[string]string{
				"go.work":    "go 1.27.0\n\nuse (\n\t./lib\n\t./app\n)\n",
				"app/go.mod": requires + "replace " + dep + " v1.0.0 => ../none\n", "app/a.go": uses,
				"lib/go.mod": lib + "replace " + dep + " => ../nothing\n", "lib/l.go": "package lib\n",
			},
			nil, missing("", "lib/go.mod"),
		},
		{
			"依存の依存が求める版の replace の先がない",
			map[string]string{
				"go.mod": app + "require example.com/z v1.0.0\nreplace example.com/z => ./_z\n" +
					"replace " + dep + " v1.0.0 => ./none\n",
				"a.go":       "package app\n\nimport _ \"example.com/z\"\n",
				"_z/go.mod":  "module example.com/z\n\ngo 1.27.0\n\nrequire " + dep + " v1.0.0\n",
				"_z/code.go": uses,
			},
			nil, missing("", "go.mod"),
		},
		{
			"取得していない版のほかに、別のモジュールが求める版の replace の先もない",
			map[string]string{
				"app/go.mod": requires, "app/go.sum": sums, "app/a.go": uses,
				"lib/go.mod": lib + "require " + dep + " v1.1.0\nreplace " + dep + " v1.1.0 => ../none\n",
				"lib/l.go":   "package lib\n",
			},
			nil, missing("", "lib/go.mod"),
		},
		{
			"vendor にない",
			map[string]string{
				"go.mod": requires, "go.sum": sums, "a.go": uses,
				"vendor/modules.txt": "# " + dep + " v1.0.0\n## explicit\n",
			},
			nil, missing("go mod tidy && go mod vendor", "go.mod"),
		},
		{
			"go.work の隣の vendor にない",
			map[string]string{
				"go.work": "go 1.27.0\n\nuse ./in\n", "in/go.mod": requires, "in/go.sum": sums, "in/a.go": uses,
				"vendor/modules.txt": "## workspace\n# " + dep + " v1.0.0\n## explicit\n",
			},
			nil, missing("go mod tidy && go work vendor", "in/go.mod"),
		},
		{
			"使っているモジュールの go.mod に require がない",
			map[string]string{
				"app/go.mod": app, "app/a.go": "package app\n", "lib/go.mod": lib, "lib/l.go": uses,
			},
			nil, missing("go mod tidy", "lib/go.mod"),
		},
		{
			"別のモジュールから、使っているモジュールの除いたフォルダに着く",
			map[string]string{
				"app/go.mod": app, "app/a.go": usesLib, "lib/go.mod": lib, "lib/b/b.go": uses,
			},
			[]string{"b/"},
			missing("go mod tidy", "lib/go.mod"),
		},
		{
			"別のモジュールから、go.work が use している、除いたフォルダのモジュールに着く",
			map[string]string{
				"go.work":    "go 1.27.0\n\nuse (\n\t./app\n\t./lib\n)\n",
				"app/go.mod": app, "app/a.go": usesLib, "lib/go.mod": lib, "lib/b/b.go": uses,
			},
			[]string{"lib/"},
			missing("go mod tidy", "lib/go.mod"),
		},
		{
			"着いた先のモジュールが使う依存の、依存が足りない。使う依存の名前は、別のモジュールの名前で始まる",
			map[string]string{
				"app/go.mod": app, "app/a.go": usesLib,
				"lib/go.mod": lib + "require example.com/app/z v1.0.0\nreplace example.com/app/z => ../_z\n",
				"lib/b/b.go": "package b\n\nimport _ \"example.com/app/z\"\n",
				"_z/go.mod":  "module example.com/app/z\n\ngo 1.27.0\n",
				"_z/code.go": uses,
			},
			[]string{"b/"},
			missing("go mod tidy", "lib/go.mod"),
		},
		{
			"2 つのモジュールが使っている",
			map[string]string{
				"app/go.mod": app, "app/a.go": uses, "lib/go.mod": lib, "lib/l.go": uses,
			},
			nil, missing("go mod tidy", "app/go.mod"),
		},
		{
			"モジュールごとに求める版が違う",
			map[string]string{
				"app/go.mod": app + "require " + dep + " v0.9.0\n", "app/a.go": "package app\n",
				"lib/go.mod": lib + "require " + dep + " v1.0.0\n", "lib/go.sum": sums, "lib/l.go": "package lib\n",
				"z/go.mod": "module example.com/z\n\ngo 1.27.0\n", "z/z.go": uses,
			},
			nil, missing("go mod download all", "app/go.mod"),
		},
		{
			"モジュールごとに求める版が違い、新しい版の依存の依存を、取得していない",
			map[string]string{
				"app/go.mod": app + "require example.com/z v1.1.10\nreplace example.com/z v1.1.10 => ../_z\n",
				"app/go.sum": sums, "app/a.go": "package app\n",
				"lib/go.mod":  lib + "require example.com/z v1.1.1\nreplace example.com/z v1.1.1 => ../_old\n",
				"lib/l.go":    "package lib\n",
				"use/go.mod":  "module example.com/use\n\ngo 1.27.0\n",
				"use/u.go":    "package use\n\nimport _ \"example.com/z\"\n",
				"_old/go.mod": "module example.com/z\n\ngo 1.27.0\n", "_old/code.go": "package z\n",
				"_z/go.mod":  "module example.com/z\n\ngo 1.27.0\n\nrequire " + dep + " v1.0.0\n",
				"_z/code.go": uses,
			},
			nil,
			[]domain.Missing{{Package: "example.com/z", Command: "go mod download all", File: "app/go.mod"}},
		},
		{
			"go.work が use しているモジュールの依存を、取得していない",
			map[string]string{
				"go.work":    "go 1.27.0\n\nuse (\n\t./app\n\t./lib\n)\n",
				"app/go.mod": requires, "app/go.sum": sums, "app/a.go": uses,
				"lib/go.mod": lib, "lib/l.go": "package lib\n",
			},
			nil, missing("go mod download all", "app/go.mod"),
		},
		{
			"go.work が use していないモジュールの依存を、取得していない",
			map[string]string{
				"go.work":    "go 1.27.0\n\nuse ./lib\n",
				"app/go.mod": requires, "app/go.sum": sums, "app/a.go": uses,
				"lib/go.mod": lib, "lib/l.go": "package lib\n",
			},
			[]string{"lib/"},
			missing("go mod tidy", "app/go.mod"),
		},
		{
			"除いたフォルダだけが使っている",
			map[string]string{"go.mod": app, "a.go": "package app\n", "b/b.go": uses},
			[]string{"b/"},
			nil,
		},
		{
			"除いたフォルダのパッケージを、残したパッケージが使っている",
			map[string]string{
				"go.mod": app, "a.go": "package app\n\nimport _ \"example.com/app/b\"\n", "b/b.go": uses,
			},
			[]string{"b/"},
			missing("go mod tidy", "go.mod"),
		},
		{
			"go.work が use している、_ で始まるフォルダのモジュールに、パッケージがない",
			map[string]string{
				"go.work":    "go 1.27.0\n\nuse (\n\t./app\n\t./_lib\n)\n",
				"app/go.mod": app, "app/a.go": "package app\n\nimport _ \"example.com/lib/none\"\n",
				"_lib/go.mod": lib, "_lib/l.go": "package lib\n",
			},
			nil, nil,
		},
		{
			"go.work が use している、除いたフォルダのモジュールに、パッケージがない",
			map[string]string{
				"go.work":    "go 1.27.0\n\nuse (\n\t./app\n\t./lib\n)\n",
				"app/go.mod": app, "app/a.go": "package app\n\nimport _ \"example.com/lib/none\"\n",
				"lib/go.mod": lib, "lib/l.go": "package lib\n",
				"z/go.mod": "module example.com/z\n", "z/z.go": "package z\n",
			},
			[]string{"lib/"},
			nil,
		},
		{
			"go.work が use している、除いたフォルダのモジュールの replace の先がない",
			map[string]string{
				"go.work":    "go 1.27.0\n\nuse (\n\t./app\n\t./lib\n)\n",
				"app/go.mod": requires, "app/a.go": uses,
				"lib/go.mod": lib + "replace " + dep + " => ../none\n", "lib/l.go": "package lib\n",
			},
			[]string{"lib/"},
			missing("", "lib/go.mod"),
		},
		{
			"replace の先がないモジュールの名前に、点がない",
			map[string]string{
				"go.mod": app + "require dep v1.0.0\nreplace dep => ./none\n",
				"a.go":   "package app\n\nimport _ \"dep/p\"\n",
			},
			nil,
			[]domain.Missing{{Package: "dep/p", File: "go.mod"}},
		},
		{
			"取得とは別の誤り",
			map[string]string{
				"go.mod": app + "require (\n\texample.com/z v1.0.0\n\texample.com/z/p v1.0.0\n)\n" +
					"replace example.com/z => ./_z\nreplace example.com/z/p => ./_p\n",
				"std/a.go":       "package a\n\nimport _ \"fmt/none\"\n",
				"own/a.go":       "package a\n\nimport _ \"example.com/app/none\"\n",
				"relative/a.go":  "package a\n\nimport _ \"../none\"\n",
				"malformed/a.go": "package a\n\nimport _ \"example.com//none\"\n",
				"version/a.go":   "package a\n\nimport _ \"example.com/none@v1.0.0\"\n",
				"type/a.go":      "package a\n\nvar n int = \"\"\n",
				"two/a.go":       "package a\n\nimport _ \"example.com/z/p\"\n",
				"_z/go.mod":      "module example.com/z\n", "_z/p/p.go": "package p\n",
				"_p/go.mod": "module example.com/z/p\n", "_p/p.go": "package p\n",
			},
			nil, nil,
		},
	}
	for _, proxy := range []string{"off", "http://user:secret@127.0.0.1:1"} {
		for _, tc := range tests {
			t.Run(tc.name+" GOPROXY="+proxy, func(t *testing.T) {
				t.Setenv("GOPROXY", proxy)
				t.Setenv("GOFLAGS", "-modcacherw")
				t.Setenv("GOMODCACHE", t.TempDir())

				dir := writeModule(t, tc.files)
				before := contents(t, dir)

				got, err := Load(t.Context(), dir, tc.skip)
				if err != nil {
					t.Fatal(err)
				}

				assertSame(t, "missing", got.Missing, tc.want)

				if after := contents(t, dir); !maps.Equal(before, after) {
					t.Errorf("folder = %v, want %v", after, before)
				}
			})
		}
	}
}

func TestLoadMissingDependencyUsers(t *testing.T) {
	t.Setenv("GOPROXY", "off")

	files := map[string]string{"app/go.mod": "module example.com/app\n\ngo 1.27.0\n"}

	for _, name := range []string{"h", "g", "f", "e", "d", "c", "b", "a"} {
		files["app/"+name+".go"] = "package app\n\nimport _ \"example.com/" + name + "/skipped\"\n"
		files[name+"/go.mod"] = "module example.com/" + name + "\n\ngo 1.27.0\n"
		files[name+"/skipped/code.go"] = "package skipped\n\nimport _ \"example.com/dep\"\n"
	}

	dir := writeModule(t, files)

	// 実行のたびに変わらないことは、1 回では確かめられない。
	for range 5 {
		got, err := Load(t.Context(), dir, []string{"skipped/"})
		if err != nil {
			t.Fatal(err)
		}

		want := domain.Missing{Package: "example.com/dep", Command: "go mod tidy", File: "a/go.mod"}
		assertSame(t, "missing", got.Missing, []domain.Missing{want})
	}
}

func TestLoadMissingDependencyFix(t *testing.T) {
	const (
		app      = "module example.com/app\n\ngo 1.27.0\n"
		requires = app + "\nrequire example.com/dep v1.0.0\n"
	)

	tests := []struct {
		name   string
		goMod  string
		before string
		want   string
	}{
		{"require がない", app, "", "go mod tidy"},
		{"go.sum に行がない", requires, "", "go mod tidy"},
		{"取得していない", requires, "go mod tidy", "go mod download"},
		{
			"vendor にない",
			requires,
			"go mod tidy && mkdir vendor && printf '# example.com/dep v1.0.0\\n## explicit\\n' > vendor/modules.txt",
			"go mod tidy && go mod vendor",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			proxy := writeProxy(t)

			t.Setenv("GOSUMDB", "off")
			t.Setenv("GOFLAGS", "-modcacherw")

			dir := writeModule(t, map[string]string{
				"go.mod": tc.goMod, "a.go": "package app\n\nimport _ \"example.com/dep\"\n",
			})

			run := func(command string) {
				t.Helper()
				t.Setenv("GOPROXY", proxy)

				cmd := exec.CommandContext(t.Context(), "sh", "-c", command)
				cmd.Dir = dir

				if out, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("%s: %v\n%s", command, err, out)
				}

				t.Setenv("GOPROXY", "off")
			}

			t.Setenv("GOMODCACHE", t.TempDir())
			run(tc.before)
			t.Setenv("GOMODCACHE", t.TempDir())

			got, err := Load(t.Context(), dir, nil)
			if err != nil {
				t.Fatal(err)
			}

			want := domain.Missing{Package: "example.com/dep", Command: tc.want, File: "go.mod"}
			assertSame(t, "missing", got.Missing, []domain.Missing{want})

			if t.Failed() {
				return
			}

			run(got.Missing[0].Command)

			got, err = Load(t.Context(), dir, nil)
			if err != nil {
				t.Fatal(err)
			}

			assertSame(t, "missing", got.Missing, nil)
			assertSame(t, "unreadable", got.Unreadable, nil)
		})
	}
}
