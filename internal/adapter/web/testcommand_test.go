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

	for name, body := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	command := testCommand(dir, []domain.Function{
		{Name: "TestA", File: "a/a_test.go"},
		{Name: "TestÄpfel", File: "a/a_test.go"},
		{Name: "TestRoot", File: "root_test.go"},
		{Name: "TestX", File: "sub/x/x_test.go"},
		{Name: "FuzzY", File: "my tool's/y/y_test.go"},
	})

	want := []string{"FuzzY", "TestA", "TestRoot", "TestX", "TestÄpfel"}

	for _, shell := range []string{"sh", "bash", "zsh"} {
		if _, err := exec.LookPath(shell); err != nil {
			t.Logf("%s: not found", shell)

			continue
		}

		cmd := exec.CommandContext(t.Context(), shell, "-c", command)
		cmd.Dir = t.TempDir()
		// 流したテストの名前を出させる。GOTOOLCHAIN は、ほかの版の go を取得しないため
		cmd.Env = append(os.Environ(), "GOFLAGS=-v", "GOTOOLCHAIN=local")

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

func TestTestCommandOfNoTests(t *testing.T) {
	t.Parallel()

	if got := testCommand("/p", nil); got != "" {
		t.Errorf("testCommand(no tests) = %q, want empty", got)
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
