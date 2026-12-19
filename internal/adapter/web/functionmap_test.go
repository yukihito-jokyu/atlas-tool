package web

import (
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"testing"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
	"github.com/yukihito-jokyu/atlas-tool/internal/usecase"
)

// FUN-01、FUN-04、FUN-06。選んだ関数の前後の箱と線、コードの下に出す数、届く入口を返す
func TestFunctionMapAPI(t *testing.T) {
	t.Parallel()

	view := usecase.FunctionView{
		Map: domain.FunctionMap{
			Functions: []domain.MapFunction{
				{
					FullName:  "(*m/order.Service).Place",
					Name:      "Place",
					Receiver:  "*Service",
					File:      "order/order.go",
					StartLine: 4,
				},
				{
					FullName:  "m/api.TestServe",
					Name:      "TestServe",
					File:      "api/a_test.go",
					StartLine: 7,
					EndLine:   9,
					Depth:     1,
				},
				{
					FullName: "m/order.sum", Name: "sum", File: "order/sum.go", StartLine: 2,
					Depth: domain.CalleeDepth,
				},
			},
			Links: []domain.FunctionLink{{From: 0, To: 2, Lines: []int{5, 6}}, {From: 1, To: 0, Lines: []int{8}}},
		},
		Entries: []domain.Entry{
			{Method: "POST", Path: "/orders", File: "api/routes.go", Line: 9},
			{Method: "GET", Path: "/orders", Handler: "(*m/order.Service).Place", File: "api/a_test.go", Line: 8},
		},
	}
	projects := &projectList{functionMaps: map[string]usecase.FunctionView{"app": view, "empty": {}}}
	base := startServerWith(t, slog.New(slog.DiscardHandler), projects)

	status, contentType, body := get(t,
		base+"/api/projects/app/function-map?file=order%2Forder.go&function=%28*m%2Forder.Service%29.Place&line=4")
	want := `{"functions":[` +
		`{"fullName":"(*m/order.Service).Place","name":"Service.Place",` +
		`"file":"order/order.go","line":4,"test":false,"depth":0},` +
		`{"fullName":"m/api.TestServe","name":"TestServe","file":"api/a_test.go","line":7,"test":true,"depth":1},` +
		`{"fullName":"m/order.sum","name":"sum","file":"order/sum.go","line":2,"test":false,"depth":-1}],` +
		`"calls":[{"from":0,"to":2,"lines":[5,6]},{"from":1,"to":0,"lines":[8]}],"depth":3,` +
		`"counts":{"callers":0,"tests":1,"callees":1},` +
		`"entries":[{"method":"POST","path":"/orders","file":"api/routes.go","line":9,"calls":[]},` +
		`{"method":"GET","path":"/orders","file":"api/a_test.go","line":8,"calls":[1]}]}` + "\n"

	if status != http.StatusOK || contentType != "application/json" || body != want {
		t.Errorf("GET function-map = %d %s %s, want 200 application/json %s", status, contentType, body, want)
	}

	empty := `{"functions":[],"calls":[],"depth":3,"counts":{"callers":0,"tests":0,"callees":0},"entries":[]}` + "\n"
	if _, _, body := get(t, base+"/api/projects/empty/function-map?file=a.go&line=x"); body != empty {
		t.Errorf("GET function-map without a function = %q, want %q", body, empty)
	}

	asked := []usecase.FunctionChoice{
		{File: "order/order.go", Function: "(*m/order.Service).Place", Line: 4}, {File: "a.go"},
	}
	if !slices.Equal(projects.chosen, asked) {
		t.Errorf("asked = %v, want %v", projects.chosen, asked)
	}

	if limits := []int{3, 3}; !slices.Equal(projects.limits, limits) {
		t.Errorf("limits = %v, want %v", projects.limits, limits)
	}

	if status, _, _ := get(t, base+"/api/projects/unknown/function-map"); status != http.StatusNotFound {
		t.Errorf("GET /api/projects/unknown/function-map = %d, want 404", status)
	}
}

// FUN-03。depth をたどる段の上限にする。ないときと、決めた値でないときは、3 段までにする（NAV-03）
func TestFunctionMapAPIDepth(t *testing.T) {
	t.Parallel()

	for depth, want := range map[string]int{
		"1": 1, "3": 3, "all": 0, "": 3, "0": 3, "2": 3, "-1": 3, "ALL": 3, "99999999999999999999": 3,
	} {
		projects := &projectList{functionMaps: map[string]usecase.FunctionView{"app": {}}}
		base := startServerWith(t, slog.New(slog.DiscardHandler), projects)

		_, _, body := get(t, base+"/api/projects/app/function-map?depth="+depth)
		empty := fmt.Sprintf(
			`{"functions":[],"calls":[],"depth":%d,"counts":{"callers":0,"tests":0,"callees":0},"entries":[]}`+"\n",
			want,
		)

		if body != empty || !slices.Equal(projects.limits, []int{want}) {
			t.Errorf("depth=%s: asked %v, got %s, want %s", depth, projects.limits, body, empty)
		}
	}
}

func TestFunctionMapAPIWithoutAnalysis(t *testing.T) {
	t.Parallel()

	base := startServerWith(t, slog.New(slog.DiscardHandler), &projectList{
		functionMapErr: fmt.Errorf("read function map of app: %w", usecase.ErrNotAnalyzed),
	})

	status, _, body := get(t, base+"/api/projects/app/function-map")
	if want := `{"problem":"notAnalyzed"}` + "\n"; status != http.StatusConflict || body != want {
		t.Errorf("GET function-map = %d %q, want 409 %q", status, body, want)
	}
}

func (p *projectList) FunctionMap(id string, choice usecase.FunctionChoice, limit int) (usecase.FunctionView, error) {
	p.chosen = append(p.chosen, choice)
	p.limits = append(p.limits, limit)

	if p.functionMapErr != nil {
		return usecase.FunctionView{}, p.functionMapErr
	}

	view, ok := p.functionMaps[id]
	if !ok {
		return usecase.FunctionView{}, fmt.Errorf("read function map of %s: %w", id, usecase.ErrProjectNotFound)
	}

	return view, nil
}
