package usecase

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// HOT-06。注意度の高い順に並べ、同じ注意度はパスの順にする。変更回数は、プロジェクトのフォルダの、since からの履歴で数える
func TestHotspotsAreOrderedByScore(t *testing.T) {
	t.Parallel()

	since := time.Date(2026, time.September, 23, 0, 0, 0, 0, time.UTC)
	saved := &savedProjects{
		projects: []domain.Project{{ID: "shop-api", Dir: "/repo/shop-api"}},
		analyses: map[string]*domain.Analysis{"shop-api": {
			Files: []domain.File{
				{Path: "a.go"}, {Path: "b.go"}, {Path: "c.go"}, {Path: "d.go"}, {Path: "e.go"}, {Path: "e_test.go"},
			},
			Functions: []domain.Function{
				{FullName: "m.E", File: "e.go"},
				{FullName: "m.TestE", File: "e_test.go"},
			},
			Uses: []domain.Use{
				{File: "a.go", UsedFile: "b.go"},
				{File: "a.go", UsedFile: "c.go"},
				{File: "b.go", UsedFile: "e.go"},
				{File: "c.go", UsedFile: "e.go"},
			},
			Calls: []domain.Call{{Caller: "m.TestE", Callee: "m.E", File: "e_test.go", Kind: domain.CallDirect}},
		}},
	}

	var asked []string

	counts := func(_ context.Context, dir, _ string, from time.Time) (map[string]int, error) {
		asked = append(asked, dir+" "+from.Format(time.DateOnly))

		return map[string]int{"b.go": 2, "c.go": 2, "e.go": 7, "d.go": 4}, nil
	}

	u := NewProjectsUsecase(saved, findGoModAtTop, ProjectGit{ChangeCounts: counts}, home, fakeRuns(nil))

	got, err := u.Hotspots(t.Context(), "shop-api", since)
	if err != nil {
		t.Fatal(err)
	}

	// e.go は 2 × 7、b.go と c.go は 1 × 2 × 1.5、d.go は使われていないので 0
	want := []domain.Hotspot{
		{Path: "e.go", Users: 2, Changes: 7, Tested: true},
		{Path: "b.go", Users: 1, Changes: 2},
		{Path: "c.go", Users: 1, Changes: 2},
		{Path: "a.go"},
		{Path: "d.go", Changes: 4},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Hotspots() = %+v, want %+v", got, want)
	}

	if want := []string{"/repo/shop-api 2026-09-23"}; !reflect.DeepEqual(asked, want) {
		t.Errorf("ChangeCounts was asked %v, want %v", asked, want)
	}
}

func TestHotspotsFailWhenTheHistoryCannotBeRead(t *testing.T) {
	t.Parallel()

	readErr := errors.New("git rev-list: exit status 128")
	counts := func(context.Context, string, string, time.Time) (map[string]int, error) { return nil, readErr }
	u := NewProjectsUsecase(packagesSaved(), findGoModAtTop, ProjectGit{ChangeCounts: counts}, home, fakeRuns(nil))

	if _, err := u.Hotspots(t.Context(), "shop-api", time.Time{}); !errors.Is(err, readErr) {
		t.Errorf("Hotspots() error = %v, want %v", err, readErr)
	}
}

// 履歴を読む前に、プロジェクトと解析結果を確かめる
func TestHotspotsWithoutAProjectOrAnalysis(t *testing.T) {
	t.Parallel()

	counts := func(context.Context, string, string, time.Time) (map[string]int, error) {
		t.Error("ChangeCounts was called")

		return map[string]int{}, nil
	}
	u := NewProjectsUsecase(packagesSaved(), findGoModAtTop, ProjectGit{ChangeCounts: counts}, home, fakeRuns(nil))

	for id, want := range map[string]error{"nope": ErrProjectNotFound, "old-api": ErrNotAnalyzed} {
		if _, err := u.Hotspots(t.Context(), id, time.Time{}); !errors.Is(err, want) {
			t.Errorf("Hotspots(%q) error = %v, want %v", id, err, want)
		}
	}
}
