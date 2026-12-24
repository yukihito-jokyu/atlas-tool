package git

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// 下のフォルダから開くと、そのフォルダから数えたパスで、コミットの中身を読む。作業中のフォルダを変えても、コミットのまま読む
func TestOpenCommitReadsTheCommitFromASubfolder(t *testing.T) {
	t.Parallel()

	dir := newRepository(t)
	writeFile(t, filepath.Join(dir, "sub", "deep", "deep.go"), "package deep\n")

	if err := os.Symlink("sub.go", filepath.Join(dir, "sub", "link.go")); err != nil {
		t.Fatal(err)
	}

	gitOutput(t, dir, "add", ".")
	gitOutput(t, dir, "commit", "-q", "-m", "second")

	commit := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD"))
	writeFile(t, filepath.Join(dir, "sub", "sub.go"), "package changed\n")

	tree, err := OpenCommit(t.Context(), filepath.Join(dir, "sub"), commit)
	if err != nil {
		t.Fatal(err)
	}

	var reading sync.WaitGroup

	for _, c := range []struct{ path, want string }{{"sub.go", "package sub\n"}, {"deep/deep.go", "package deep\n"}} {
		reading.Go(func() {
			size, ok := tree.Size(c.path)
			got, err := tree.Read(c.path)

			if !ok || size != int64(len(c.want)) || err != nil || string(got) != c.want {
				t.Errorf("%s = %d %v %q, %v, want %q", c.path, size, ok, got, err, c.want)
			}
		})
	}

	reading.Wait()

	// リンクと、フォルダの外のファイルは、普通のファイルとして読まない
	for _, path := range []string{"link.go", "main.go", "../main.go"} {
		if _, ok := tree.Size(path); ok {
			t.Errorf("Size(%s) found, want none", path)
		}
	}

	if err := tree.Close(); err != nil {
		t.Errorf("Close() = %v", err)
	}
}

// 下のフォルダから開くと、そのフォルダから数えたパスで、リンクをたどらずに種類を返す。フォルダの外のファイルは、ないものとする
func TestOpenCommitTellsTypes(t *testing.T) {
	t.Parallel()

	tree := linkedCommit(t)

	for path, want := range map[string]fs.FileMode{
		"sub.go": 0, "conf": fs.ModeDir, "atlas.yml": fs.ModeSymlink, "module": fs.ModeIrregular,
	} {
		if got, err := tree.Type(path); got != want || err != nil {
			t.Errorf("Type(%s) = %v, %v, want %v", path, got, err, want)
		}
	}

	for _, path := range []string{"none.yml", "main.go", "../main.go", "con"} {
		if _, err := tree.Type(path); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("Type(%s) error = %v, want %v", path, err, fs.ErrNotExist)
		}
	}
}

// リンクの指す先を読む。リンクとサブモジュールは、普通のファイルとして読まない
func TestOpenCommitReadsLinks(t *testing.T) {
	t.Parallel()

	tree := linkedCommit(t)

	if got, err := tree.Readlink("atlas.yml"); got != "conf/rules.yml" || err != nil {
		t.Errorf("Readlink(atlas.yml) = %q, %v, want conf/rules.yml", got, err)
	}

	if _, err := tree.Readlink("sub.go"); err == nil {
		t.Error("Readlink(sub.go) succeeded, want an error")
	}

	for _, path := range []string{"atlas.yml", "module"} {
		if _, ok := tree.Size(path); ok {
			t.Errorf("Size(%s) found, want none", path)
		}

		if _, err := tree.Read(path); err == nil {
			t.Errorf("Read(%s) succeeded, want an error", path)
		}
	}
}

func TestOpenCommitOfAMissingCommit(t *testing.T) {
	t.Parallel()

	if _, err := OpenCommit(t.Context(), newRepository(t), strings.Repeat("0", 40)); err == nil {
		t.Error("OpenCommit() succeeded, want an error")
	}
}

// linkedCommit は、sub に、conf/rules.yml を指す atlas.yml のリンクと、サブモジュールの module を足したコミットを、sub から開く。
func linkedCommit(t *testing.T) *CommitTree {
	t.Helper()

	dir := newRepository(t)
	writeFile(t, filepath.Join(dir, "sub", "conf", "rules.yml"), "rules: []\n")

	if err := os.Symlink("conf/rules.yml", filepath.Join(dir, "sub", "atlas.yml")); err != nil {
		t.Fatal(err)
	}

	first := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD"))
	gitOutput(t, dir, "add", ".")
	gitOutput(t, dir, "update-index", "--add", "--cacheinfo", "160000,"+first+",sub/module")
	gitOutput(t, dir, "commit", "-q", "-m", "second")

	tree, err := OpenCommit(t.Context(), filepath.Join(dir, "sub"), "HEAD")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = tree.Close() })

	return tree
}
