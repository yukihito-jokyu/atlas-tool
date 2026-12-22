package store

import (
	"reflect"
	"testing"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

var savedMarks = []domain.Mark{
	{Scope: domain.MarkScope{Branch: "feature/a"}, FullName: "m/order.CalcTotal", Digest: "d1"},
	{Scope: domain.MarkScope{Branch: "feature/a", Worktree: true}, FullName: "m/order.Quote", Digest: "d2"},
}

// DIF-10。開き直した Store でも、プロジェクトごとに読める
func TestMarksAreReadBackPerProject(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	if err := New(dir).SaveMarks("p1", savedMarks); err != nil {
		t.Fatal(err)
	}

	if got, err := New(dir).Marks("p1"); err != nil || !reflect.DeepEqual(got, savedMarks) {
		t.Errorf("Marks(p1) = %+v, %v, want %+v", got, err, savedMarks)
	}

	if got, err := New(dir).Marks("p2"); err != nil || len(got) != 0 {
		t.Errorf("Marks(p2) = %+v, %v, want none", got, err)
	}
}

// 空として読むと、次に印を付けたときに、ほかの印が消える
func TestMarksOfAnotherVersionAreAnError(t *testing.T) {
	t.Parallel()

	s := New(t.TempDir())

	path, err := s.projectPath(marksDir, "p1")
	if err != nil {
		t.Fatal(err)
	}

	if err = save(path, MarksVersion+1, savedMarks); err != nil {
		t.Fatal(err)
	}

	if got, err := s.Marks("p1"); err == nil {
		t.Errorf("Marks() = %+v, nil, want an error", got)
	}
}

// DIF-11。中身の指紋のない前の版の印は、今の中身と照らせないので、捨てる
func TestMarksWithoutDigestsAreDropped(t *testing.T) {
	t.Parallel()

	s := New(t.TempDir())

	path, err := s.projectPath(marksDir, "p1")
	if err != nil {
		t.Fatal(err)
	}

	if err = save(path, marksVersionWithoutDigest, savedMarks); err != nil {
		t.Fatal(err)
	}

	if got, err := s.Marks("p1"); err != nil || len(got) != 0 {
		t.Errorf("Marks() = %+v, %v, want none", got, err)
	}
}

// PRJ-12
func TestRemoveMarksRemovesOnlyThatProjects(t *testing.T) {
	t.Parallel()

	s := New(t.TempDir())
	for _, id := range []string{"p1", "p2"} {
		if err := s.SaveMarks(id, savedMarks); err != nil {
			t.Fatal(err)
		}
	}

	if err := s.RemoveMarks("p1"); err != nil {
		t.Fatal(err)
	}

	if err := s.RemoveMarks("p1"); err != nil {
		t.Errorf("RemoveMarks() again = %v, want nil", err)
	}

	if got, err := s.Marks("p1"); err != nil || len(got) != 0 {
		t.Errorf("Marks(p1) after removing = %+v, %v, want none", got, err)
	}

	if got, err := s.Marks("p2"); err != nil || !reflect.DeepEqual(got, savedMarks) {
		t.Errorf("Marks(p2) = %+v, %v, want what was saved", got, err)
	}
}
