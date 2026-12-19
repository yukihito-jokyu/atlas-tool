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
					Depth:     1,
				},
				{
					FullName: "m/order.sum", Name: "sum", File: "order/sum.go", StartLine: 2,
					Depth: domain.CalleeDepth,
				},
			},
			Links: []domain.FunctionLink{{From: 0, To: 2}, {From: 1, To: 0}},
		},
		Depth:   3,
		Entries: []domain.Entry{{Method: "POST", Path: "/orders", File: "api/routes.go", Line: 9}},
	}
	projects := &projectList{functionMaps: map[string]usecase.FunctionView{"app": view, "empty": {Depth: 3}}}
	base := startServerWith(t, slog.New(slog.DiscardHandler), projects)

	status, contentType, body := get(t,
		base+"/api/projects/app/function-map?file=order%2Forder.go&function=%28*m%2Forder.Service%29.Place&line=4")
	want := `{"functions":[` +
		`{"fullName":"(*m/order.Service).Place","name":"Service.Place",` +
		`"file":"order/order.go","line":4,"test":false,"depth":0},` +
		`{"fullName":"m/api.TestServe","name":"TestServe","file":"api/a_test.go","line":7,"test":true,"depth":1},` +
		`{"fullName":"m/order.sum","name":"sum","file":"order/sum.go","line":2,"test":false,"depth":-1}],` +
		`"calls":[{"from":0,"to":2},{"from":1,"to":0}],"depth":3,` +
		`"counts":{"callers":0,"tests":1,"callees":1},` +
		`"entries":[{"method":"POST","path":"/orders","file":"api/routes.go","line":9}]}` + "\n"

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

	if status, _, _ := get(t, base+"/api/projects/unknown/function-map"); status != http.StatusNotFound {
		t.Errorf("GET /api/projects/unknown/function-map = %d, want 404", status)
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

func (p *projectList) FunctionMap(id string, choice usecase.FunctionChoice) (usecase.FunctionView, error) {
	p.chosen = append(p.chosen, choice)

	if p.functionMapErr != nil {
		return usecase.FunctionView{}, p.functionMapErr
	}

	view, ok := p.functionMaps[id]
	if !ok {
		return usecase.FunctionView{}, fmt.Errorf("read function map of %s: %w", id, usecase.ErrProjectNotFound)
	}

	return view, nil
}
