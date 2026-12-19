package web

import (
	"fmt"
	"log/slog"
	"net/http"
	"testing"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
	"github.com/yukihito-jokyu/atlas-tool/internal/usecase"
)

// DIR-03、DIR-04。全体の数と循環する経路と、影響が広いパッケージを、import する側とその先に分けて返す
func TestOverviewAPI(t *testing.T) {
	t.Parallel()

	model := domain.Package{Path: "m/model", Dir: "model"}
	order := domain.Package{Path: "m/order", Dir: "order"}
	api := domain.Package{Path: "m/api", Dir: "cmd/api"}
	projects := &projectList{overviews: map[string]usecase.Overview{
		"app": {
			Totals: domain.Totals{Packages: 3, Files: 4, Functions: 5},
			Cycles: [][]string{{"a", "b", "a"}},
			WidePackages: []domain.WidePackage{
				{Package: model, Impacts: []domain.Impact[domain.Package, domain.Import]{
					{Target: order, Depth: 1},
					{Target: api, Depth: 2},
				}},
				{Package: order, Impacts: []domain.Impact[domain.Package, domain.Import]{{Target: api, Depth: 1}}},
			},
		},
		"empty": {},
	}}
	base := startServerWith(t, slog.New(slog.DiscardHandler), projects)

	status, contentType, body := get(t, base+"/api/projects/app/overview")
	want := `{"packages":3,"files":4,"functions":5,"cycles":[["a","b","a"]],"widePackages":[` +
		`{"path":"m/model","dir":"model","direct":["order"],"indirect":["cmd/api"]},` +
		`{"path":"m/order","dir":"order","direct":["cmd/api"],"indirect":[]}]}` + "\n"

	if status != http.StatusOK || contentType != "application/json" || body != want {
		t.Errorf("GET overview = %d %s %s, want 200 application/json %s", status, contentType, body, want)
	}

	empty := `{"packages":0,"files":0,"functions":0,"cycles":[],"widePackages":[]}` + "\n"
	if _, _, body := get(t, base+"/api/projects/empty/overview"); body != empty {
		t.Errorf("GET overview of an empty project = %q, want %q", body, empty)
	}

	if status, _, _ := get(t, base+"/api/projects/unknown/overview"); status != http.StatusNotFound {
		t.Errorf("GET /api/projects/unknown/overview = %d, want 404", status)
	}
}

func TestOverviewAPIWithoutAnalysis(t *testing.T) {
	t.Parallel()

	base := startServerWith(t, slog.New(slog.DiscardHandler), &projectList{
		overviewErr: fmt.Errorf("read overview of app: %w", usecase.ErrNotAnalyzed),
	})

	status, _, body := get(t, base+"/api/projects/app/overview")
	if want := `{"problem":"notAnalyzed"}` + "\n"; status != http.StatusConflict || body != want {
		t.Errorf("GET overview = %d %q, want 409 %q", status, body, want)
	}
}

func (p *projectList) Overview(id string) (usecase.Overview, error) {
	if p.overviewErr != nil {
		return usecase.Overview{}, p.overviewErr
	}

	overview, ok := p.overviews[id]
	if !ok {
		return usecase.Overview{}, fmt.Errorf("read overview of %s: %w", id, usecase.ErrProjectNotFound)
	}

	return overview, nil
}
