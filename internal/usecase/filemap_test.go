package usecase

import (
	"errors"
	"reflect"
	"testing"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

func TestFileMapReturnsTheFilesAroundTheSelectedFile(t *testing.T) {
	t.Parallel()

	got, err := newProjects(fileMapSaved(), home).FileMap("shop-api", "order/order.go")
	if err != nil {
		t.Fatal(err)
	}

	if got.Selected != (domain.File{Path: "order/order.go", Package: "m/order"}) {
		t.Errorf("Selected = %+v, want order/order.go", got.Selected)
	}

	var users, used []string
	for _, impact := range got.Map.Users {
		users = append(users, impact.File.Path)
	}

	for _, file := range got.Map.Used {
		used = append(used, file.Path)
	}

	if !reflect.DeepEqual(users, []string{"api/api.go"}) || !reflect.DeepEqual(used, []string{"model/model.go"}) {
		t.Errorf("users = %v, used = %v, want [api/api.go] and [model/model.go]", users, used)
	}
}

// NAV-03。URL の値が壊れていても、エラーにせず、選ばないものとする
func TestFileMapWithoutAKnownFileSelectsNothing(t *testing.T) {
	t.Parallel()

	for _, path := range []string{"", "order/missing.go"} {
		got, err := newProjects(fileMapSaved(), home).FileMap("shop-api", path)
		if err != nil {
			t.Fatal(err)
		}

		if got.Selected != (domain.File{}) || got.Map.Users != nil || got.Map.Used != nil {
			t.Errorf("FileMap(%q) = %+v, want nothing selected", path, got)
		}
	}
}

func TestFileMapWithoutAProjectOrAnalysis(t *testing.T) {
	t.Parallel()

	if _, err := newProjects(fileMapSaved(), home).FileMap("nope", ""); !errors.Is(err, ErrProjectNotFound) {
		t.Errorf("FileMap() error = %v, want %v", err, ErrProjectNotFound)
	}

	if _, err := newProjects(fileMapSaved(), home).FileMap("old-api", ""); !errors.Is(err, ErrNotAnalyzed) {
		t.Errorf("FileMap() error = %v, want %v", err, ErrNotAnalyzed)
	}
}

func fileMapSaved() *savedProjects {
	saved := packagesSaved()
	a := saved.analyses["shop-api"]
	a.Functions = []domain.Function{
		{FullName: "m/order.Place", File: "order/order.go", StartLine: 1, EndLine: 9},
		{FullName: "m/api.Serve", File: "api/api.go", StartLine: 1, EndLine: 9},
	}
	a.Calls = []domain.Call{{Caller: "m/api.Serve", Callee: "m/order.Place", File: "api/api.go", Line: 5}}
	a.Uses = []domain.Use{
		{File: "api/api.go", UsedFile: "order/order.go"},
		{File: "order/order.go", UsedFile: "model/model.go"},
	}

	return saved
}
