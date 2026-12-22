package web

import (
	"log/slog"
	"net/http"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// TourResponse は、GET /api/projects/{id}/tour の応答（TUR-01、TUR-02）。
type TourResponse struct {
	// Files は、初めて読む人がファイルを読む順番。
	Files []TourItem `json:"files"`
}

// TourItem は、読む順番の 1 件。
type TourItem struct {
	// Path は、解析したフォルダからの相対パス。
	Path string `json:"path"`
	// Reason は、読む理由。ファイルのコメントと定型文だけで作る。
	Reason string `json:"reason"`
}

func handleTour(logger *slog.Logger, tours Tours) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tour, err := tours.Tour(r.PathValue("id"))
		if err != nil {
			failSaved(w, r, logger, err)

			return
		}

		writeJSON(w, r, logger, http.StatusOK, newTourResponse(tour))
	}
}

func newTourResponse(tour []domain.TourFile) TourResponse {
	res := TourResponse{Files: make([]TourItem, 0, len(tour))}
	for _, file := range tour {
		res.Files = append(res.Files, TourItem{Path: file.Path, Reason: file.Reason})
	}

	return res
}
