package git

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

func TestCommitOfACleanRepositoryIsHead(t *testing.T) {
	t.Parallel()

	dir := newRepository(t)
	want := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD"))

	if got := Commit(t.Context(), dir); got != want {
		t.Errorf("Commit() = %q, want %q", got, want)
	}

	if got := Commit(t.Context(), filepath.Join(dir, "sub")); got != want {
		t.Errorf("Commit() of a subfolder = %q, want %q", got, want)
	}
}

func TestCommitIsUnknownWhenTheContentMayDifferFromTheCommit(t *testing.T) {
	t.Parallel()

	cases := map[string]func(t *testing.T, dir string){
		"changed file": func(t *testing.T, dir string) {
			t.Helper()
			writeFile(t, filepath.Join(dir, "main.go"), "package main\n\nfunc main() {}\n")
		},
		"new file": func(t *testing.T, dir string) {
			t.Helper()
			writeFile(t, filepath.Join(dir, "sub", "new.go"), "package sub\n")
		},
		"new file while untracked files are hidden": func(t *testing.T, dir string) {
			t.Helper()
			gitOutput(t, dir, "config", "status.showUntrackedFiles", "no")
			writeFile(t, filepath.Join(dir, "new.go"), "package main\n")
		},
		"staged file": func(t *testing.T, dir string) {
			t.Helper()
			writeFile(t, filepath.Join(dir, "main.go"), "package main\n\nfunc main() {}\n")
			gitOutput(t, dir, "add", "main.go")
		},
		"file marked as unchanged": func(t *testing.T, dir string) {
			t.Helper()
			gitOutput(t, dir, "update-index", "--assume-unchanged", "main.go")
			writeFile(t, filepath.Join(dir, "main.go"), "package main\n\nfunc main() {}\n")
		},
		"file skipped from the work tree": func(t *testing.T, dir string) {
			t.Helper()
			gitOutput(t, dir, "update-index", "--skip-worktree", "main.go")
			writeFile(t, filepath.Join(dir, "main.go"), "package main\n\nfunc main() {}\n")
		},
		"sparse checkout": func(t *testing.T, dir string) {
			t.Helper()
			gitOutput(t, dir, "sparse-checkout", "set", "--no-cone", "/main.go", "/.gitignore")
		},
		"submodule": func(t *testing.T, dir string) {
			t.Helper()

			sub := newRepository(t)
			gitOutput(t, dir, "-c", "protocol.file.allow=always", "submodule", "add", "-q", sub, "lib")
			gitOutput(t, dir, "commit", "-q", "-m", "lib")
		},
		"changed submodule whose changes are hidden": func(t *testing.T, dir string) {
			t.Helper()

			sub := newRepository(t)
			gitOutput(t, dir, "-c", "protocol.file.allow=always", "submodule", "add", "-q", sub, "lib")
			gitOutput(t, dir, "config", "-f", ".gitmodules", "submodule.lib.ignore", "dirty")
			gitOutput(t, dir, "add", ".")
			gitOutput(t, dir, "commit", "-q", "-m", "lib")
			writeFile(t, filepath.Join(dir, "lib", "main.go"), "package main\n\nfunc main() {}\n")
		},
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			dir := newRepository(t)
			change(t, dir)

			if got := Commit(t.Context(), dir); got != "" {
				t.Errorf("Commit() = %q, want empty", got)
			}
		})
	}
}

// ANA-12。止めたら、リポジトリに置いた遅い fsmonitor のフックを待たずに返り、フックも残さない。
func TestCommitStopsWithoutWaitingForTheFileSystemMonitor(t *testing.T) {
	t.Parallel()

	if runtime.GOOS == "windows" {
		t.Skip("the hook is a shell script")
	}

	dir := newRepository(t)
	started := filepath.Join(t.TempDir(), "started")
	hook := filepath.Join(t.TempDir(), "fsmonitor")
	writeFile(t, hook, "#!/bin/sh\necho $$ > '"+started+"'\nexec sleep 10\n")

	if err := os.Chmod(hook, 0o700); err != nil {
		t.Fatal(err)
	}

	gitOutput(t, dir, "config", "core.fsmonitor", hook)

	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()

	start := time.Now()

	Commit(ctx, dir)

	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("Commit() returned after %s, want it to stop at the deadline", took)
	}

	if _, err := os.Stat(started); err == nil {
		t.Error("Commit() ran the fsmonitor hook of the repository")
	}
}

