package domain

import (
	"reflect"
	"testing"
)

// TUR-05。残したファイルを並べた順にし、外したファイルを除く
func TestArrangeKeepsTheOrderAndDropsRemovedFiles(t *testing.T) {
	t.Parallel()

	tour := tourOf("a.go", "b.go", "c.go", "d.go")

	order, ok := NewTourOrder(tour, []string{"c.go", "a.go", "d.go"}, []string{"b.go"})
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

	order, _ := NewTourOrder(tourOf("a.go", "b.go", "c.go"), []string{"c.go", "a.go"}, []string{"b.go"})
	again := tourOf("new1.go", "a.go", "b.go", "new2.go")

	if got, want := Arrange(again, order), tourOf("a.go", "new1.go", "new2.go"); !reflect.DeepEqual(got, want) {
		t.Errorf("Arrange() = %v, want %v", got, want)
	}

	// 残したファイルがどれも消えたときは、読むものがなくならないよう、解析した順番のままにする
	onlyRemoved := tourOf("b.go")
	if got := Arrange(onlyRemoved, order); !reflect.DeepEqual(got, onlyRemoved) {
		t.Errorf("Arrange() of only removed files = %v, want %v", got, onlyRemoved)
	}

	// 増えたファイルがあっても、残したファイルがどれもなければ、解析した順番に戻す
	replaced := tourOf("b.go", "new.go")
	if got := Arrange(replaced, order); !reflect.DeepEqual(got, replaced) {
		t.Errorf("Arrange() without any kept file = %v, want %v", got, replaced)
	}
}

// 外したとして送らなかったファイル（欄を開いた後に解析し直して増えたもの）は、外さずに後ろに足す
func TestNewTourOrderRemovesOnlyTheFilesSentAsRemoved(t *testing.T) {
	t.Parallel()

	tour := tourOf("a.go", "b.go", "c.go", "new.go")

	order, ok := NewTourOrder(tour, []string{"b.go", "a.go"}, []string{"c.go", "gone.go"})
	if !ok {
		t.Fatal("NewTourOrder() = false, want true")
	}

	// 解析し直して消えたファイルは、外したものとしても持たない
	if want := []string{"c.go"}; !reflect.DeepEqual(order.Removed, want) {
		t.Errorf("Removed = %v, want %v", order.Removed, want)
	}

	if got, want := Arrange(tour, order), tourOf("b.go", "a.go", "new.go"); !reflect.DeepEqual(got, want) {
		t.Errorf("Arrange() = %v, want %v", got, want)
	}
}

func TestNewTourOrderRejectsFilesNotInTheTour(t *testing.T) {
	t.Parallel()

	tour := tourOf("a.go", "b.go")
	for _, tt := range []struct{ files, removed []string }{
		{nil, nil},
		{[]string{"x.go"}, nil},
		{[]string{"a.go", "a.go"}, nil},
		{[]string{"a/../a.go"}, nil},
		{[]string{"a.go"}, []string{"a.go"}},
		{[]string{"a.go"}, []string{"b.go", "b.go"}},
	} {
		if _, ok := NewTourOrder(tour, tt.files, tt.removed); ok {
			t.Errorf("NewTourOrder(%q, %q) = true, want false", tt.files, tt.removed)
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
