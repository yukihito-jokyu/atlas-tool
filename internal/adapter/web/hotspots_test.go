package web

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"testing"
	"time"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
	"github.com/yukihito-jokyu/atlas-tool/internal/usecase"
)

// HOT-06、HOT-07。注意度を並べたまま、行の計算に使う数と、半端な注意度を丸めずに返す。期間がないときは、変更を 90 日で数える
func TestHotspotsAPI(t *testing.T) {
	t.Parallel()

	projects := &projectList{hotspots: map[string][]domain.Hotspot{
		"app": {
			{Path: "model/order.go", Users: 4, Changes: 9},
			{Path: "order/quote.go", Users: 1, Changes: 7},
			{Path: "order/price.go", Users: 2, Changes: 3, Tested: true},
			{Path: "main.go"},
		},
		"empty": {},
	}}
	base := startServerWith(t, slog.New(slog.DiscardHandler), projects)

	status, contentType, body := get(t, base+"/api/projects/app/hotspots")
	want := `{"period":"90d","hotspots":[` +
		`{"path":"model/order.go","users":4,"changes":9,"tested":false,"score":"54"},` +
		`{"path":"order/quote.go","users":1,"changes":7,"tested":false,"score":"10.5"},` +
		`{"path":"order/price.go","users":2,"changes":3,"tested":true,"score":"6"},` +
		`{"path":"main.go","users":0,"changes":0,"tested":false,"score":"0"}]}` + "\n"

	if status != http.StatusOK || contentType != "application/json" || body != want {
		t.Errorf("GET hotspots = %d %s %s, want 200 application/json %s", status, contentType, body, want)
	}

	if len(projects.since) != 1 {
		t.Fatalf("Hotspots was asked %d times, want 1", len(projects.since))
	}

	if ago := time.Since(projects.since[0]); ago < 90*24*time.Hour-time.Hour || ago > 90*24*time.Hour+time.Hour {
		t.Errorf("changes counted from %v ago, want 90 days", ago)
	}

	if _, _, body := get(t, base+"/api/projects/empty/hotspots"); body != `{"period":"90d","hotspots":[]}`+"\n" {
		t.Errorf("GET hotspots of an empty project = %q, want no rows", body)
	}

	if status, _, _ := get(t, base+"/api/projects/unknown/hotspots"); status != http.StatusNotFound {
		t.Errorf("GET /api/projects/unknown/hotspots = %d, want 404", status)
	}
}

// HOT-03。選んだ期間で変更を数え、数えた期間を返す。知らない期間は 90 日にする
func TestHotspotsAPIPeriod(t *testing.T) {
	t.Parallel()

	const day = 24 * time.Hour

	cases := map[string]struct {
		period string
		ago    time.Duration
	}{
		"30d":     {"30d", 30 * day},
		"90d":     {"90d", 90 * day},
		"1y":      {"1y", 365 * day},
		"unknown": {"90d", 90 * day},
	}

	for param, want := range cases {
		t.Run(param, func(t *testing.T) {
			t.Parallel()

			projects := &projectList{hotspots: map[string][]domain.Hotspot{"app": {}}}
			base := startServerWith(t, slog.New(slog.DiscardHandler), projects)

			_, _, body := get(t, base+"/api/projects/app/hotspots?period="+param)
			if wantBody := `{"period":"` + want.period + `","hotspots":[]}` + "\n"; body != wantBody {
				t.Errorf("GET hotspots?period=%s = %q, want %q", param, body, wantBody)
			}

			// 1 年は、うるう年をまたぐと 366 日になる
			if ago := time.Since(projects.since[0]); ago < want.ago-time.Hour || ago > want.ago+day+time.Hour {
				t.Errorf("period %s counted changes from %v ago, want %v", param, ago, want.ago)
			}
		})
	}
}

func TestHotspotsAPIWithoutAnalysis(t *testing.T) {
	t.Parallel()

	base := startServerWith(t, slog.New(slog.DiscardHandler), &projectList{
		hotspotsErr: fmt.Errorf("read hotspots of app: %w", usecase.ErrNotAnalyzed),
	})

	status, _, body := get(t, base+"/api/projects/app/hotspots")
	if want := `{"problem":"notAnalyzed"}` + "\n"; status != http.StatusConflict || body != want {
		t.Errorf("GET hotspots = %d %q, want 409 %q", status, body, want)
	}
}

func (p *projectList) Hotspots(_ context.Context, id string, since time.Time) ([]domain.Hotspot, error) {
	if p.hotspotsErr != nil {
		return nil, p.hotspotsErr
	}

	p.since = append(p.since, since)

	hotspots, ok := p.hotspots[id]
	if !ok {
		return nil, fmt.Errorf("read hotspots of %s: %w", id, usecase.ErrProjectNotFound)
	}

	return hotspots, nil
}