func TestCommitOfASubfolderSeesHiddenChangesInTheWholeRepository(t *testing.T) {
	t.Parallel()

	dir := newRepository(t)
	gitOutput(t, dir, "update-index", "--assume-unchanged", "main.go")
	writeFile(t, filepath.Join(dir, "main.go"), "package main\n\nfunc main() {}\n")

	if got := Commit(t.Context(), filepath.Join(dir, "sub")); got != "" {
		t.Errorf("Commit() of a subfolder = %q, want empty", got)
	}
}

func TestCommitIsUnknownOutsideACommittedRepository(t *testing.T) {
	t.Parallel()

	notRepository := t.TempDir()
	writeFile(t, filepath.Join(notRepository, "main.go"), "package main\n")

	noCommit := t.TempDir()
	gitOutput(t, noCommit, "init", "-q")

	for name, dir := range map[string]string{
		"not a repository": notRepository,
		"no commit":        noCommit,
		"missing folder":   filepath.Join(notRepository, "missing"),
	} {
		if got := Commit(t.Context(), dir); got != "" {
			t.Errorf("%s: Commit() = %q, want empty", name, got)
		}
	}
}

// ANA-15: 解析は、利用者のリポジトリを変えない。git status は、ふつうは索引を書き直す。
func TestCommitDoesNotRewriteTheIndex(t *testing.T) {
	t.Parallel()

	dir := newRepository(t)
	later := time.Now().Add(time.Hour)

	if err := os.Chtimes(filepath.Join(dir, "main.go"), later, later); err != nil {
		t.Fatal(err)
	}

	index := filepath.Join(dir, ".git", "index")

	before, err := os.ReadFile(index)
	if err != nil {
		t.Fatal(err)
	}

	if got := Commit(t.Context(), dir); got == "" {
		t.Fatal("Commit() = empty, want the commit of an unchanged file")
	}

	after, err := os.ReadFile(index)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(before, after) {
		t.Error("Commit() rewrote .git/index")
	}
}

// ANA-24。git の外のフォルダと、git がないときを取り違えない。リポジトリの下のフォルダは、git の中とする。
// 一時のフォルダがどこかのリポジトリの下にあっても、その外と見るよう、探すのを一時のフォルダの親で止める。
func TestCheckRepositoryTellsOutsideOfGitFromMissingGit(t *testing.T) {
	repository := newRepository(t)
	noCommit := t.TempDir()
	gitOutput(t, noCommit, "init", "-q")

	outside := t.TempDir()
	writeFile(t, filepath.Join(outside, "main.go"), "package main\n")
	writeFile(t, filepath.Join(outside, "child", "main.go"), "package main\n")
	gitOutput(t, filepath.Join(outside, "child"), "init", "-q")

	t.Setenv("GIT_CEILING_DIRECTORIES", strings.Join([]string{
		filepath.Dir(repository), filepath.Dir(noCommit), filepath.Dir(outside),
	}, string(filepath.ListSeparator)))

	for _, c := range []struct {
		name string
		dir  string
		want error
	}{
		{"repository", repository, nil},
		{"subfolder of a repository", filepath.Join(repository, "sub"), nil},
		{"repository without a commit", noCommit, nil},
		{"folder outside git with a repository inside", outside, domain.ErrNotRepository},
		{"repository inside a folder outside git", filepath.Join(outside, "child"), nil},
	} {
		if err := CheckRepository(t.Context(), c.dir); !errors.Is(err, c.want) {
			t.Errorf("%s: CheckRepository() = %v, want %v", c.name, err, c.want)
		}
	}

	// 見分けられないときは、git の外と言わない。git init が直し方にならないからである。
	brokenLink := t.TempDir()
	writeFile(t, filepath.Join(brokenLink, ".git"), "gitdir: "+filepath.Join(brokenLink, "missing")+"\n")

	for name, dir := range map[string]string{
		"missing folder":                   filepath.Join(outside, "missing"),
		".git that points to missing data": brokenLink,
	} {
		if err := CheckRepository(t.Context(), dir); err == nil || errors.Is(err, domain.ErrNotRepository) {
			t.Errorf("CheckRepository() of %s = %v, want another error", name, err)
		}
	}

	t.Setenv("PATH", t.TempDir())

	if err := CheckRepository(t.Context(), outside); !errors.Is(err, domain.ErrNoGit) {
		t.Errorf("CheckRepository() without git = %v, want %v", err, domain.ErrNoGit)
	}
}

