package web

import (
	"fmt"
	"log/slog"
	"net/http"
	"testing"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
	"github.com/yukihito-jokyu/atlas-tool/internal/usecase"
)

// TUR-01、TUR-02。読む順番を、並びと理由のまま返す
func TestTourAPI(t *testing.T) {
	t.Parallel()

	projects := &projectList{tours: map[string][]domain.TourFile{
		"app": {
			{Path: "cmd/api/main.go", Reason: "入口を3つ登録しています"},
			{Path: "internal/handler/order.go", Reason: "Create は POST /orders を受け付ける。"},
		},
		"empty": {},
	}}
	base := startServerWith(t, slog.New(slog.DiscardHandler), projects)

	status, contentType, body := get(t, base+"/api/projects/app/tour")
	want := `{"files":[` +
		`{"path":"cmd/api/main.go","reason":"入口を3つ登録しています"},` +
		`{"path":"internal/handler/order.go","reason":"Create は POST /orders を受け付ける。"}]}` + "\n"

	if status != http.StatusOK || contentType != "application/json" || body != want {
		t.Errorf("GET tour = %d %s %s, want 200 application/json %s", status, contentType, body, want)
	}

	if _, _, body := get(t, base+"/api/projects/empty/tour"); body != `{"files":[]}`+"\n" {
		t.Errorf("GET tour of an empty project = %q, want no files", body)
	}

	if status, _, _ := get(t, base+"/api/projects/unknown/tour"); status != http.StatusNotFound {
		t.Errorf("GET /api/projects/unknown/tour = %d, want 404", status)
	}
}

func TestTourAPIWithoutAnalysis(t *testing.T) {
	t.Parallel()

	base := startServerWith(t, slog.New(slog.DiscardHandler), &projectList{
		tourErr: fmt.Errorf("read tour of app: %w", usecase.ErrNotAnalyzed),
	})

	status, _, body := get(t, base+"/api/projects/app/tour")
	if want := `{"problem":"notAnalyzed"}` + "\n"; status != http.StatusConflict || body != want {
		t.Errorf("GET tour = %d %q, want 409 %q", status, body, want)
	}
}

func (p *projectList) Tour(id string) ([]domain.TourFile, error) {
	if p.tourErr != nil {
		return nil, p.tourErr
	}

	tour, ok := p.tours[id]
	if !ok {
		return nil, fmt.Errorf("read tour of %s: %w", id, usecase.ErrProjectNotFound)
	}

	return tour, nil
}
