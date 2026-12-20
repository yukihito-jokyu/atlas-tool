package web

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
	"github.com/yukihito-jokyu/atlas-tool/internal/usecase"
)

// DIF-04
func TestChangedFilesAPI(t *testing.T) {
	t.Parallel()

	changes := &comparisons{files: usecase.ChangedFiles{Files: []domain.ChangedFile{
		{Path: "a.go", Status: domain.ChangeModified, Added: 3, Deleted: 2},
		{Path: "\xff.png", OldPath: "../日本.png", Status: domain.ChangeRenamed, Binary: true},
		{Path: "b.txt", OldPath: "\xfe.txt", Status: domain.ChangeRenamed},
		{Path: "lib", Status: domain.ChangeType, Submodule: true, Added: 1},
	}}}
	base := startServerWith(t, slog.New(slog.DiscardHandler), &projectList{changes: changes})
	files := base + "/api/projects/app/changes/files?baseCommit=b1&headCommit=h1"

	want := `{"problem":"","files":[` +
		`{"path":"a.go","oldPath":"","status":"modified","binary":false,"submodule":false,"added":3,"deleted":2},` +
		`{"path":"\"\\xff.png\"","oldPath":"../日本.png","status":"renamed","binary":true,"submodule":false,` +
		`"added":0,"deleted":0},` +
		`{"path":"b.txt","oldPath":"\"\\xfe.txt\"","status":"renamed","binary":false,"submodule":false,` +
		`"added":0,"deleted":0},` +
		`{"path":"lib","oldPath":"","status":"type","binary":false,"submodule":true,"added":1,"deleted":0}]}` + "\n"
	if status, _, body := get(t, files); status != http.StatusOK || body != want {
		t.Errorf("GET changes/files = %d\n%s\nwant\n%s", status, body, want)
	}

	if want := []string{"app b1 h1"}; !slices.Equal(changes.asked, want) {
		t.Errorf("asked for %q, want %q", changes.asked, want)
	}

	changes.files = usecase.ChangedFiles{Err: fmt.Errorf("merge base: %w", domain.ErrNoMergeBase)}

	want = `{"problem":"noMergeBase","files":[]}` + "\n"
	if status, _, body := get(t, files); status != http.StatusOK || body != want {
		t.Errorf("GET changes/files = %d %s, want 200 %s", status, body, want)
	}
}

func TestFileDiffAPI(t *testing.T) {
	t.Parallel()

	changes := &comparisons{diff: domain.FileDiff{
		Before: domain.KindFile, After: domain.KindExecutable,
		Hunks: []domain.DiffHunk{{Old: 4, New: 5, Lines: []domain.DiffLine{
			{Kind: domain.LineSame, Tokens: []domain.Token{}},
			{
				Kind:   domain.LineDeleted,
				Tokens: []domain.Token{{Text: "x "}, {Text: "// é", Kind: domain.TokenComment}},
				CR:     true,
			},
			{Kind: domain.LineAdded, Tokens: []domain.Token{{Text: "\xe9"}}, Cut: 9, NoNewline: true},
		}}},
		Omitted: 2,
	}}
	base := startServerWith(t, slog.New(slog.DiscardHandler), &projectList{changes: changes})
	url := base + "/api/projects/app/changes/diff?baseCommit=b1&headCommit=h1&file=..%2Fa%23b%26c.go"

	want := `{"before":"file","after":"executable","hunks":[{"old":4,"new":5,"lines":[` +
		`{"kind":"same","tokens":[]},` +
		`{"kind":"deleted","tokens":[{"text":"x ","kind":""},{"text":"// é","kind":"comment"}],"cr":true},` +
		`{"kind":"added","tokens":[{"text":"�","kind":""}],"cut":9,"noNewline":true}]}],` +
		`"omitted":2,"replaced":true}` + "\n"
	if status, _, body := get(t, url); status != http.StatusOK || body != want {
		t.Errorf("GET changes/diff = %d\n%s\nwant\n%s", status, body, want)
	}

	if want := []string{"app b1 h1 ../a#b&c.go"}; !slices.Equal(changes.asked, want) {
		t.Errorf("asked for %q, want %q", changes.asked, want)
	}

	changes.diff = domain.FileDiff{After: domain.KindFile}

	want = `{"before":"","after":"file","hunks":[],"omitted":0,"replaced":false}` + "\n"
	if _, _, body := get(t, url); body != want {
		t.Errorf("GET changes/diff of an empty file = %s, want %s", body, want)
	}
}

// DIF-02。比べたときの中身がなくなっていれば、変更にないファイルと見分けて返す。
func TestWorktreeFilesAPI(t *testing.T) {
	t.Parallel()

	changes := &comparisons{files: usecase.ChangedFiles{Files: make([]domain.ChangedFile, 2)}}
	base := startServerWith(t, slog.New(slog.DiscardHandler), &projectList{changes: changes}) +
		"/api/projects/app/changes/"
	commits := "?baseCommit=b1&headCommit=t1&worktree=1"

	check := func(path, want string) {
		t.Helper()

		if status, _, body := get(t, base+path); status != http.StatusOK || body != want+"\n" {
			t.Errorf("GET changes/%s = %d %s, want 200 %s", path, status, body, want)
		}
	}

	check("worktree", `{"problem":"","files":2}`)

	changes.files = usecase.ChangedFiles{Err: domain.ErrWorktreeUnreadable}

	check("worktree", `{"problem":"worktreeUnreadable","files":0}`)

	changes.files = usecase.ChangedFiles{Err: domain.ErrWorktreeMoved}

	check("files"+commits, `{"problem":"worktreeMoved","files":[]}`)

	changes.err = fmt.Errorf("read: %w", domain.ErrWorktreeMoved)

	check("diff"+commits+"&file=a.go",
		`{"problem":"worktreeMoved","before":"","after":"","hunks":[],"omitted":0,"replaced":false}`)

	if want := []string{"app b1 t1 worktree", "app b1 t1 worktree a.go"}; !slices.Equal(changes.asked, want) {
		t.Errorf("asked for %q, want %q", changes.asked, want)
	}
}

func TestChangedFilesAPIFailures(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		err    error
		status int
		logged bool
	}{
		{usecase.ErrProjectNotFound, http.StatusNotFound, false},
		{domain.ErrNotChanged, http.StatusNotFound, false},
		{usecase.ErrBadCommit, http.StatusBadRequest, false},
		{errors.New("git broke"), http.StatusInternalServerError, true},
	} {
		for _, path := range []string{"files", "diff", "worktree"} {
			var record bytes.Buffer

			changes := &comparisons{err: fmt.Errorf("read: %w", tc.err)}
			base := startServerWith(t, slog.New(slog.NewTextHandler(&record, nil)), &projectList{changes: changes})

			status, _, body := get(t, base+"/api/projects/app/changes/"+path)
			if status != tc.status || strings.Contains(body, "git broke") ||
				strings.Contains(record.String(), "git broke") != tc.logged {
				t.Errorf(
					"%v: GET changes/%s = %d %q, record %q, want %d",
					tc.err,
					path,
					status,
					body,
					record.String(),
					tc.status,
				)
			}
		}
	}
}
