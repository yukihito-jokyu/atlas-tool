package web

import (
	"log/slog"
	"net/http"

	"github.com/yukihito-jokyu/atlas-tool/internal/usecase"
)

// OverviewResponse は、GET /api/projects/{id}/overview の応答（DIR-03、DIR-04）。
type OverviewResponse struct {
	Packages int `json:"packages"`
	// Files は、テストのファイルも含めた数。Functions は、テスト以外の関数とメソッドの数。
	Files     int `json:"files"`
	Functions int `json:"functions"`
	// Cycles は、フォルダを上の階層でまとめたときに循環する import の経路。経路は、最初のフォルダに戻るまでを並べる。
	Cycles [][]string `json:"cycles"`
	// WidePackages は、直すと影響が広いパッケージを、届くパッケージの数が多い順に並べる。
	WidePackages []WidePackageItem `json:"widePackages"`
}

// WidePackageItem は、直すと影響が広いパッケージ。届くパッケージの数は、Direct と Indirect の数の和。
type WidePackageItem struct {
	Path string `json:"path"`
	Dir  string `json:"dir"`
	// Direct は、このパッケージを import しているパッケージの dir。Indirect は、その先で届くパッケージの dir。段、path の順に並べる。
	Direct   []string `json:"direct"`
	Indirect []string `json:"indirect"`
}

func handleOverview(logger *slog.Logger, projects Projects) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		overview, err := projects.Overview(r.PathValue("id"))
		if err != nil {
			failSaved(w, r, logger, err)

			return
		}

		writeJSON(w, r, logger, http.StatusOK, newOverviewResponse(overview))
	}
}

func newOverviewResponse(overview usecase.Overview) OverviewResponse {
	res := OverviewResponse{
		Packages:     overview.Totals.Packages,
		Files:        overview.Totals.Files,
		Functions:    overview.Totals.Functions,
		Cycles:       append([][]string{}, overview.Cycles...),
		WidePackages: make([]WidePackageItem, 0, len(overview.WidePackages)),
	}

	for _, wide := range overview.WidePackages {
		item := WidePackageItem{
			Path:     wide.Package.Path,
			Dir:      wide.Package.Dir,
			Direct:   []string{},
			Indirect: []string{},
		}

		for _, impact := range wide.Impacts {
			if impact.Depth == 1 {
				item.Direct = append(item.Direct, impact.Target.Dir)
			} else {
				item.Indirect = append(item.Indirect, impact.Target.Dir)
			}
		}

		res.WidePackages = append(res.WidePackages, item)
	}

	return res
}
