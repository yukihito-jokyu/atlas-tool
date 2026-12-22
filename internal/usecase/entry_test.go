package usecase

import (
	"errors"
	"fmt"
	"reflect"
	"testing"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// ENT-01、ENT-02、ENT-05
func TestEntry(t *testing.T) {
	t.Parallel()

	menu := func(selected int) []string {
		lines := []string{"GET /health api/routes.go:3", "POST /orders api/routes.go:4", "  api/routes.go:5"}
		if selected >= 0 {
			lines[selected] = "*" + lines[selected]
		}

		return lines
	}

	for _, tc := range []struct {
		name   string
		choice EntryChoice
		want   []string
	}{
		{
			"選ばなければ、呼ばれる関数のファイルが最も多い入口",
			EntryChoice{},
			append(menu(1),
				"1 0 m/api.Serve api/routes.go:4 api/api.go:1",
				"2 1 m/order.Place api/api.go:5 order/order.go:1",
				"test m/api.TestRoutes",
			),
		},
		{
			"関数を 1 つだけ使う入口と、確かめているかもしれないテスト",
			EntryChoice{Method: "GET", Path: "/health", File: "api/routes.go", Line: 3},
			append(menu(0), "1 0 m/api.Health api/routes.go:3 api/health.go:1", "unsure m/api.TestRoutes"),
		},
		{
			"パスの決まらない入口",
			EntryChoice{File: "api/routes.go", Line: 5},
			append(menu(2), "1 0 m/api.Health api/routes.go:5 api/health.go:1", "unsure m/api.TestRoutes"),
		},
		// NAV-03。URL の値が古くても、エラーにせず、選ばないものとする
		{"ない入口", EntryChoice{Method: "GET", Path: "/health", File: "api/routes.go", Line: 9}, menu(-1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := newProjects(entrySaved(), home).Entry("shop-api", tc.choice)
			if err != nil {
				t.Fatal(err)
			}

			if lines := describeEntryView(got); !reflect.DeepEqual(lines, tc.want) {
				t.Errorf("Entry() =\n%q\nwant\n%q", lines, tc.want)
			}
		})
	}
}

func TestEntryFallsBackToTheFirstInMenu(t *testing.T) {
	t.Parallel()

	saved := entrySaved()
	saved.analyses["shop-api"].Entries = []domain.Entry{
		{Path: "/b", Handler: "x.Outside", File: "api/routes.go", Line: 3},
		{Path: "/a", File: "api/routes.go", Line: 4},
	}

	got, err := newProjects(saved, home).Entry("shop-api", EntryChoice{})
	if err != nil {
		t.Fatal(err)
	}

	want := []string{"* /a api/routes.go:4", " /b api/routes.go:3"}
	if lines := describeEntryView(got); !reflect.DeepEqual(lines, want) {
		t.Errorf("Entry() = %q, want %q", lines, want)
	}
}

// 別のファイルの init がリテラルで登録すれば、受け付ける関数は、登録を書いた init にする
func TestEntryHandlerOfInit(t *testing.T) {
	t.Parallel()

	saved := entrySaved()
	a := saved.analyses["shop-api"]
	a.Functions = []domain.Function{
		{FullName: "m/api.init", File: "api/a.go", StartLine: 1, EndLine: 3},
		{FullName: "m/api.init", File: "api/b.go", StartLine: 1, EndLine: 3},
	}
	a.Entries = []domain.Entry{
		{Method: "GET", Path: "/first", Handler: "m/api.init", File: "api/a.go", Line: 2},
		{Method: "GET", Path: "/second", Handler: "m/api.init", File: "api/b.go", Line: 2},
	}

	got, err := newProjects(saved, home).Entry("shop-api", EntryChoice{})
	if err != nil {
		t.Fatal(err)
	}

	var files []string
	for _, entry := range got.Entries {
		files = append(files, entry.Path+" "+entry.HandlerFunction.File)
	}

	if want := []string{"/first api/a.go", "/second api/b.go"}; !reflect.DeepEqual(files, want) {
		t.Errorf("handlers = %q, want %q", files, want)
	}
}

func TestEntryWithoutEntries(t *testing.T) {
	t.Parallel()

	got, err := newProjects(fileMapSaved(), home).Entry("shop-api", EntryChoice{})
	if err != nil {
		t.Fatal(err)
	}

	if got.Selected != -1 || len(got.Entries) != 0 || len(got.Steps) != 0 {
		t.Errorf("Entry() = %+v, want nothing", got)
	}
}

func TestEntryWithoutAnalysis(t *testing.T) {
	t.Parallel()

	for id, want := range map[string]error{"old-api": ErrNotAnalyzed, "gone": ErrProjectNotFound} {
		if _, err := newProjects(fileMapSaved(), home).Entry(id, EntryChoice{}); !errors.Is(err, want) {
			t.Errorf("Entry(%q) error = %v, want %v", id, err, want)
		}
	}
}

func entrySaved() *savedProjects {
	saved := fileMapSaved()
	a := saved.analyses["shop-api"]
	a.Functions = append(
		a.Functions,
		domain.Function{FullName: "m/api.Health", File: "api/health.go", StartLine: 1, EndLine: 3},
		domain.Function{FullName: "m/api.Routes", File: "api/routes.go", StartLine: 1, EndLine: 9},
		domain.Function{
			FullName:  "m/api.TestRoutes",
			Name:      "TestRoutes",
			File:      "api/routes_test.go",
			StartLine: 1,
			EndLine:   5,
		},
	)
	a.Calls = append(a.Calls, domain.Call{
		Caller: "m/api.TestRoutes",
		Callee: "m/api.Routes",
		File:   "api/routes_test.go",
		Line:   2,
		Kind:   domain.CallDirect,
	})
	a.Entries = []domain.Entry{
		{Method: "GET", Path: "/health", Handler: "m/api.Health", File: "api/routes.go", Line: 3},
		{Handler: "m/api.Health", File: "api/routes.go", Line: 5},
		{Method: "POST", Path: "/orders", Handler: "m/api.Serve", File: "api/routes.go", Line: 4},
	}
	a.Requests = []domain.Request{
		{Test: "m/api.TestRoutes", Method: "POST", Path: "/orders"},
		{Test: "m/api.TestRoutes", Path: "/health"},
	}

	return saved
}

func describeEntryView(view EntryView) []string {
	var lines []string

	for i, entry := range view.Entries {
		mark := ""
		if i == view.Selected {
			mark = "*"
		}

		lines = append(lines, fmt.Sprintf("%s%s %s %s:%d", mark, entry.Method, entry.Path, entry.File, entry.Line))
	}

	for _, step := range view.Steps {
		lines = append(lines, fmt.Sprintf(
			"%d %d %s %s:%d %s:%d", step.Number, step.Depth, step.EntryStep.Function,
			step.File, step.Line, step.Function.File, step.Function.StartLine,
		))
	}

	for _, fn := range view.Tests {
		lines = append(lines, "test "+fn.FullName)
	}

	for _, fn := range view.Unsure {
		lines = append(lines, "unsure "+fn.FullName)
	}

	return lines
}
