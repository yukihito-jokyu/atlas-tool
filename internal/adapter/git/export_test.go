package git

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

func TestBranchCommitIsEmptyForTheCurrentBranch(t *testing.T) {
	t.Parallel()

	dir := newRepository(t)
	gitOutput(t, dir, "switch", "-q", "-c", "work")

	got, err := BranchCommit(t.Context(), filepath.Join(dir, "sub"), "work")
	if err != nil || got != "" {
		t.Errorf("BranchCommit() = %q, %v, want empty", got, err)
	}
}

// 登録したフォルダを動かすと、ブランチがあるかを確かめられないので、ないとは言わない。
func TestBranchCommitOfAMissingFolderIsNotAMissingBranch(t *testing.T) {
	t.Parallel()

	for name, dir := range map[string]string{
		"missing folder":   filepath.Join(t.TempDir(), "moved"),
		"not a repository": t.TempDir(),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, err := BranchCommit(t.Context(), dir, "main")
			if err == nil || errors.Is(err, domain.ErrBranchNotFound) {
				t.Errorf("BranchCommit() error = %v, want an error other than %v", err, domain.ErrBranchNotFound)
			}
		})
	}
}

func TestBranchCommitOfAnotherBranch(t *testing.T) {
	t.Parallel()

	dir := newRepository(t)
	gitOutput(t, dir, "switch", "-q", "-c", "other")
	writeFile(t, filepath.Join(dir, "other.go"), "package main\n")
	gitOutput(t, dir, "add", ".")
	gitOutput(t, dir, "commit", "-q", "-m", "other")

	want := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD"))
	gitOutput(t, dir, "switch", "-q", "-")

	got, err := BranchCommit(t.Context(), dir, "other")
	if err != nil || got != want {
		t.Errorf("BranchCommit() = %q, %v, want %q", got, err, want)
	}
}

// GitHub から取得したリポジトリでは、取得したブランチのほかは origin のブランチとしてだけある。
func TestBranchCommitOfABranchOnlyInOrigin(t *testing.T) {
	t.Parallel()

	remote := newRepository(t)
	gitOutput(t, remote, "branch", "other")

	want := strings.TrimSpace(gitOutput(t, remote, "rev-parse", "other"))

	dir := filepath.Join(t.TempDir(), "clone")
	gitOutput(t, t.TempDir(), "clone", "-q", remote, dir)

	got, err := BranchCommit(t.Context(), dir, "other")
	if err != nil || got != want {
		t.Errorf("BranchCommit() = %q, %v, want %q", got, err, want)
	}
}

func TestBranchCommitRefusesWhatIsNotABranch(t *testing.T) {
	t.Parallel()

	dir := newRepository(t)
	gitOutput(t, dir, "tag", "v1")
	gitOutput(t, dir, "branch", "tree")

	remote := newRepository(t)
	clone := filepath.Join(t.TempDir(), "clone")
	gitOutput(t, t.TempDir(), "clone", "-q", remote, clone)

	for _, branch := range []string{"missing", "v1", "../tags/v1", "-h", "--all", "tree:sub", "tree^{tree}", "tree~0"} {
		if got, err := BranchCommit(t.Context(), dir, branch); !errors.Is(err, domain.ErrBranchNotFound) {
			t.Errorf("BranchCommit(%q) = %q, %v, want %v", branch, got, err, domain.ErrBranchNotFound)
		}
	}

	if got, err := BranchCommit(t.Context(), clone, "HEAD"); !errors.Is(err, domain.ErrBranchNotFound) {
		t.Errorf("BranchCommit(HEAD) of a clone = %q, %v, want %v", got, err, domain.ErrBranchNotFound)
	}
}

// ANA-15: ほかのブランチを書き出しても、作業中のフォルダ、索引、ブランチ、HEAD、stash、.git の中を変えない。
func TestBranchCommitStopsWhenTheContextEnds(t *testing.T) {
	t.Parallel()

	dir := newRepository(t)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	if _, err := BranchCommit(ctx, dir, "HEAD"); !errors.Is(err, context.Canceled) {
		t.Errorf("BranchCommit() error = %v, want %v", err, context.Canceled)
	}
}

