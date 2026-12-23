package web

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// DIF-12。写したコマンドは、ほかのフォルダの端末に貼っても、選んだテストだけを流す。
// プロジェクトのフォルダとモジュールのフォルダに空白と引用符があり、go.mod が下のフォルダにもあり、
// 別のパッケージに同じ名前のテストがあってもよい。
func TestTestCommandRunsOnlyTheTests(t *testing.T) {
	t.Parallel()

	dir := filepath.Join(t.TempDir(), "it's my project")
	files := map[string]string{
		"go.mod":           "module m\n\ngo 1.22\n",
		"root_test.go":     testFile("m", "TestRoot", "TestOther"),
		"a/a_test.go":      testFile("a", "TestA", "TestÄpfel", "TestSkipped"),
		"b/b_test.go":      testFile("b", "TestA"),
		"sub/go.mod":       "module example.com/sub\n\ngo 1.22\n",
		"sub/x/x_test.go":  testFile("x", "TestX"),
		"my tool's/go.mod": "module example.com/tool\n\ngo 1.22\n",
		"my tool's/y/y_test.go": testFile("y", "TestY") +
			"\nfunc FuzzY(f *testing.F) { f.Fuzz(func(t *testing.T, b []byte) {}) }\n",
	}

	writeFiles(t, dir, files)

	command := testCommand(dir, []domain.Function{
		{Name: "TestA", File: "a/a_test.go"},
		{Name: "TestÄpfel", File: "a/a_test.go"},
		{Name: "TestRoot", File: "root_test.go"},
		{Name: "TestX", File: "sub/x/x_test.go"},
		{Name: "FuzzY", File: "my tool's/y/y_test.go"},
	}, nil)

	runInShells(t, command, []string{"FuzzY", "TestA", "TestRoot", "TestX", "TestÄpfel"})
}

// DIF-12。go.work の use にないモジュールのパッケージは、GOWORK=off で流し、use にあるモジュールは go.work で流す。
// root は lib を go.work でしか見つけられず、tools は go.work の use にない。
func TestTestCommandWithGoWork(t *testing.T) {
	t.Parallel()

	module := func(name, require string) string {
		return "module " + name + "\n\ngo 1.22\n" + require
	}
	lib := map[string]string{
		"lib/go.mod": module("example.com/lib", ""),
		"lib/lib.go": "package lib\n\nfunc F() {}\n",
	}
	root := map[string]string{
		"go.mod": module("example.com/root", "\nrequire example.com/lib v0.0.0\n"),
		"root_test.go": "package root\n\nimport (\n\t\"testing\"\n\n\t\"example.com/lib\"\n)\n" +
			"\nfunc TestRoot(t *testing.T) { lib.F() }\n",
	}
	tools := map[string]string{
		"tools/go.mod":    module("example.com/tools", ""),
		"tools/t_test.go": testFile("tools", "TestTools"),
	}

	tests := []struct {
		name    string
		work    string
		files   []map[string]string
		outside []string
		want    []string
	}{
		{
			"下のモジュールが use にない", "go.work",
			[]map[string]string{lib, root, tools},
			[]string{"tools"},
			[]string{"TestRoot", "TestTools"},
		},
		{
			"プロジェクトのフォルダのモジュールが、上の go.work の use にない", "../go.work",
			[]map[string]string{tools},
			[]string{".", "tools"},
			[]string{"TestRoot", "TestTools"},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			dir := filepath.Join(t.TempDir(), "project")
			for _, files := range test.files {
				writeFiles(t, dir, files)
			}

			if test.work == "go.work" {
				writeFiles(t, dir, map[string]string{"go.work": "go 1.22\n\nuse (\n\t.\n\t./lib\n)\n"})
			} else {
				writeFiles(t, dir, map[string]string{
					"go.mod":          module("example.com/root", ""),
					"root_test.go":    testFile("root", "TestRoot"),
					"../other/go.mod": module("example.com/other", ""),
					"../go.work":      "go 1.22\n\nuse ./other\n",
				})
			}

			command := testCommand(dir, []domain.Function{
				{Name: "TestRoot", File: "root_test.go"},
				{Name: "TestTools", File: "tools/t_test.go"},
			}, test.outside)

			runInShells(t, command, test.want)
		})
	}
}

func TestTestCommandOfNoTests(t *testing.T) {
	t.Parallel()

	if got := testCommand("/p", nil, nil); got != "" {
		t.Errorf("testCommand(no tests) = %q, want empty", got)
	}
}

// runInShells は、command を sh、bash、zsh で、ほかのフォルダから動かし、通ったテストが want であることを確かめる。
func runInShells(t *testing.T, command string, want []string) {
	t.Helper()

	for _, shell := range []string{"sh", "bash", "zsh"} {
		if _, err := exec.LookPath(shell); err != nil {
			t.Logf("%s: not found", shell)

			continue
		}

		args := []string{"-c", command}
		if shell == "zsh" {
			// zsh は -c でも利用者の起動のファイルを読み、そこで GOFLAGS が変わると -v が消えるので、-f で読ませない
			args = append([]string{"-f"}, args...)
		}

		cmd := exec.CommandContext(t.Context(), shell, args...)
		cmd.Dir = t.TempDir()
		// 流したテストの名前を出させる。GOTOOLCHAIN と GOPROXY は、ほかの版の go と依存を取得しないため。
		// GOWORK は、atlas の外の環境の go.work を使わないため
		cmd.Env = append(os.Environ(), "GOFLAGS=-v", "GOTOOLCHAIN=local", "GOPROXY=off", "GOWORK=")

		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s -c %s: %v\n%s", shell, command, err, out)
		}

		var ran []string
		for _, match := range regexp.MustCompile(`(?m)^--- PASS: (\S+)`).FindAllSubmatch(out, -1) {
			ran = append(ran, string(match[1]))
		}

		slices.Sort(ran)

		if !slices.Equal(ran, want) {
			t.Errorf("%s ran %q, want %q\n%s", shell, ran, want, out)
		}
	}
}

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()

	for name, body := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func testFile(pkg string, names ...string) string {
	var body strings.Builder

	body.WriteString("package " + pkg + "\n\nimport \"testing\"\n")

	for _, name := range names {
		body.WriteString("\nfunc " + name + "(t *testing.T) {}\n")
	}

	return body.String()
}
