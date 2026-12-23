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
	Marked(id string, scope domain.MarkScope) ([]domain.Mark, error)
	Mark(id string, mark domain.Mark, checked bool) error
}

// MarksResponse は、GET /api/projects/{id}/marks?branch=<ブランチ> の応答。作業中の変更は、worktree=1 も付ける。
// branch は、changes の応答の branch で、選んだ名前でなく、見つけた名前を使う。
type MarksResponse struct {
	// Functions は、確認した関数。付けた順に並べる。
	Functions []MarkedFunction `json:"functions"`
}

// MarkedFunction は、確認した関数。digest が、今の changes の places の digest と違えば、確認した後に中身が変わっている（DIF-11）。
type MarkedFunction struct {
	// Function は、changes の places の fullName。
	Function string `json:"function"`
	// Digest は、確認したときの、places の digest。
	Digest string `json:"digest"`
}

// MarkRequest は、PUT /api/projects/{id}/marks?branch=<ブランチ> の要求。何度送っても、同じ印になる。
// function か checked がないときと、印を付けるのに digest がないときは、400 を返す。
type MarkRequest struct {
	Function string `json:"function"`
	Checked  bool   `json:"checked"`
	// Digest は、付ける印の、places の digest。外すときは見ない。
	Digest string `json:"digest,omitempty"`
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

		res := MarksResponse{Functions: make([]MarkedFunction, 0, len(found))}
		for _, mark := range found {
			res.Functions = append(res.Functions, MarkedFunction{Function: mark.FullName, Digest: mark.Digest})
		}

		writeJSON(w, r, logger, http.StatusOK, res)
	}
}

func handleMark(logger *slog.Logger, marks Marks) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// MarkRequest と同じ形を、checked がないか null の要求を外す要求と取り違えないよう、ポインターで読む
		var req struct {
			Function string `json:"function"`
			Checked  *bool  `json:"checked"`
			Digest   string `json:"digest"`
		}

		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxMarkRequest))
		if err == nil {
			err = json.Unmarshal(body, &req)
		}

		if err != nil || req.Function == "" || req.Checked == nil || *req.Checked && req.Digest == "" {
			http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)

			return
		}

		mark := domain.Mark{Scope: markScope(r.URL.Query()), FullName: req.Function, Digest: req.Digest}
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
