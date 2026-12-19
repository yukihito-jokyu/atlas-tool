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

// MAP-06、MAP-07、MAP-10。選んだファイルと、使っている側の段とつながりと関数、使われる側を返す
func TestFileMapAPI(t *testing.T) {
	t.Parallel()

	view := usecase.FileView{
		Selected: domain.File{Path: "order/order_test.go"},
		Map: domain.FileMap{
			Users: []domain.FileImpact{
				{
					File: domain.File{Path: "api/api.go"}, Depth: 1, Links: []string{"order/order_test.go"},
					Functions: []domain.Impact[domain.Function, domain.Call]{
						{Target: domain.Function{Receiver: "*Handler", Name: "Create"}, Depth: 1},
						{Target: domain.Function{Name: "Register"}, Depth: 2},
					},
				},
				{File: domain.File{Path: "cmd/main_test.go"}, Depth: 2, Links: []string{"api/api.go"}},
			},
			Used: []domain.File{{Path: "model/model.go"}},
		},
	}
	projects := &projectList{fileMaps: map[string]usecase.FileView{"app": view, "empty": {}}}
	base := startServerWith(t, slog.New(slog.DiscardHandler), projects)

	status, contentType, body := get(t, base+"/api/projects/app/file-map?file=order%2Forder_test.go")
	want := `{"selected":"order/order_test.go","selectedTest":true,"users":[` +
		`{"path":"api/api.go","test":false,"depth":1,"links":["order/order_test.go"],` +
		`"functions":["Handler.Create","Register"]},` +
		`{"path":"cmd/main_test.go","test":true,"depth":2,"links":["api/api.go"],"functions":[]}],` +
		`"used":[{"path":"model/model.go","test":false}]}` + "\n"

	if status != http.StatusOK || contentType != "application/json" || body != want {
		t.Errorf("GET file-map = %d %s %s, want 200 application/json %s", status, contentType, body, want)
	}

	if !slices.Equal(projects.mapped, []string{"order/order_test.go"}) {
		t.Errorf("asked = %v, want [order/order_test.go]", projects.mapped)
	}

	empty := `{"selected":"","selectedTest":false,"users":[],"used":[]}` + "\n"
	if _, _, body := get(t, base+"/api/projects/empty/file-map"); body != empty {
		t.Errorf("GET file-map without a file = %q, want %q", body, empty)
	}

	if status, _, _ := get(t, base+"/api/projects/unknown/file-map"); status != http.StatusNotFound {
		t.Errorf("GET /api/projects/unknown/file-map = %d, want 404", status)
	}
}

func TestFileMapAPIWithoutAnalysis(t *testing.T) {
	t.Parallel()

	base := startServerWith(t, slog.New(slog.DiscardHandler), &projectList{
		fileMapErr: fmt.Errorf("read file map of app: %w", usecase.ErrNotAnalyzed),
	})

	status, _, body := get(t, base+"/api/projects/app/file-map?file=a.go")
	if want := `{"problem":"notAnalyzed"}` + "\n"; status != http.StatusConflict || body != want {
		t.Errorf("GET file-map = %d %q, want 409 %q", status, body, want)
	}
}

func (p *projectList) FileMap(id, path string) (usecase.FileView, error) {
	p.mapped = append(p.mapped, path)

	if p.fileMapErr != nil {
		return usecase.FileView{}, p.fileMapErr
	}

	view, ok := p.fileMaps[id]
	if !ok {
		return usecase.FileView{}, fmt.Errorf("read file map of %s: %w", id, usecase.ErrProjectNotFound)
	}

	return view, nil
}
