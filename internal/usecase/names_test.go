package usecase

import (
	"errors"
	"reflect"
	"testing"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// SCH-01。保存した解析結果の、すべてのファイルと関数を返す
func TestNamesReturnsEveryFileAndFunction(t *testing.T) {
	t.Parallel()

	files := []domain.File{{Path: "a/a.go", Package: "m/a"}, {Path: "a/a_test.go", Package: "m/a"}}
	functions := []domain.Function{
		{FullName: "m/a.init", Name: "init", File: "a/a.go", StartLine: 3},
		{FullName: "m/a.init", Name: "init", File: "a/a.go", StartLine: 5},
	}
	saved := &savedProjects{
		projects: []domain.Project{{ID: "shop-api"}},
		analyses: map[string]*domain.Analysis{"shop-api": {Files: files, Functions: functions}},
	}

	got, err := newProjects(saved, home).Names("shop-api")
	if err != nil {
		t.Fatal(err)
	}

	if want := (Names{Files: files, Functions: functions}); !reflect.DeepEqual(got, want) {
		t.Errorf("Names() = %+v, want %+v", got, want)
	}
}

func TestNamesWithoutAReadableAnalysis(t *testing.T) {
	t.Parallel()

	wants := map[string]error{"nope": ErrProjectNotFound, "old-api": ErrNotAnalyzed, "new-api": ErrNotAnalyzed}
	for id, want := range wants {
		if _, err := newProjects(packagesSaved(), home).Names(id); !errors.Is(err, want) {
			t.Errorf("Names(%q) error = %v, want %v", id, err, want)
		}
	}
}