func TestExportWritesTheCommitWithoutChangingTheRepository(t *testing.T) {
	t.Parallel()

	dir := newRepository(t)
	gitOutput(t, dir, "switch", "-q", "-c", "other")
	writeFile(t, filepath.Join(dir, "sub", "only.go"), "package sub\n\nfunc OnlyInOther() {}\n")
	writeFile(t, filepath.Join(dir, "sub", "only_test.go"), "package sub\n")
	writeFile(t, filepath.Join(dir, ".gitattributes"), "*_test.go export-ignore\n*.go filter=boom\n")
	writeFile(t, filepath.Join(dir, "run.sh"), "#!/bin/sh\n")

	if err := os.Chmod(filepath.Join(dir, "run.sh"), 0o700); err != nil {
		t.Fatal(err)
	}

	if err := os.Symlink("sub/only.go", filepath.Join(dir, "link.go")); err != nil {
		t.Fatal(err)
	}

	gitOutput(t, dir, "add", ".")
	gitOutput(t, dir, "commit", "-q", "-m", "other")

	commit := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD"))
	gitOutput(t, dir, "switch", "-q", "-")

	writeFile(t, filepath.Join(dir, "main.go"), "package main\n\nfunc stashed() {}\n")
	gitOutput(t, dir, "stash", "-q")
	writeFile(t, filepath.Join(dir, "sub", "sub.go"), "package sub\n\nfunc Staged() {}\n")
	gitOutput(t, dir, "add", "sub/sub.go")
	writeFile(t, filepath.Join(dir, "main.go"), "package main\n\nfunc Dirty() {}\n")
	writeFile(t, filepath.Join(dir, "new.go"), "package main\n")
	// 書き出しで使われたら失敗するフィルター。利用者の設定のプログラムを動かさないことを確かめる
	gitOutput(t, dir, "config", "filter.boom.smudge", "false")
	gitOutput(t, dir, "config", "filter.boom.required", "true")

	before := snapshot(t, dir)
	into := t.TempDir()

	got, err := Export(t.Context(), filepath.Join(dir, "sub"), commit, into)
	if err != nil {
		t.Fatal(err)
	}

	if want := filepath.Join(into, "sub"); got != want {
		t.Errorf("Export() = %q, want %q", got, want)
	}

	if after := snapshot(t, dir); after != before {
		t.Errorf("repository changed by Export()\nbefore:\n%s\nafter:\n%s", before, after)
	}

	for name, want := range map[string]string{
		"main.go":          "package main\n",
		"sub/sub.go":       "package sub\n",
		"sub/only.go":      "package sub\n\nfunc OnlyInOther() {}\n",
		"sub/only_test.go": "package sub\n",
		"link.go":          "package sub\n\nfunc OnlyInOther() {}\n",
		".gitattributes":   "*_test.go export-ignore\n*.go filter=boom\n",
		"run.sh":           "#!/bin/sh\n",
		".gitignore":       "*.log\n",
		"new.go":           "",
		"debug.log":        "",
		".git/index":       "",
	} {
		b, err := os.ReadFile(filepath.Join(into, name))
		switch {
		case want == "" && !errors.Is(err, fs.ErrNotExist):
			t.Errorf("%s: exported, want absent (err = %v)", name, err)
		case want != "" && (err != nil || string(b) != want):
			t.Errorf("%s = %q, %v, want %q", name, b, err, want)
		}
	}

	if target, err := os.Readlink(filepath.Join(into, "link.go")); err != nil || target != "sub/only.go" {
		t.Errorf("link.go links to %q, %v, want sub/only.go", target, err)
	}

	if info, err := os.Stat(filepath.Join(into, "run.sh")); err != nil || info.Mode().Perm()&0o100 == 0 {
		t.Errorf("run.sh is not executable: %v, %v", info, err)
	}
}

