package web

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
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
		`{"path":"internal/handler/order.go","reason":"Create は POST /orders を受け付ける。"}],"original":[` +
		`{"path":"cmd/api/main.go","reason":"入口を3つ登録しています"},` +
		`{"path":"internal/handler/order.go","reason":"Create は POST /orders を受け付ける。"}]}` + "\n"

	if status != http.StatusOK || contentType != "application/json" || body != want {
		t.Errorf("GET tour = %d %s %s, want 200 application/json %s", status, contentType, body, want)
	}

	if _, _, body := get(t, base+"/api/projects/empty/tour"); body != `{"files":[],"original":[]}`+"\n" {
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

func (p *projectList) Tour(id string) (usecase.TourView, error) {
	if p.tourErr != nil {
		return usecase.TourView{}, p.tourErr
	}

	tour, ok := p.tours[id]
	if !ok {
		return usecase.TourView{}, fmt.Errorf("read tour of %s: %w", id, usecase.ErrProjectNotFound)
	}

	return usecase.TourView{Files: domain.Arrange(tour, p.orders[id]), Original: tour}, nil
}

func (p *projectList) ArrangeTour(id string, files, removed []string) (usecase.TourView, error) {
	if _, err := p.Tour(id); err != nil {
		return usecase.TourView{}, err
	}

	order, ok := domain.NewTourOrder(p.tours[id], files, removed)
	if !ok {
		return usecase.TourView{}, fmt.Errorf("arrange tour of %s: %w", id, usecase.ErrNotInTour)
	}

	if p.orderErr != nil {
		return usecase.TourView{}, p.orderErr
	}

	if p.orders == nil {
		p.orders = map[string]domain.TourOrder{}
	}

	p.orders[id] = order

	return p.Tour(id)
}

// TUR-04、TUR-06。読んだファイルは、読んだ順に返し、何度送っても 1 つにする。ほかのサイトからは足せない
func TestReadFilesAPI(t *testing.T) {
	t.Parallel()

	projects := &projectList{registered: []string{"shop api"}}
	base := startServerWith(t, slog.New(slog.DiscardHandler), projects) + "/api/projects/shop%20api/tour/read"
	missing := strings.Replace(base, "shop%20api", "missing", 1)

	if _, _, body := get(t, base); body != `{"files":[]}`+"\n" {
		t.Errorf("GET before reading = %q, want no files", body)
	}

	for _, tt := range []struct {
		url, body, site string
		want            int
	}{
		{base, `{"file":"cmd/api/main.go"}`, "same-origin", http.StatusNoContent},
		{base, `{"file":"internal/handler/order.go"}`, "same-origin", http.StatusNoContent},
		{base, `{"file":"cmd/api/main.go"}`, "same-origin", http.StatusNoContent},
		{base, `{"file":"internal/order/price.go"}`, "cross-site", http.StatusForbidden},
		{base, `{"file":""}`, "same-origin", http.StatusBadRequest},
		{base, `{"file":`, "same-origin", http.StatusBadRequest},
		{missing, `{"file":"cmd/api/main.go"}`, "same-origin", http.StatusNotFound},
	} {
		if got := putMark(t, tt.url, tt.body, tt.site); got != tt.want {
			t.Errorf("PUT %s %s from %s = %d, want %d", tt.url, tt.body, tt.site, got, tt.want)
		}
	}

	if _, _, body := get(t, base); body != `{"files":["cmd/api/main.go","internal/handler/order.go"]}`+"\n" {
		t.Errorf("GET = %q, want both files in the order read", body)
	}

	if status, _, _ := get(t, missing); status != http.StatusNotFound {
		t.Errorf("GET %s = %d, want 404", missing, status)
	}
}

// 読む順番にないファイルは 400 を、解析していなければ GET tour と同じく 409 を返し、記録に残さない
func TestReadFilesAPIRejectsFilesOutsideTheTour(t *testing.T) {
	t.Parallel()

	inTour := &projectList{
		registered: []string{"app"},
		tours:      map[string][]domain.TourFile{"app": {{Path: "cmd/api/main.go"}}},
	}
	notAnalyzed := &projectList{
		registered: []string{"app"},
		tourErr:    fmt.Errorf("read tour of app: %w", usecase.ErrNotAnalyzed),
	}

	for _, tt := range []struct {
		projects *projectList
		body     string
		want     int
	}{
		{inTour, `{"file":"missing.go"}`, http.StatusBadRequest},
		{inTour, `{"file":"cmd/../cmd/api/main.go"}`, http.StatusBadRequest},
		{notAnalyzed, `{"file":"cmd/api/main.go"}`, http.StatusConflict},
	} {
		url := startServerWith(t, slog.New(slog.DiscardHandler), tt.projects) + "/api/projects/app/tour/read"
		if got := putMark(t, url, tt.body, "same-origin"); got != tt.want {
			t.Errorf("PUT %s = %d, want %d", tt.body, got, tt.want)
		}

		if tt.projects.read != nil {
			t.Errorf("read files = %v, want none", tt.projects.read)
		}
	}
}

// 保存できなければ、500 を返し、理由は記録にだけ出す
func TestReadFilesAPIFailure(t *testing.T) {
	t.Parallel()

	var record strings.Builder

	base := startServerWith(t, slog.New(slog.NewTextHandler(&record, nil)), &projectList{
		registered: []string{"shop-api"},
		readErr:    errors.New("write /store/read/x.gob: no space left on device"),
	})

	url := base + "/api/projects/shop-api/tour/read"

	if got := putMark(t, url, `{"file":"cmd/api/main.go"}`, "same-origin"); got != http.StatusInternalServerError {
		t.Errorf("PUT = %d, want 500", got)
	}

	if status, _, body := get(t, url); status != http.StatusInternalServerError || strings.Contains(body, "space") {
		t.Errorf("GET = %d %q, want 500 without the reason", status, body)
	}

	if want := "no space left"; !strings.Contains(record.String(), want) {
		t.Errorf("record = %q, want %q", record.String(), want)
	}
}

func (p *projectList) ReadFiles(id string) ([]string, error) {
	if !slices.Contains(p.registered, id) {
		return nil, fmt.Errorf("read files read in %s: %w", id, usecase.ErrProjectNotFound)
	}

	return p.read, p.readErr
}

func (p *projectList) MarkRead(id, path string) error {
	if !slices.Contains(p.registered, id) {
		return fmt.Errorf("mark %s read in %s: %w", path, id, usecase.ErrProjectNotFound)
	}

	if p.tourErr != nil {
		return p.tourErr
	}

	if tour, ok := p.tours[id]; ok &&
		!slices.ContainsFunc(tour, func(f domain.TourFile) bool { return f.Path == path }) {
		return fmt.Errorf("mark %s read in %s: %w", path, id, usecase.ErrNotInTour)
	}

	if p.readErr != nil {
		return p.readErr
	}

	if !slices.Contains(p.read, path) {
		p.read = append(p.read, path)
	}

	return nil
}
