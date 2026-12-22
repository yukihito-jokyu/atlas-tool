package usecase

import (
	"errors"
	"reflect"
	"slices"
	"strconv"
	"sync"
	"testing"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

var (
	onBranch   = domain.MarkScope{Branch: "feature/a"}
	inWorktree = domain.MarkScope{Branch: "feature/a", Worktree: true}
)

// DIF-10、DIF-11。印は、ブランチと作業中の変更で分かれ、何度付けても外しても、同じ印になる。付け直すと、指紋を変える
func TestMarksAreKeptPerScope(t *testing.T) {
	t.Parallel()

	saved := &savedProjects{projects: []domain.Project{{ID: "p1", Dir: "/src/app"}}}
	u := newProjects(saved, "")

	for _, step := range []struct {
		scope        domain.MarkScope
		name, digest string
		checked      bool
		repeated     int
	}{
		{onBranch, "m.A", "a1", true, 2},
		{onBranch, "m.B", "b1", true, 1},
		{onBranch, "m.C", "c1", true, 1},
		{onBranch, "m.B", "b2", true, 1},
		{inWorktree, "m.A", "a1", true, 1},
		{onBranch, "m.A", "", false, 2},
	} {
		for range step.repeated {
			mark := domain.Mark{Scope: step.scope, FullName: step.name, Digest: step.digest}
			if err := u.Mark("p1", mark, step.checked); err != nil {
				t.Fatal(err)
			}
		}
	}

	for scope, want := range map[domain.MarkScope][]domain.Mark{
		onBranch: {
			{Scope: onBranch, FullName: "m.B", Digest: "b2"},
			{Scope: onBranch, FullName: "m.C", Digest: "c1"},
		},
		inWorktree:       {{Scope: inWorktree, FullName: "m.A", Digest: "a1"}},
		{Branch: "main"}: {},
	} {
		if got, err := u.Marked("p1", scope); err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("Marked(%+v) = %v, %v, want %v", scope, got, err, want)
		}
	}
}

// 続けて押した印は、どれも残る
func TestMarksSentTogetherAreAllKept(t *testing.T) {
	t.Parallel()

	saved := &savedProjects{projects: []domain.Project{{ID: "p1", Dir: "/src/app"}}}
	u := newProjects(saved, "")

	const sent = 20

	var wg sync.WaitGroup
	for i := range sent {
		wg.Go(func() {
			if err := u.Mark("p1", domain.Mark{Scope: onBranch, FullName: strconv.Itoa(i)}, true); err != nil {
				t.Error(err)
			}
		})
	}

	wg.Wait()

	if got, err := u.Marked("p1", onBranch); err != nil || len(got) != sent {
		t.Errorf("Marked() = %v, %v, want %d marks", got, err, sent)
	}
}

// 外した後に印を書き戻すと、同じフォルダを追加し直したときに、前の印が出る
func TestMarksOfAProjectNotRegisteredAreNotFound(t *testing.T) {
	t.Parallel()

	saved := &savedProjects{projects: []domain.Project{{ID: "p1", Dir: "/src/app"}}}
	u := newProjects(saved, "")

	if err := u.Mark("p2", domain.Mark{Scope: onBranch, FullName: "m.A"}, true); !errors.Is(err, ErrProjectNotFound) {
		t.Errorf("Mark() error = %v, want %v", err, ErrProjectNotFound)
	}

	if _, err := u.Marked("p2", onBranch); !errors.Is(err, ErrProjectNotFound) {
		t.Errorf("Marked() error = %v, want %v", err, ErrProjectNotFound)
	}

	if saved.marks != nil {
		t.Errorf("saved marks %v, want none", saved.marks)
	}
}

// PRJ-12
func TestRemoveDeletesTheMarks(t *testing.T) {
	t.Parallel()

	saved := &savedProjects{projects: []domain.Project{{ID: "p1", Dir: "/src/app"}, {ID: "p2", Dir: "/src/b"}}}
	u := newProjects(saved, "")

	for _, id := range []string{"p1", "p2"} {
		if err := u.Mark(id, domain.Mark{Scope: onBranch, FullName: "m.A"}, true); err != nil {
			t.Fatal(err)
		}
	}

	if err := u.Remove("p1"); err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(saved.unmarked, []string{"p1"}) || len(saved.marks["p2"]) != 1 {
		t.Errorf("removed marks of %v, kept %v, want only p1 removed", saved.unmarked, saved.marks)
	}
}
