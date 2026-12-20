package store

import (
	"errors"
	"io/fs"
	"reflect"
	"testing"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

var ends = []domain.ChangeEnd{domain.EndBefore, domain.EndAfter}

// 変更の前と後の解析結果は、プロジェクトの解析結果とも、互いとも別に保存する。
func TestComparedAnalysesAreKeptApart(t *testing.T) {
	t.Parallel()

	s := New(t.TempDir())
	saveCompared(t, s, "p1")

	for _, end := range ends {
		got, err := s.Compared("p1", end)
		if err != nil || !reflect.DeepEqual(got, analyzed(string(end))) {
			t.Errorf("Compared(%s) = %+v, %v, want what was saved", end, got, err)
		}
	}

	if got, err := s.Analysis("p1"); err != nil || got.Commit != "work" {
		t.Errorf("Analysis() = %+v, %v, want the analysis of the project", got, err)
	}
}

// PRJ-12
func TestRemoveAnalysisRemovesTheComparedAnalyses(t *testing.T) {
	t.Parallel()

	s := New(t.TempDir())
	saveCompared(t, s, "p1")
	saveCompared(t, s, "p2")

	if err := s.RemoveAnalysis("p1"); err != nil {
		t.Fatal(err)
	}

	for _, end := range ends {
		if _, err := s.Compared("p1", end); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("Compared(p1, %s) after removing = %v, want %v", end, err, fs.ErrNotExist)
		}

		if _, err := s.Compared("p2", end); err != nil {
			t.Errorf("Compared(p2, %s) = %v, want the saved analysis", end, err)
		}
	}
}

func saveCompared(t *testing.T, s *Store, id string) {
	t.Helper()

	if err := s.SaveAnalysis(id, analyzed("work")); err != nil {
		t.Fatal(err)
	}

	for _, end := range ends {
		if err := s.SaveCompared(id, end, analyzed(string(end))); err != nil {
			t.Fatal(err)
		}
	}
}

func analyzed(commit string) *domain.Analysis {
	a := sampleAnalysis()
	a.Commit = commit

	return a
}
