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

const (
	// パス 1 つには十分で、間違えて送った大きなものを読み切らない大きさ
	maxReadRequest = 16 << 10
	// 数千のファイルの順番には十分な大きさ
	maxOrderRequest = 1 << 20
)

// TourResponse は、GET /api/projects/{id}/tour と、PUT /api/projects/{id}/tour/order の応答（TUR-01、TUR-02、TUR-05）。
type TourResponse struct {
	// Files は、初めて読む人がファイルを読む順番。利用者が変えていれば、変えた順番にする。
	Files []TourItem `json:"files"`
	// Original は、解析の結果から作った順番。変えた順番を戻すときに使う。
	Original []TourItem `json:"original"`
}

// TourOrderRequest は、PUT /api/projects/{id}/tour/order の要求（TUR-05、TUR-06）。何度送っても、同じ順番になる。
// files が空か、保存した解析結果の読む順番にないファイルか、同じファイルを 2 度含むか、removed と同じファイルを含めば 400 を、
// 使える解析結果がなければ 409 を返す。
type TourOrderRequest struct {
	// Files は、残すファイルの tour の path。読む順に並べる。
	Files []string `json:"files"`
	// Removed は、外すファイルの tour の path。どちらにもないファイル（欄を開いた後に解析し直して増えたもの）は、外さずに後ろに足す。
	Removed []string `json:"removed"`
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

func handleArrangeTour(logger *slog.Logger, tours Tours) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req TourOrderRequest

		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxOrderRequest))
		if err == nil {
			err = json.Unmarshal(body, &req)
		}

		if err != nil {
			http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)

			return
		}

		tour, err := tours.ArrangeTour(r.PathValue("id"), req.Files, req.Removed)
		if errors.Is(err, usecase.ErrNotInTour) {
			http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)

			return
		}

		if err != nil {
			failSaved(w, r, logger, err)

			return
		}

		writeJSON(w, r, logger, http.StatusOK, newTourResponse(tour))
	}
}

func newTourResponse(tour usecase.TourView) TourResponse {
	return TourResponse{Files: tourItems(tour.Files), Original: tourItems(tour.Original)}
}

func tourItems(files []domain.TourFile) []TourItem {
	items := make([]TourItem, 0, len(files))
	for _, file := range files {
		items = append(items, TourItem{Path: file.Path, Reason: file.Reason})
	}

	return items
}

// ReadFilesResponse は、GET /api/projects/{id}/tour/read の応答（TUR-04、TUR-06）。
type ReadFilesResponse struct {
	// Files は、読んだファイルのパス。読んだ順に並べる。今の読む順番にないファイルも含む。
	Files   []string `json:"files"`
	Removed []string `json:"removed"`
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
