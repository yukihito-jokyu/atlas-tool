package web

import (
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// HotspotsResponse は、GET /api/projects/{id}/hotspots?period=<期間> の応答（HOT-01、HOT-03、HOT-06、HOT-07）。
type HotspotsResponse struct {
	// Period は、変更を数えた期間。30d、90d、1y のどれか。
	Period domain.ChurnPeriod `json:"period"`
	// Hotspots は、解析したファイルのうちテスト以外のすべてを、注意度の高い順に並べる。注意度が同じファイルは、パスの順にする。
	Hotspots []HotspotItem `json:"hotspots"`
}

// HotspotItem は、注意するファイルの 1 行。
type HotspotItem struct {
	// Path は、解析したフォルダからの相対パス。
	Path string `json:"path"`
	// Users は、このファイルで宣言した名前を使っている、テスト以外の別のファイルの数。
	Users int `json:"users"`
	// Changes は、期間内にこのファイルを変えたコミットの数。
	Changes int  `json:"changes"`
	Tested  bool `json:"tested"`
	// Score は、注意度を 10 進で書いたもの。1.5 倍で半端になる値（10.5）も、丸めずに書く。
	Score string `json:"score"`
}

func handleHotspots(logger *slog.Logger, projects Hotspots) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		period := churnPeriod(r.URL.Query().Get("period"))
		hotspots, err := projects.Hotspots(r.Context(), r.PathValue("id"), period.Since(time.Now()))

		switch {
		case r.Context().Err() != nil:
			// 画面を離れて、要求をやめたとき。もう返す相手がいない
		case err != nil:
			failSaved(w, r, logger, err)
		default:
			writeJSON(w, r, logger, http.StatusOK, newHotspotsResponse(period, hotspots))
		}
	}
}

// ないときと知らない値のときは、画面案の初めの値の 90 日にする。たどる深さと同じ扱い
func churnPeriod(param string) domain.ChurnPeriod {
	switch period := domain.ChurnPeriod(param); period {
	case domain.Churn30Days, domain.Churn1Year:
		return period
	default:
		return domain.Churn90Days
	}
}

func newHotspotsResponse(period domain.ChurnPeriod, hotspots []domain.Hotspot) HotspotsResponse {
	res := HotspotsResponse{Period: period, Hotspots: make([]HotspotItem, 0, len(hotspots))}

	for _, h := range hotspots {
		res.Hotspots = append(res.Hotspots, HotspotItem{
			Path:    h.Path,
			Users:   h.Users,
			Changes: h.Changes,
			Tested:  h.Tested,
			Score:   strconv.FormatFloat(h.Score(), 'f', -1, 64),
		})
	}

	return res
}