func TestExportLeavesASubmoduleEmpty(t *testing.T) {
	t.Parallel()

	dir := newRepository(t)
	sub := newRepository(t)
	gitOutput(t, dir, "-c", "protocol.file.allow=always", "submodule", "add", "-q", sub, "lib")
	gitOutput(t, dir, "commit", "-q", "-m", "lib")

	commit := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD"))

	into := t.TempDir()
	if _, err := Export(t.Context(), dir, commit, into); err != nil {
		t.Fatal(err)
	}

	entries, err := os.ReadDir(filepath.Join(into, "lib"))
	if err != nil || len(entries) != 0 {
		t.Errorf("lib = %v, %v, want an empty folder", entries, err)
	}
}

func TestExportOfACommitWithoutFiles(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	gitOutput(t, dir, "init", "-q")
	gitOutput(t, dir, "commit", "-q", "--allow-empty", "-m", "empty")

	commit := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD"))

	into := t.TempDir()
	if _, err := Export(t.Context(), dir, commit, into); err != nil {
		t.Fatal(err)
	}

	entries, err := os.ReadDir(into)
	if err != nil || len(entries) != 0 {
		t.Errorf("into = %v, %v, want an empty folder", entries, err)
	}
}

func TestExportOfAFolderStartingWithASpace(t *testing.T) {
	t.Parallel()

	dir := newRepository(t)
	writeFile(t, filepath.Join(dir, " sub", "a.go"), "package sub\n")
	gitOutput(t, dir, "add", ".")
	gitOutput(t, dir, "commit", "-q", "-m", "space")

	commit := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD"))
	into := t.TempDir()

	got, err := Export(t.Context(), filepath.Join(dir, " sub"), commit, into)
	if want := filepath.Join(into, " sub"); err != nil || got != want {
		t.Errorf("Export() = %q, %v, want %q", got, err, want)
	}
}

// 部分 clone で足りない中身を、取得元から取りに行くと、.git に書き込む。
func TestExportDoesNotFetchWhatAPartialCloneLacks(t *testing.T) {
	t.Parallel()

	remote := newRepository(t)
	gitOutput(t, remote, "config", "uploadpack.allowFilter", "true")
	gitOutput(t, remote, "config", "uploadpack.allowAnySHA1InWant", "true")
	gitOutput(t, remote, "switch", "-q", "-c", "other")
	writeFile(t, filepath.Join(remote, "other.go"), "package main\n\nfunc Other() {}\n")
	gitOutput(t, remote, "add", ".")
	gitOutput(t, remote, "commit", "-q", "-m", "other")
	gitOutput(t, remote, "switch", "-q", "-")

	dir := filepath.Join(t.TempDir(), "clone")
	gitOutput(t, t.TempDir(), "clone", "-q", "--filter=blob:none", fileURL(remote), dir)

	commit := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "origin/other"))
	before := gitFiles(t, dir)

	if _, err := Export(t.Context(), dir, commit, t.TempDir()); !errors.Is(err, domain.ErrPartialClone) {
		t.Errorf("Export() error = %v, want %v", err, domain.ErrPartialClone)
	}

	if after := gitFiles(t, dir); after != before {
		t.Errorf(".git changed by Export()\nbefore:\n%s\nafter:\n%s", before, after)
	}
}

// treeless clone では、ほかのブランチのツリーも手元にない。
func TestExportReportsATreelessCloneLacksTrees(t *testing.T) {
	t.Parallel()

	remote := newRepository(t)
	gitOutput(t, remote, "config", "uploadpack.allowFilter", "true")
	gitOutput(t, remote, "switch", "-q", "-c", "other")
	writeFile(t, filepath.Join(remote, "other.go"), "package main\n\nfunc Other() {}\n")
	gitOutput(t, remote, "add", ".")
	gitOutput(t, remote, "commit", "-q", "-m", "other")
	gitOutput(t, remote, "switch", "-q", "-")

	dir := filepath.Join(t.TempDir(), "clone")
	gitOutput(t, t.TempDir(), "clone", "-q", "--filter=tree:0", fileURL(remote), dir)

	commit := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "origin/other"))

	if _, err := Export(t.Context(), dir, commit, t.TempDir()); !errors.Is(err, domain.ErrPartialClone) {
		t.Errorf("Export() error = %v, want %v", err, domain.ErrPartialClone)
	}
}

