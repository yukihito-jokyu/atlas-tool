package usecase

import (
	"errors"
	"slices"
	"testing"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

func TestFunctionMapSelectsAFunction(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name   string
		choice FunctionChoice
		want   string
	}{
		{"関数を選ぶ", FunctionChoice{File: "api/api.go", Function: "m/api.Serve", Line: 1}, "m/api.Serve"},
		{"行がずれても選ぶ", FunctionChoice{File: "api/api.go", Function: "m/api.Serve", Line: 99}, "m/api.Serve"},
		{"ファイルだけなら、その中で最も使われている関数", FunctionChoice{File: "api/api.go"}, "m/api.Serve"},
		{"何も選ばなければ、最も使われている関数", FunctionChoice{}, "m/order.Place"},
		// NAV-03。URL の値が壊れていても、エラーにせず、選ばないものとする
		{"ない関数", FunctionChoice{File: "api/api.go", Function: "m/api.Gone", Line: 1}, ""},
		{"関数のないファイル", FunctionChoice{File: "model/model.go"}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := newProjects(fileMapSaved(), home).FunctionMap("shop-api", tc.choice, 3)
			if err != nil {
				t.Fatal(err)
			}

			selected := ""
			if len(got.Map.Functions) > 0 {
				selected = got.Map.Functions[0].FullName
			}

			if selected != tc.want {
				t.Errorf("selected = %q, want %q", selected, tc.want)
			}
		})
	}
}

// FUN-03、FUN-04。limit の段までを図に入れ、届く入口は、limit に関わらず最後までたどって探す
func TestFunctionMapLimitAndEntries(t *testing.T) {
	t.Parallel()

	saved := fileMapSaved()
	a := saved.analyses["shop-api"]

	for i, name := range []string{"m/api.B", "m/api.C", "m/api.D"} {
		a.Functions = append(
			a.Functions,
			domain.Function{FullName: name, File: "api/b.go", StartLine: i + 1, EndLine: i + 1},
		)
		callee := a.Functions[len(a.Functions)-2].FullName
		a.Calls = append(a.Calls, domain.Call{Caller: name, Callee: callee, File: "api/b.go", Line: i + 1})
	}

	a.Entries = []domain.Entry{{Path: "/far", Handler: "m/api.D"}, {Path: "/other", Handler: "m/api.X"}}

	for limit, want := range map[int][]int{1: {0, 1}, 3: {0, 1, 2, 3}, 0: {0, 1, 2, 3, 4}} {
		got, err := newProjects(saved, home).FunctionMap("shop-api", FunctionChoice{File: "order/order.go"}, limit)
		if err != nil {
			t.Fatal(err)
		}

		var depths []int
		for _, fn := range got.Map.Functions {
			depths = append(depths, fn.Depth)
		}

		if !slices.Equal(depths, want) {
			t.Errorf("depths within %d = %v, want %v", limit, depths, want)
		}

		if len(got.Entries) != 1 || got.Entries[0].Path != "/far" {
			t.Errorf("Entries within %d = %+v, want /far", limit, got.Entries)
		}
	}
}

func TestFunctionMapWithoutAProjectOrAnalysis(t *testing.T) {
	t.Parallel()

	for id, want := range map[string]error{"nope": ErrProjectNotFound, "old-api": ErrNotAnalyzed} {
		if _, err := newProjects(fileMapSaved(), home).FunctionMap(id, FunctionChoice{}, 0); !errors.Is(err, want) {
			t.Errorf("FunctionMap(%s) error = %v, want %v", id, err, want)
		}
	}
}
