package web

import (
	"log/slog"
	"net/http"

	"github.com/yukihito-jokyu/atlas-tool/internal/usecase"
)

// NamesResponse は、GET /api/projects/{id}/names の応答（SCH-01）。
// 打つたびに解析結果を読み直さずに済むよう、すべての名前を 1 度に返し、画面で探す。
type NamesResponse struct {
	Files     []NamedFile     `json:"files"`
	Functions []NamedFunction `json:"functions"`
}

// NamedFile は、検索欄で探すファイル。
type NamedFile struct {
	Path string `json:"path"`
	Test bool   `json:"test"`
}

// NamedFunction は、検索欄で探す関数。
type NamedFunction struct {
	FullName string `json:"fullName"`
	// Name は、図の箱と同じ短い名前。メソッドは、型の名前を付ける。
	Name string `json:"name"`
	File string `json:"file"`
	Line int    `json:"line"`
	Test bool   `json:"test"`
}

func handleNames(logger *slog.Logger, names Names) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		found, err := names.Names(r.PathValue("id"))
		if err != nil {
			failSaved(w, r, logger, err)

			return
		}

		writeJSON(w, r, logger, http.StatusOK, newNamesResponse(found))
	}
}

func newNamesResponse(names usecase.Names) NamesResponse {
	res := NamesResponse{
		Files:     make([]NamedFile, 0, len(names.Files)),
		Functions: make([]NamedFunction, 0, len(names.Functions)),
	}

	for _, file := range names.Files {
		res.Files = append(res.Files, NamedFile{Path: file.Path, Test: file.IsTest()})
	}

	for _, fn := range names.Functions {
		res.Functions = append(res.Functions, NamedFunction{
			FullName: fn.FullName, Name: fn.ShortName(), File: fn.File, Line: fn.StartLine, Test: fn.IsTest(),
		})
	}

	return res
}
