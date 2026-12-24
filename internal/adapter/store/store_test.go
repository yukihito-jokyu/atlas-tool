package store

import (
	"encoding/binary"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

func TestSavedProjectsAndAnalysisOpenFromANewStore(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	projects := []domain.Project{
		{ID: "p1", Dir: "/src/app", Skip: []string{"vendor/", "testdata/"}},
		{ID: "p2", Dir: "/src/other", URL: "https://github.com/example/other", Branch: "release"},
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

func TestAnalysesOfDifferentIDsStaySeparate(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	s := New(dir)
	// macOS のファイル名は、大文字と小文字や、Unicode の正規化の違いを区別しない。
	ids := []string{"App", "app", "\u304c", "\u304b\u3099", "..", "../p1", "a/b", `a\b`}

	for _, id := range ids {
		if err := s.SaveAnalysis(id, &domain.Analysis{Files: []domain.File{{Path: id}}}); err != nil {
			t.Fatalf("SaveAnalysis(%q) error = %v", id, err)
		}
	}

	for _, id := range ids {
		got, err := s.Analysis(id)
		if err != nil {
			t.Fatalf("Analysis(%q) error = %v", id, err)
		}

		if got.Files[0].Path != id {
			t.Errorf("Analysis(%q) = analysis of %q", id, got.Files[0].Path)
		}
	}

	if _, err := os.Stat(filepath.Join(filepath.Dir(dir), "p1.gob")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("saved outside the folder: %v", err)
	}

	if err := s.SaveAnalysis("", sampleAnalysis()); err == nil {
		t.Error("SaveAnalysis(\"\") error = nil, want an error")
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

		setVersion(t, analysisFile(t, s, "p1"), version)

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

	if err := os.Truncate(analysisFile(t, s, "p1"), 20); err != nil {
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

// 設定のない前の版の一覧は、エラーにせず、設定を初めの値として読む
func TestProjectsWithoutSettingsAreRead(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	want := []domain.Project{{ID: "p1", Dir: "/src/app", Skip: []string{"vendor/"}}}

	s := New(dir)
	if err := s.SaveProjects(want); err != nil {
		t.Fatal(err)
	}

	setVersion(t, filepath.Join(dir, projectsFile), projectsVersionWithoutSettings)

	if got, err := s.Projects(); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Projects() = %+v, %v, want %+v", got, err, want)
	}
}

func TestSavingNoAnalysisIsAnError(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	if err := New(dir).SaveAnalysis("p1", nil); err == nil {
		t.Error("SaveAnalysis(nil) error = nil, want an error")
	}

	left, err := filepath.Glob(filepath.Join(dir, "*", "*"))
	if err != nil || len(left) > 0 {
		t.Errorf("left files %v, %v", left, err)
	}
}

func TestOpenSavesWhereTheOSFollowsLinks(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	if err := os.MkdirAll(filepath.Join(tmp, "other", "child"), 0o700); err != nil {
		t.Fatal(err)
	}

	if err := os.Symlink(filepath.Join("other", "child"), filepath.Join(tmp, "link")); err != nil {
		t.Fatal(err)
	}

	// filepath.Join は link/.. を消してしまうので、文字列でつなぐ
	s, err := Open(tmp + "/link/../original")
	if err != nil {
		t.Fatal(err)
	}

	if err := s.SaveProjects([]domain.Project{{ID: "p1"}}); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(filepath.Join(tmp, "other", "original", projectsFile)); err != nil {
		t.Errorf("saved projects not in other/original: %v", err)
	}

	if _, err := os.Stat(filepath.Join(tmp, "original")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("original next to link exists (%v), want nothing written there", err)
	}

	resolved, evalErr := filepath.EvalSymlinks(tmp)
	if evalErr != nil {
		t.Fatal(evalErr)
	}

	if want := filepath.Join(resolved, "other", "original", "repos"); s.ReposDir() != want {
		t.Errorf("ReposDir() = %s, want %s", s.ReposDir(), want)
	}

	if want := filepath.Join(resolved, "other", "original", "tmp"); s.TempDir() != want {
		t.Errorf("TempDir() = %s, want %s", s.TempDir(), want)
	}
}

// PRJ-16。解析を始めた印は、消すまで、作り直した Store からも見える。
func TestUnfinishedMarkStaysUntilCleared(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	if New(dir).Unfinished("p1") {
		t.Fatal("Unfinished() before marking = true, want false")
	}

	if err := New(dir).MarkUnfinished("p1"); err != nil {
		t.Fatal(err)
	}

	if !New(dir).Unfinished("p1") || New(dir).Unfinished("p2") {
		t.Error("Unfinished() after marking p1, want true only for p1")
	}

	if _, err := New(dir).Analysis("p1"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Analysis() with only the mark = %v, want %v", err, fs.ErrNotExist)
	}

	for range 2 {
		if err := New(dir).ClearUnfinished("p1"); err != nil {
			t.Fatal(err)
		}
	}

	if New(dir).Unfinished("p1") {
		t.Error("Unfinished() after clearing = true, want false")
	}
}

// PRJ-12。一覧から外すと、そのプロジェクトの解析結果と解析を始めた印を消し、ほかのプロジェクトのものと登録は残す。
func TestRemoveAnalysisRemovesOnlyThatProjectsResultAndMark(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	s := New(dir)
	projects := []domain.Project{{ID: "p1", Dir: "/src/app"}, {ID: "p2", Dir: "/src/other"}}

	if err := s.SaveProjects(projects); err != nil {
		t.Fatal(err)
	}

	for _, id := range []string{"p1", "p2"} {
		if err := s.SaveAnalysis(id, sampleAnalysis()); err != nil {
			t.Fatal(err)
		}

		if err := s.MarkUnfinished(id); err != nil {
			t.Fatal(err)
		}
	}

	// 2 回目は、消すものがなくてもエラーにしない
	for range 2 {
		if err := New(dir).RemoveAnalysis("p1"); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := New(dir).Analysis("p1"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Analysis(p1) after removing = %v, want %v", err, fs.ErrNotExist)
	}

	if New(dir).Unfinished("p1") {
		t.Error("Unfinished(p1) after removing = true, want false")
	}

	if _, err := New(dir).Analysis("p2"); err != nil {
		t.Errorf("Analysis(p2) = %v, want the saved analysis", err)
	}

	if !New(dir).Unfinished("p2") {
		t.Error("Unfinished(p2) = false, want the mark kept")
	}

	if got, err := New(dir).Projects(); err != nil || !reflect.DeepEqual(got, projects) {
		t.Errorf("Projects() = %v, %v, want %v", got, err, projects)
	}
}

// PRJ-16。強制終了で残った一時のフォルダを消し、保存したものは消さない。
func TestRemoveTempRemovesLeftoversAndKeepsTheSaved(t *testing.T) {
	t.Parallel()

	s := New(t.TempDir())
	if err := s.SaveProjects([]domain.Project{{ID: "p1", Dir: "/src/app"}}); err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"clone-1", "export-1", "worktree-1"} {
		leftover := filepath.Join(s.TempDir(), name, "app")
		if err := os.MkdirAll(leftover, 0o700); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(filepath.Join(leftover, "main.go"), []byte("package main\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	for range 2 {
		if err := s.RemoveTemp(); err != nil {
			t.Fatal(err)
		}
	}

	if left, err := os.ReadDir(s.TempDir()); err != nil || len(left) != 0 {
		t.Errorf("left %v, %v after RemoveTemp(), want none", left, err)
	}

	if projects, err := s.Projects(); err != nil || len(projects) != 1 {
		t.Errorf("Projects() = %+v, %v, want the saved one", projects, err)
	}
}

// PRJ-16。tmp の下にある、atlas が作ったのでないフォルダは、登録したプロジェクトかもしれないので消さない。
func TestRemoveTempKeepsFoldersAtlasDidNotMake(t *testing.T) {
	t.Parallel()

	s := New(t.TempDir())
	own := filepath.Join(s.TempDir(), "app")

	if err := os.MkdirAll(own, 0o700); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(own, "main.go"), []byte("package main\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := s.RemoveTemp(); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(filepath.Join(own, "main.go")); err != nil {
		t.Errorf("registered folder after RemoveTemp() = %v, want kept", err)
	}
}

func sampleAnalysis() *domain.Analysis {
	return &domain.Analysis{
		Commit:    "0123456789abcdef0123456789abcdef01234567",
		Condition: domain.Condition{Skip: []string{"vendor/"}, Analyzer: "build-1"},
		GoVersion: "1.23.0",
		Finished:  time.Date(2026, time.December, 7, 14, 32, 0, 0, time.UTC),
		Packages:  []domain.Package{{Path: "example.com/app/order", Dir: "order"}},
		Files:     []domain.File{{Path: "order/handler.go", Package: "example.com/app/order"}},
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
			{Package: "example.com/app/legacy", Reason: domain.ReasonType, File: "legacy/a.go", Line: 5, Skipped: true},
		},
	}
}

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

func analysisFile(t *testing.T, s *Store, id string) string {
	t.Helper()

	path, err := s.analysisPath(id)
	if err != nil {
		t.Fatal(err)
	}

	return path
}