// atlas が動かす git は、起動した環境のリポジトリを指す変数に左右されない。
func TestGitIgnoresTheRepositoryOfTheEnvironment(t *testing.T) {
	repository := newRepository(t)
	remote := newRemote(t)
	outside := t.TempDir()
	writeFile(t, filepath.Join(outside, "main.go"), "package main\n")

	cloned := t.TempDir()
	stray := filepath.Join(t.TempDir(), "stray")

	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(outside))
	t.Setenv("GIT_DIR", filepath.Join(repository, ".git"))
	t.Setenv("GIT_WORK_TREE", repository)
	t.Setenv("GIT_INDEX_FILE", filepath.Join(repository, ".git", "index"))

	if err := CheckRepository(t.Context(), outside); !errors.Is(err, domain.ErrNotRepository) {
		t.Errorf("CheckRepository() = %v, want %v", err, domain.ErrNotRepository)
	}

	if got := Commit(t.Context(), outside); got != "" {
		t.Errorf("Commit() = %q, want empty", got)
	}

	t.Setenv("GIT_DIR", stray)

	if err := Clone(t.Context(), fileURL(remote), "", cloned); err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{filepath.Join(cloned, ".git"), stray} {
		if _, err := os.Stat(path); (err == nil) != (path != stray) {
			t.Errorf("Stat(%s) = %v after Clone()", path, err)
		}
	}
}

func newRepository(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "main.go"), "package main\n")
	writeFile(t, filepath.Join(dir, "sub", "sub.go"), "package sub\n")
	writeFile(t, filepath.Join(dir, ".gitignore"), "*.log\n")
	gitOutput(t, dir, "init", "-q")
	gitOutput(t, dir, "add", ".")
	gitOutput(t, dir, "commit", "-q", "-m", "first")
	writeFile(t, filepath.Join(dir, "debug.log"), "ignored\n")

	return dir
}

func gitOutput(t *testing.T, dir string, args ...string) string {
	t.Helper()

	out, err := testGit(t, dir, args...).Output()
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}

	return string(out)
}

// testGit は、テストが準備に使う git を作る。
// commit や fetch の後に git が裏で動かす自動の手入れは、終わる前に錠と objects の時刻を変え、
// .git を書き換えないことを確かめるテストの、前と後の一覧を食い違わせるので、止める。
func testGit(t *testing.T, dir string, args ...string) *exec.Cmd {
	t.Helper()

	cmd := exec.CommandContext(t.Context(), "git", slices.Concat([]string{"-c", "maintenance.auto=false", "-c", "gc.auto=0"}, args)...)

	cmd.Env = append(os.Environ(),
		"GIT_CONFIG_GLOBAL="+os.DevNull,
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=atlas", "GIT_AUTHOR_EMAIL=atlas@example.com",
		"GIT_COMMITTER_NAME=atlas", "GIT_COMMITTER_EMAIL=atlas@example.com",
	)
	cmd.Dir = dir

	return cmd
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}
