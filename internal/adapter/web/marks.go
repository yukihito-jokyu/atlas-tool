package web

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
	"github.com/yukihito-jokyu/atlas-tool/internal/usecase"
)

// 関数の名前 1 つには十分で、間違えて送った大きなものを読み切らない大きさ
const maxMarkRequest = 16 << 10

// Marks は、変更の確認で確認した印を読み、付け外す（DIF-10）。どちらも、登録していないプロジェクトには usecase.ErrProjectNotFound を返す。
type Marks interface {
	Marked(id string, scope domain.MarkScope) ([]string, error)
	Mark(id string, mark domain.Mark, checked bool) error
}

// MarksResponse は、GET /api/projects/{id}/marks?branch=<ブランチ> の応答。作業中の変更は、worktree=1 も付ける。
// branch は、changes の応答の branch で、選んだ名前でなく、見つけた名前を使う。
type MarksResponse struct {
	// Functions は、確認した関数の、changes の places の fullName。付けた順に並べる。
	Functions []string `json:"functions"`
}

// MarkRequest は、PUT /api/projects/{id}/marks?branch=<ブランチ> の要求。何度送っても、同じ印になる。function か checked がなければ、400 を返す。
type MarkRequest struct {
	Function string `json:"function"`
	Checked  bool   `json:"checked"`
}

func markScope(query url.Values) domain.MarkScope {
	return domain.MarkScope{Branch: query.Get("branch"), Worktree: isWorktree(query)}
}

func handleMarked(logger *slog.Logger, marks Marks) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		found, err := marks.Marked(r.PathValue("id"), markScope(r.URL.Query()))
		if err != nil {
			failMarks(w, r, logger, err)

			return
		}

		writeJSON(w, r, logger, http.StatusOK, MarksResponse{Functions: found})
	}
}

func handleMark(logger *slog.Logger, marks Marks) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// MarkRequest と同じ形を、checked がないか null の要求を外す要求と取り違えないよう、ポインターで読む
		var req struct {
			Function string `json:"function"`
			Checked  *bool  `json:"checked"`
		}

		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxMarkRequest))
		if err == nil {
			err = json.Unmarshal(body, &req)
		}

		if err != nil || req.Function == "" || req.Checked == nil {
			http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)

			return
		}

		mark := domain.Mark{Scope: markScope(r.URL.Query()), FullName: req.Function}
		if err = marks.Mark(r.PathValue("id"), mark, *req.Checked); err != nil {
			failMarks(w, r, logger, err)

			return
		}

		w.WriteHeader(http.StatusNoContent)
	}
}

func failMarks(w http.ResponseWriter, r *http.Request, logger *slog.Logger, err error) {
	if errors.Is(err, usecase.ErrProjectNotFound) {
		http.NotFound(w, r)

		return
	}

	fail(w, r, logger, err)
}
