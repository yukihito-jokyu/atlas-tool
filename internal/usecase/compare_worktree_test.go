package usecase

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// DIF-02。今いるコミットと、作業中の中身を解析する。ブランチと比べる先は使わず、コミットの数も出さない。
func TestWorktreeIsComparedWithTheCurrentCommit(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		currentErr error
		branch     string
	}{
		"on a branch": {nil, "work"},
		"detached":    {domain.ErrDetachedHead, ""},
	} {
		synctest.Test(t, func(t *testing.T) {
			c := newComparing(t)
			c.dirty = true
			c.currentErr, c.defaultErr = tc.currentErr, domain.ErrNoDefaultBranch
			u := startComparing(t, c, c.load, nil)

			got := analyzedComparison(t, u, Selection{Worktree: true, Branch: "gone", Base: "gone"})
			if changed := got.Review.Changed; changed != 1 {
				t.Errorf("%s: Read() changed %d functions, want 1", name, changed)
			}

			got.Review = domain.ChangeReview{}

			want := Comparison{
				State: domain.ProjectAnalyzed, Worktree: true, Branch: tc.branch, Current: tc.branch != "",
				Compared: CommitPair{Base: tipWork, Head: treeEdited, Worktree: true}, Dir: c.projects[0].Dir,
			}
			if fmt.Sprint(got) != fmt.Sprint(want) {
				t.Errorf("%s: Read() = %+v, want %+v", name, got, want)
			}

			if want := []string{tipWork, "working " + treeEdited}; !slices.Equal(c.loads, want) {
				t.Errorf("%s: analyzed %q, want %q", name, c.loads, want)
			}

			if saved, err := c.Analysis("p1"); err == nil {
				t.Errorf("%s: saved %+v as the analysis of the project, want none", name, saved)
			}
		})
	}
}

// 解析している間にフォルダが変わっても、古い結果を出さず、自分からは解析し直さない。頼まれれば、今の中身だけを解析する。
func TestEditingWhileAnalyzingDoesNotShowTheOldResult(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		c, stuck := newStuck(t)
		u := startComparing(t, c, stuck.load, nil)
		worktree := Selection{Worktree: true}

		if _, err := u.Start(t.Context(), "p1", worktree); err != nil {
			t.Fatal(err)
		}

		synctest.Wait()

		c.tree = "next-tree"

		close(stuck.next)
		synctest.Wait()

		if got := comparisonOf(t, u, worktree); got.State != domain.ProjectNotAnalyzed {
			t.Errorf("Read() after an edit = %+v, want not analyzed", got)
		}

		if want := []string{tipWork, "working " + treeEdited}; !slices.Equal(stuck.started, want) {
			t.Errorf("analyzed %q, want %q", stuck.started, want)
		}

		if got := analyzedComparison(t, u, worktree); got.State != domain.ProjectAnalyzed {
			t.Errorf("Read() after asking again = %+v, want analyzed", got)
		}

		if want := "working next-tree"; len(stuck.started) != 3 || stuck.started[2] != want {
			t.Errorf("analyzed %q, want only %q again", stuck.started, want)
		}
	})
}

// 調べ直すまで、深さを変えても、結果は比べたときの中身のままにする。保存した結果がもうなければ、今の中身の結果に替えず、理由を返す。
func TestWorktreeResultOfTheContentsTaken(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		c := newComparing(t)
		c.head, c.tree = strings.Repeat("a", 40), strings.Repeat("b", 40)
		u := startComparing(t, c, c.load, nil)
		now := Selection{Worktree: true}
		want := analyzedComparison(t, u, now)
		taken := Selection{Worktree: true, Taken: domain.Snapshot{Head: c.head, Tree: c.tree}}

		c.tree = strings.Repeat("c", 40)

		if got := comparisonOf(t, u, taken); fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("Read() of the contents taken after an edit = %+v, want %+v", got, want)
		}

		if got := comparisonOf(t, u, now); got.State != domain.ProjectNotAnalyzed {
			t.Errorf("Read() after an edit = %+v, want not analyzed", got)
		}

		// 解析は、いつも今の中身で始める
		if got, err := u.Start(t.Context(), "p1", taken); err != nil || got.Compared.Head != c.tree {
			t.Errorf("Start() = %+v, %v, want the contents of now", got, err)
		}

		synctest.Wait()

		if got := comparisonOf(t, u, taken); got.State != domain.ProjectFailed ||
			!errors.Is(got.Err, domain.ErrWorktreeMoved) {
			t.Errorf("Read() of contents whose result is gone = %+v, want %v", got, domain.ErrWorktreeMoved)
		}

		for _, bad := range []domain.Snapshot{{Head: "--all", Tree: c.tree}, {Head: c.head}} {
			_, err := u.Read(t.Context(), "p1", Selection{Worktree: true, Taken: bad}, 0)
			if !errors.Is(err, ErrBadCommit) {
				t.Errorf("Read(%+v) error = %v, want %v", bad, err, ErrBadCommit)
			}
		}
	})
}

func TestWorktreeFiles(t *testing.T) {
	t.Parallel()

	c := newComparing(t)
	u := NewCompareUsecase(c, c.load, c.comparisonGit(), analyzer, time.Now)

	if got, err := u.WorktreeFiles(t.Context(), "p1"); err != nil || len(got.Files) != 1 || got.Err != nil {
		t.Errorf("WorktreeFiles() = %+v, %v, want 1 file", got, err)
	}

	head, tree := strings.Repeat("a", 40), strings.Repeat("b", 40)
	pair := CommitPair{Base: head, Head: tree, Worktree: true}

	if got, err := u.Files(t.Context(), "p1", pair); err != nil || len(got.Files) != 1 {
		t.Errorf("Files() = %+v, %v, want 1 file", got, err)
	}

	if got, err := u.Diff(t.Context(), "p1", pair, "b.go"); err != nil || got.File.Path != head+".."+tree {
		t.Errorf("Diff() = %+v, %v, want it read from the working tree", got, err)
	}

	u.Forget("p1")

	if want := []string{c.projects[0].Dir}; !slices.Equal(c.forgotten, want) {
		t.Errorf("Forget() removed the copies of %q, want %q", c.forgotten, want)
	}
}

func TestWorktreeThatCannotBeCompared(t *testing.T) {
	t.Parallel()

	c := newComparing(t)
	u := NewCompareUsecase(c, c.load, c.comparisonGit(), analyzer, time.Now)

	for _, reason := range []error{domain.ErrBranchNotFound, domain.ErrWorktreeUnreadable} {
		c.treeErr = fmt.Errorf("take: %w", reason)

		if got, err := u.WorktreeFiles(t.Context(), "p1"); err != nil || !errors.Is(got.Err, reason) {
			t.Errorf("WorktreeFiles() = %+v, %v, want %v", got, err, reason)
		}

		if got := comparisonOf(t, u, Selection{Worktree: true}); !errors.Is(got.Err, reason) || !got.Worktree {
			t.Errorf("Read() = %+v, want %v of the working tree", got, reason)
		}
	}

	c.treeErr = errors.New("git broke")

	if _, err := u.WorktreeFiles(t.Context(), "p1"); err == nil {
		t.Error("WorktreeFiles() without git = nil error, want the failure")
	}

	if _, err := u.WorktreeFiles(t.Context(), "p2"); !errors.Is(err, ErrProjectNotFound) {
		t.Errorf("WorktreeFiles(p2) error = %v, want %v", err, ErrProjectNotFound)
	}
}
