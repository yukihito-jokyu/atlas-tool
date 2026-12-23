package git

import (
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

func TestOpenCommitOfAMissingCommit(t *testing.T) {
	t.Parallel()

	if _, err := OpenCommit(t.Context(), newRepository(t), strings.Repeat("0", 40)); err == nil {
		t.Error("OpenCommit() succeeded, want an error")
	}
}
