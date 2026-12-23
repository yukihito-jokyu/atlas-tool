package web

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
	"github.com/yukihito-jokyu/atlas-tool/internal/usecase"
)

// パス 1 つには十分で、間違えて送った大きなものを読み切らない大きさ
const maxReadRequest = 16 << 10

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

// ReadFilesResponse は、GET /api/projects/{id}/tour/read の応答（TUR-04、TUR-06）。
type ReadFilesResponse struct {
	// Files は、読んだファイルのパス。読んだ順に並べる。今の読む順番にないファイルも含む。
	Files []string `json:"files"`
}

// ReadFileRequest は、PUT /api/projects/{id}/tour/read の要求。何度送っても、同じ記録になる。
// file がないか、保存した解析結果の読む順番になければ 400 を、使える解析結果がなければ 409 を返す。
type ReadFileRequest struct {
	// File は、読んだファイルの、tour の path。
	File string `json:"file"`
}

func handleReadFiles(logger *slog.Logger, tours Tours) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		files, err := tours.ReadFiles(r.PathValue("id"))
		if err != nil {
			failMarks(w, r, logger, err)

			return
		}

		writeJSON(w, r, logger, http.StatusOK, ReadFilesResponse{Files: append([]string{}, files...)})
	}
}

func handleMarkRead(logger *slog.Logger, tours Tours) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req ReadFileRequest

		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxReadRequest))
		if err == nil {
			err = json.Unmarshal(body, &req)
		}

		if err != nil || req.File == "" {
			http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)

			return
		}

		err = tours.MarkRead(r.PathValue("id"), req.File)
		if errors.Is(err, usecase.ErrNotInTour) {
			http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)

			return
		}

		if err != nil {
			failSaved(w, r, logger, err)

			return
		}

		w.WriteHeader(http.StatusNoContent)
	}
}
