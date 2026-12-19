package usecase

import (
	"errors"
	"reflect"
	"testing"
)

// DIR-02
func TestFilesReturnsEveryFileByPath(t *testing.T) {
	t.Parallel()

	got, err := newProjects(packagesSaved(), home).Files("shop-api")
	if err != nil {
		t.Fatal(err)
	}

	var paths []string
	for _, size := range got {
		paths = append(paths, size.File.Path)
	}

	if want := []string{"api/api.go", "model/model.go", "order/order.go"}; !reflect.DeepEqual(paths, want) {
		t.Errorf("files = %v, want %v", paths, want)
	}
}

func TestFilesOfAnUnknownProjectIsNotFound(t *testing.T) {
	t.Parallel()

	if _, err := newProjects(packagesSaved(), home).Files("nope"); !errors.Is(err, ErrProjectNotFound) {
		t.Errorf("Files() error = %v, want %v", err, ErrProjectNotFound)
	}
}

func TestFilesWithoutAReadableAnalysisIsNotAnalyzed(t *testing.T) {
	t.Parallel()

	for _, id := range []string{"old-api", "new-api"} {
		if _, err := newProjects(packagesSaved(), home).Files(id); !errors.Is(err, ErrNotAnalyzed) {
			t.Errorf("Files(%q) error = %v, want %v", id, err, ErrNotAnalyzed)
		}
	}
}
