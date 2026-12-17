package store

import (
	"encoding/binary"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

func TestSavedProjectsAndAnalysisOpenFromANewStore(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	projects := []domain.Project{
		{ID: "p1", Dir: "/src/app", Skip: []string{"vendor/", "testdata/"}},
		{ID: "p2", Dir: "/src/other"},
	}
	analysis := sampleAnalysis()

	first := New(dir)
	if err := first.SaveProjects(projects); err != nil {
		t.Fatal(err)
	}

	if err := first.SaveAnalysis("p1", analysis); err != nil {
		t.Fatal(err)
	}

	second := New(dir)

	gotProjects, err := second.Projects()
	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(gotProjects, projects) {
		t.Errorf("Projects() = %+v, want %+v", gotProjects, projects)
	}

	got, err := second.Analysis("p1")
	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(got, analysis) {
		t.Errorf("Analysis() = %+v, want %+v", got, analysis)
	}
}

func TestSaveAnalysisReplacesThePreviousOne(t *testing.T) {
	t.Parallel()

	s := New(t.TempDir())
	if err := s.SaveAnalysis("p1", sampleAnalysis()); err != nil {
		t.Fatal(err)
	}

	newer := &domain.Analysis{Files: []domain.File{{Path: "main.go", Package: "example.com/app"}}}
	if err := s.SaveAnalysis("p1", newer); err != nil {
		t.Fatal(err)
	}

	got, err := s.Analysis("p1")
	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(got, newer) {
		t.Errorf("Analysis() = %+v, want %+v", got, newer)
	}
}

func TestNothingSavedYet(t *testing.T) {
	t.Parallel()

	s := New(filepath.Join(t.TempDir(), "not-created-yet"))

	projects, err := s.Projects()
	if err != nil || len(projects) != 0 {
		t.Errorf("Projects() = %v, %v, want no projects and no error", projects, err)
	}

	if _, err := s.Analysis("p1"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Analysis() error = %v, want fs.ErrNotExist", err)
	}
}

func TestAnalysisRejectsIDsThatAreNotOneName(t *testing.T) {
	t.Parallel()

	s := New(t.TempDir())
	for _, id := range []string{"", ".", "..", "../p1", "a/b", `a\b`} {
		if err := s.SaveAnalysis(id, sampleAnalysis()); err == nil {
			t.Errorf("SaveAnalysis(%q) error = nil, want an error", id)
		}
	}
}

func TestAnalysisOfAnotherVersionAsksToAnalyzeAgain(t *testing.T) {
	t.Parallel()

	for _, version := range []uint32{0, AnalysisVersion + 1} {
		dir := t.TempDir()

		s := New(dir)
		if err := s.SaveAnalysis("p1", sampleAnalysis()); err != nil {
			t.Fatal(err)
		}

		setVersion(t, filepath.Join(dir, analysesDir, "p1.gob"), version)

		got, err := s.Analysis("p1")
		if !errors.Is(err, domain.ErrOutdatedAnalysis) || got != nil {
			t.Errorf("version %d: Analysis() = %v, %v, want nil and domain.ErrOutdatedAnalysis", version, got, err)
		}
	}
}

func TestBrokenAnalysisIsAnErrorButNotOutdated(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	s := New(dir)
	if err := s.SaveAnalysis("p1", sampleAnalysis()); err != nil {
		t.Fatal(err)
	}

	if err := os.Truncate(filepath.Join(dir, analysesDir, "p1.gob"), 20); err != nil {
		t.Fatal(err)
	}

	if _, err := s.Analysis("p1"); err == nil || errors.Is(err, domain.ErrOutdatedAnalysis) {
		t.Errorf("Analysis() error = %v, want an error other than domain.ErrOutdatedAnalysis", err)
	}
}

func TestProjectsOfAnotherVersionAreAnError(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	s := New(dir)
	if err := s.SaveProjects([]domain.Project{{ID: "p1", Dir: "/src/app"}}); err != nil {
		t.Fatal(err)
	}

	setVersion(t, filepath.Join(dir, projectsFile), ProjectsVersion+1)

	if projects, err := s.Projects(); err == nil {
		t.Errorf("Projects() = %v, nil, want an error", projects)
	}
}

func sampleAnalysis() *domain.Analysis {
	return &domain.Analysis{
		Packages: []domain.Package{{Path: "example.com/app/order", Dir: "order"}},
		Files:    []domain.File{{Path: "order/handler.go", Package: "example.com/app/order"}},
		Functions: []domain.Function{
			{
				FullName:  "example.com/app/order.Create",
				Name:      "Create",
				File:      "order/handler.go",
				StartLine: 10,
				EndLine:   20,
				Comment:   "Create は注文を作る。\n",
			},
		},
		Calls: []domain.Call{
			{
				Caller: "example.com/app/order.Create",
				Callee: "example.com/app/order.save",
				File:   "order/handler.go",
				Line:   12,
				Order:  1,
				Kind:   domain.CallDirect,
			},
		},
		Entries: []domain.Entry{
			{
				Method:     "POST",
				Path:       "/orders",
				Handler:    "example.com/app/order.Create",
				File:       "main.go",
				Line:       8,
				Middleware: []string{"example.com/app/auth.Require"},
			},
		},
		Unreadable: []domain.Unreadable{
			{Package: "example.com/app/broken", Reason: domain.ReasonSyntax, File: "broken/a.go", Line: 3},
		},
	}
}

// 保存したファイルの版を書き換えて、古い版や新しい版のファイルを作る。
func setVersion(t *testing.T, path string, version uint32) {
	t.Helper()

	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	header := make([]byte, 8)
	if _, err := f.ReadAt(header, 0); err != nil {
		t.Fatal(err)
	}

	binary.BigEndian.PutUint32(header[4:], version)

	if _, err := f.WriteAt(header, 0); err != nil {
		t.Fatal(err)
	}
}
