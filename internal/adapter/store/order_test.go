package store

import (
	"reflect"
	"testing"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

var savedOrder = domain.TourOrder{
	Files:   []string{"internal/order/service.go", "cmd/api/main.go"},
	Removed: []string{"internal/handler/order.go"},
}

// TUR-06。atlas を起動し直して開き直した Store でも、プロジェクトごとに読める
func TestTourOrderIsReadBackPerProject(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	if err := New(dir).SaveTourOrder("p1", savedOrder); err != nil {
		t.Fatal(err)
	}

	if got, err := New(dir).TourOrder("p1"); err != nil || !reflect.DeepEqual(got, savedOrder) {
		t.Errorf("TourOrder(p1) = %v, %v, want %v", got, err, savedOrder)
	}

	if got, err := New(dir).TourOrder("p2"); err != nil || !reflect.DeepEqual(got, domain.TourOrder{}) {
		t.Errorf("TourOrder(p2) = %v, %v, want none", got, err)
	}
}

// 空として読むと、外したファイルがまた出る
func TestTourOrderOfAnotherVersionIsAnError(t *testing.T) {
	t.Parallel()

	s := New(t.TempDir())

	path, err := s.projectPath(orderDir, "p1")
	if err != nil {
		t.Fatal(err)
	}

	if err = save(path, TourOrderVersion+1, savedOrder); err != nil {
		t.Fatal(err)
	}

	if got, err := s.TourOrder("p1"); err == nil {
		t.Errorf("TourOrder() = %v, nil, want an error", got)
	}
}

// PRJ-12
func TestRemoveTourOrderRemovesOnlyThatProjects(t *testing.T) {
	t.Parallel()

	s := New(t.TempDir())
	for _, id := range []string{"p1", "p2"} {
		if err := s.SaveTourOrder(id, savedOrder); err != nil {
			t.Fatal(err)
		}
	}

	for range 2 {
		if err := s.RemoveTourOrder("p1"); err != nil {
			t.Errorf("RemoveTourOrder() = %v, want nil", err)
		}
	}

	if got, err := s.TourOrder("p1"); err != nil || len(got.Files) != 0 {
		t.Errorf("TourOrder(p1) after removing = %v, %v, want none", got, err)
	}

	if got, err := s.TourOrder("p2"); err != nil || !reflect.DeepEqual(got, savedOrder) {
		t.Errorf("TourOrder(p2) = %v, %v, want what was saved", got, err)
	}
}
