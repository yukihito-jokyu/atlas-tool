package usecase

import (
	"errors"
	"reflect"
	"testing"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// 入口も、使われるファイルもないので、テスト以外のファイルをパスの順に並べる
func TestTourOfTheSavedAnalysis(t *testing.T) {
	t.Parallel()

	got, err := newProjects(packagesSaved(), home).Tour("shop-api")
	if err != nil {
		t.Fatal(err)
	}

	unused := "ほかのファイルからは使われていません"
	want := []domain.TourFile{
		{Path: "api/api.go", Reason: unused},
		{Path: "model/model.go", Reason: unused},
		{Path: "order/order.go", Reason: unused},
	}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("Tour() = %v, want %v", got, want)
	}
}

func TestTourWithoutAProjectOrAnalysis(t *testing.T) {
	t.Parallel()

	for id, want := range map[string]error{"nope": ErrProjectNotFound, "old-api": ErrNotAnalyzed} {
		if _, err := newProjects(packagesSaved(), home).Tour(id); !errors.Is(err, want) {
			t.Errorf("Tour(%q) error = %v, want %v", id, err, want)
		}
	}
}
