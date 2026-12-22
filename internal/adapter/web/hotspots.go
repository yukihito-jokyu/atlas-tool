package web

import (
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// 期間を選べるようにするまでの、変更を数える期間（HOT-03）。画面案の初めの値
const hotspotDays = 90

// HotspotsResponse は、GET /api/projects/{id}/hotspots の応答（HOT-01、HOT-06、HOT-07）。
type HotspotsResponse struct {
	// Days は、変更を数えた期間の日数。
	Days int `json:"days"`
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
		since := time.Now().AddDate(0, 0, -hotspotDays)
		hotspots, err := projects.Hotspots(r.Context(), r.PathValue("id"), since)

		switch {
		case r.Context().Err() != nil:
			// 画面を離れて、要求をやめたとき。もう返す相手がいない
		case err != nil:
			failSaved(w, r, logger, err)
		default:
			writeJSON(w, r, logger, http.StatusOK, newHotspotsResponse(hotspots))
		}
	}
}

func newHotspotsResponse(hotspots []domain.Hotspot) HotspotsResponse {
	res := HotspotsResponse{Days: hotspotDays, Hotspots: make([]HotspotItem, 0, len(hotspots))}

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
