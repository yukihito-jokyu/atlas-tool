package web

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/yukihito-jokyu/atlas-tool/internal/usecase"
)

// BranchesResponse は、GET /api/projects/{id}/branches?base=<比べる先> の応答（DIF-01、DIF-14）。base がなければ、既定のブランチと比べる。
type BranchesResponse struct {
	// Current は、今いるブランチ。ブランチにいなければ、空にする。
	Current string `json:"current"`
	// Base は、コミットを数えた比べる先。見つからなければ空にし、branches の commits は 0 にする。
	Base string `json:"base"`
	// Worktree は、作業中の変更を選べること。GitHub から取得したプロジェクトのフォルダは、atlas だけが使うので、選べない。
	Worktree bool `json:"worktree"`
	// Branches は、手元と origin のブランチ。最後のコミットの新しい順に並べる。
	Branches []BranchItem `json:"branches"`
}

// BranchItem は、比べるブランチの候補。commits は、Base にないコミットの数。last は、ブランチの最後のコミットの日時を RFC 3339 で書いたもの。
type BranchItem struct {
	Name    string `json:"name"`
	Commits int    `json:"commits"`
	Last    string `json:"last"`
}

func handleBranches(logger *slog.Logger, changes Changes) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		found, err := changes.Branches(r.Context(), r.PathValue("id"), r.URL.Query().Get("base"))

		switch {
		// 画面を離れたか、atlas を止めたので、答える相手がいない
		case err != nil && r.Context().Err() != nil:
		case errors.Is(err, usecase.ErrProjectNotFound):
			http.NotFound(w, r)
		case err != nil:
			fail(w, r, logger, err)
		default:
			res := BranchesResponse{
				Current:  found.Current,
				Base:     found.Base,
				Worktree: found.Worktree,
				Branches: make([]BranchItem, 0, len(found.Branches)),
			}
			for _, branch := range found.Branches {
				res.Branches = append(res.Branches, BranchItem{
					Name: branch.Name, Commits: branch.Commits, Last: formatTime(branch.Last),
				})
			}

			writeJSON(w, r, logger, http.StatusOK, res)
		}
	}
}
