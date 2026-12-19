package web

import (
	"fmt"
	"log/slog"
	"net/http"
	"testing"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
	"github.com/yukihito-jokyu/atlas-tool/internal/usecase"
)

// SCH-01。検索欄で探すファイルと関数を返す
func TestNamesAPI(t *testing.T) {
	t.Parallel()

	projects := &projectList{names: map[string]usecase.Names{
		"app": {
			Files: []domain.File{{Path: "order/order.go"}, {Path: "order/order_test.go"}},
			Functions: []domain.Function{
				{
					FullName: "(*m/order.Service).Place", Name: "Place", Receiver: "*Service",
					File: "order/order.go", StartLine: 4,
				},
				{FullName: "m/order.TestPlace", Name: "TestPlace", File: "order/order_test.go", StartLine: 7},
			},
		},
		"empty": {},
	}}
	base := startServerWith(t, slog.New(slog.DiscardHandler), projects)

	status, contentType, body := get(t, base+"/api/projects/app/names")
	want := `{"files":[{"path":"order/order.go","test":false},{"path":"order/order_test.go","test":true}],` +
		`"functions":[{"fullName":"(*m/order.Service).Place","name":"Service.Place",` +
		`"file":"order/order.go","line":4,"test":false},` +
		`{"fullName":"m/order.TestPlace","name":"TestPlace",` +
		`"file":"order/order_test.go","line":7,"test":true}]}` + "\n"

	if status != http.StatusOK || contentType != "application/json" || body != want {
		t.Errorf("GET names = %d %s %s, want 200 application/json %s", status, contentType, body, want)
	}

	if _, _, body := get(t, base+"/api/projects/empty/names"); body != `{"files":[],"functions":[]}`+"\n" {
		t.Errorf("GET names of a project without files = %q, want empty lists", body)
	}

	if status, _, _ := get(t, base+"/api/projects/unknown/names"); status != http.StatusNotFound {
		t.Errorf("GET /api/projects/unknown/names = %d, want 404", status)
	}
}

func TestNamesAPIWithoutAnalysis(t *testing.T) {
	t.Parallel()

	base := startServerWith(t, slog.New(slog.DiscardHandler), &projectList{
		namesErr: fmt.Errorf("read names of app: %w", usecase.ErrNotAnalyzed),
	})

	status, _, body := get(t, base+"/api/projects/app/names")
	if want := `{"problem":"notAnalyzed"}` + "\n"; status != http.StatusConflict || body != want {
		t.Errorf("GET names = %d %q, want 409 %q", status, body, want)
	}
}

func (p *projectList) Names(id string) (usecase.Names, error) {
	if p.namesErr != nil {
		return usecase.Names{}, p.namesErr
	}

	names, ok := p.names[id]
	if !ok {
		return usecase.Names{}, fmt.Errorf("read names of %s: %w", id, usecase.ErrProjectNotFound)
	}

	return names, nil
}
