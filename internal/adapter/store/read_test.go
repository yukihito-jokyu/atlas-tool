package store

import (
	"slices"
	"testing"
)

var savedRead = []string{"cmd/api/main.go", "internal/handler/order.go"}

// TUR-06。atlas を起動し直して開き直した Store でも、プロジェクトごとに読める
func TestReadFilesAreReadBackPerProject(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	if err := New(dir).SaveReadFiles("p1", savedRead); err != nil {
		t.Fatal(err)
	}

	if got, err := New(dir).ReadFiles("p1"); err != nil || !slices.Equal(got, savedRead) {
		t.Errorf("ReadFiles(p1) = %v, %v, want %v", got, err, savedRead)
	}

	if got, err := New(dir).ReadFiles("p2"); err != nil || len(got) != 0 {
		t.Errorf("ReadFiles(p2) = %v, %v, want none", got, err)
	}
}

// 空として読むと、次に読んだときに、ほかの記録が消える
func TestReadFilesOfAnotherVersionAreAnError(t *testing.T) {
	t.Parallel()

	s := New(t.TempDir())

	path, err := s.projectPath(readDir, "p1")
	if err != nil {
		t.Fatal(err)
	}

	if err = save(path, ReadVersion+1, savedRead); err != nil {
		t.Fatal(err)
	}

	if got, err := s.ReadFiles("p1"); err == nil {
		t.Errorf("ReadFiles() = %v, nil, want an error", got)
	}
}

// PRJ-12
func TestRemoveReadFilesRemovesOnlyThatProjects(t *testing.T) {
	t.Parallel()

	s := New(t.TempDir())
	for _, id := range []string{"p1", "p2"} {
		if err := s.SaveReadFiles(id, savedRead); err != nil {
			t.Fatal(err)
		}
	}

	if err := s.RemoveReadFiles("p1"); err != nil {
		t.Fatal(err)
	}

	if err := s.RemoveReadFiles("p1"); err != nil {
		t.Errorf("RemoveReadFiles() again = %v, want nil", err)
	}

	if got, err := s.ReadFiles("p1"); err != nil || len(got) != 0 {
		t.Errorf("ReadFiles(p1) after removing = %v, %v, want none", got, err)
	}

	if got, err := s.ReadFiles("p2"); err != nil || !slices.Equal(got, savedRead) {
		t.Errorf("ReadFiles(p2) = %v, %v, want what was saved", got, err)
	}
}
