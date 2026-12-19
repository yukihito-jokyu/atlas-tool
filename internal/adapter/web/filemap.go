package web

import (
	"log/slog"
	"net/http"

	"github.com/yukihito-jokyu/atlas-tool/internal/usecase"
)

// FileMapResponse は、GET /api/projects/{id}/file-map?file=<path> の応答（MAP-06、MAP-07）。
type FileMapResponse struct {
	// Selected は、選んでいるファイルの path。解析結果にないファイルを選んだときは空にする。
	Selected     string `json:"selected"`
	SelectedTest bool   `json:"selectedTest"`
	// Users は、Selected を直すと影響を受けるファイル。段、path の順に並べる。
	Users []FileUser `json:"users"`
	// Used は、Selected が名前を使っているファイルのうち、Selected と Users にないもの。path の順に並べる。
	Used []FileUsed `json:"used"`
}

// FileUser は、選んだファイルを直すと影響を受けるファイル。depth は段で、1 なら直接、2 以上なら間接。
type FileUser struct {
	Path  string `json:"path"`
	Test  bool   `json:"test"`
	Depth int    `json:"depth"`
	// Links は、このファイルの関数が 1 つ手前の段で呼ぶ関数のあるファイルの path。段が同じか大きいファイルも入ることがある。
	Links []string `json:"links"`
	// Functions は、このファイルで影響を受ける関数の、箱と同じ短い名前。段の順に並べる（MAP-10）。
	Functions []string `json:"functions"`
}

// FileUsed は、選んだファイルが名前を使っているファイル。
type FileUsed struct {
	Path string `json:"path"`
	Test bool   `json:"test"`
}

func handleFileMap(logger *slog.Logger, projects Projects) http.HandlerFunc {
	return handleSaved(logger, "file", projects.FileMap, newFileMapResponse)
}

func newFileMapResponse(view usecase.FileView) FileMapResponse {
	res := FileMapResponse{
		Selected:     view.Selected.Path,
		SelectedTest: view.Selected.Path != "" && view.Selected.IsTest(),
		Users:        make([]FileUser, 0, len(view.Map.Users)),
		Used:         make([]FileUsed, 0, len(view.Map.Used)),
	}

	for _, impact := range view.Map.Users {
		names := make([]string, 0, len(impact.Functions))
		for _, fn := range impact.Functions {
			names = append(names, fn.Target.ShortName())
		}

		res.Users = append(res.Users, FileUser{
			Path: impact.File.Path, Test: impact.File.IsTest(), Depth: impact.Depth,
			Links: append([]string{}, impact.Links...), Functions: names,
		})
	}

	for _, file := range view.Map.Used {
		res.Used = append(res.Used, FileUsed{Path: file.Path, Test: file.IsTest()})
	}

	return res
}