func TestExportDoesNotBlameAFullCloneForAMissingCommit(t *testing.T) {
	t.Parallel()

	dir := newRepository(t)

	_, err := Export(t.Context(), dir, strings.Repeat("1", 40), t.TempDir())
	if err == nil || errors.Is(err, domain.ErrPartialClone) {
		t.Errorf("Export() error = %v, want an error other than %v", err, domain.ErrPartialClone)
	}
}

func TestExportStopsWhenTheContextEnds(t *testing.T) {
	t.Parallel()

	dir := newRepository(t)
	commit := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD"))

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	if _, err := Export(ctx, dir, commit, t.TempDir()); !errors.Is(err, context.Canceled) {
		t.Errorf("Export() error = %v, want %v", err, context.Canceled)
	}
}

func TestFolderInTakesTheFolderOfTheCommit(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		name, prefix string
		paths        []string
		want         string
	}{
		{"根", "", []string{"go.mod"}, ""},
		{"ちょうど同じ", "Service/", []string{"Service/go.mod"}, "Service/"},
		{"大文字と小文字だけが違う", "Service/", []string{"service/go.mod", "service/a.go"}, "service/"},
		{"下のフォルダ", "app/Service/", []string{"App/service/go.mod"}, "App/service/"},
		{"ちょうど同じものを先に選ぶ", "Service/", []string{"service/go.mod", "Service/go.mod"}, "Service/"},
		{"違うものが 2 つ", "Service/", []string{"service/go.mod", "SERVICE/go.mod"}, "Service/"},
		{"名前の頭だけが同じ", "Service/", []string{"service.go", "services/go.mod"}, "Service/"},
		{"ない", "Service/", []string{"go.mod"}, "Service/"},
	} {
		if got := folderIn(c.prefix, slices.Values(c.paths)); got != c.want {
			t.Errorf("%s: folderIn(%q, %v) = %q, want %q", c.name, c.prefix, c.paths, got, c.want)
		}
	}
}

// snapshot は、利用者に見えるリポジトリの様子と、.git の中のファイルの中身を並べる。
func snapshot(t *testing.T, dir string) string {
	t.Helper()

	var b strings.Builder

	b.WriteString(
		gitOutput(t, dir, "--no-optional-locks", "status", "--porcelain=v2", "--branch", "--untracked-files=all"),
	)
	b.WriteString(gitOutput(t, dir, "rev-parse", "HEAD"))
	b.WriteString(gitOutput(t, dir, "stash", "list"))

	for _, name := range []string{"main.go", "new.go", "sub/sub.go"} {
		content, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}

		b.WriteString(name + ": " + string(content))
	}

	b.WriteString(gitFiles(t, dir))

	return b.String()
}

// gitFiles は、.git の中のファイルの中身を並べる。
func gitFiles(t *testing.T, dir string) string {
	t.Helper()

	var b strings.Builder

	gitDir := os.DirFS(filepath.Join(dir, ".git"))

	var files []string

	err := fs.WalkDir(gitDir, ".", func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			files = append(files, path)
		}

		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, path := range files {
		info, err := fs.Stat(gitDir, path)
		if err != nil {
			t.Fatal(err)
		}

		content, err := fs.ReadFile(gitDir, path)
		if err != nil {
			t.Fatal(err)
		}

		fmt.Fprintf(&b, "%s %v %x\n", path, info.ModTime(), sha256.Sum256(content))
	}

	return b.String()
}
