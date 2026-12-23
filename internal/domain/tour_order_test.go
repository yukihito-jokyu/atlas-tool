package domain

import (
	"reflect"
	"testing"
)

// TUR-05。残したファイルを並べた順にし、外したファイルを除く
func TestArrangeKeepsTheOrderAndDropsRemovedFiles(t *testing.T) {
	t.Parallel()

	tour := tourOf("a.go", "b.go", "c.go", "d.go")

	order, ok := NewTourOrder(tour, []string{"c.go", "a.go", "d.go"})
	if !ok {
		t.Fatal("NewTourOrder() = false, want true")
	}

	if got, want := Arrange(tour, order), tourOf("c.go", "a.go", "d.go"); !reflect.DeepEqual(got, want) {
		t.Errorf("Arrange() = %v, want %v", got, want)
	}
}

// 解析し直して増えたファイルは後ろに足し、消えたファイルは捨てる。外したファイルは、残っていても出さない
func TestArrangeAfterAnalyzingAgain(t *testing.T) {
	t.Parallel()

	order, _ := NewTourOrder(tourOf("a.go", "b.go", "c.go"), []string{"c.go", "a.go"})
	again := tourOf("new1.go", "a.go", "b.go", "new2.go")

	if got, want := Arrange(again, order), tourOf("a.go", "new1.go", "new2.go"); !reflect.DeepEqual(got, want) {
		t.Errorf("Arrange() = %v, want %v", got, want)
	}

	// 残したファイルがどれも消えたときは、読むものがなくならないよう、解析した順番のままにする
	onlyRemoved := tourOf("b.go")
	if got := Arrange(onlyRemoved, order); !reflect.DeepEqual(got, onlyRemoved) {
		t.Errorf("Arrange() of only removed files = %v, want %v", got, onlyRemoved)
	}
}

func TestNewTourOrderRejectsFilesNotInTheTour(t *testing.T) {
	t.Parallel()

	tour := tourOf("a.go", "b.go")
	for _, files := range [][]string{nil, {"x.go"}, {"a.go", "a.go"}, {"a/../a.go"}} {
		if _, ok := NewTourOrder(tour, files); ok {
			t.Errorf("NewTourOrder(%q) = true, want false", files)
		}
	}
}

func tourOf(paths ...string) []TourFile {
	tour := make([]TourFile, 0, len(paths))
	for _, path := range paths {
		tour = append(tour, TourFile{Path: path, Reason: "読む理由 " + path})
	}

	return tour
}
