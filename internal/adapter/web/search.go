package web

import (
	"context"
	"log/slog"
	"net/http"
	"strings"

	"github.com/yukihito-jokyu/atlas-tool/internal/usecase"
)

// 画面が探す 200 文字までの言葉を、3 つの書き方で送っても収まるバイトの数
const maxSearchText = 4 << 10

// CodeSearcher は、コードの中から、texts のどれかを含む行を探す（SCH-01）。返すエラーは Names と同じほか、
// ctx が切れると、途中でやめて ctx のエラーを返す。
type CodeSearcher interface {
	SearchCode(ctx context.Context, id string, texts []string) (usecase.CodeSearch, error)
}

// SearchResponse は、GET /api/projects/{id}/search?text=<言葉> の応答（SCH-01）。
// text は、濁点を別の文字で持つ書き方のように、同じ言葉の別の書き方をいくつも並べられ、どれかを含む行を返す。
type SearchResponse struct {
	// Hits は、初めの 5 件。
	Hits []SearchHit `json:"hits"`
	// Count は、言葉を含むすべての行の数。
	Count int `json:"count"`
	// Unread は、読めないか大きすぎて、探していないファイルの数。
	Unread int `json:"unread"`
}

// SearchHit は、言葉を含む行。
type SearchHit struct {
	File string `json:"file"`
	Line int    `json:"line"`
	// Text は、前後の空白を除いた行。長い行は、言葉の前後だけにする。
	Text string `json:"text"`
	Test bool   `json:"test"`
}

func handleSearch(logger *slog.Logger, searcher CodeSearcher) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		texts, ok := searchTexts(r.URL.Query()["text"])
		if !ok {
			http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)

			return
		}

		found, err := searcher.SearchCode(r.Context(), r.PathValue("id"), texts)

		switch {
		case r.Context().Err() != nil:
			// 画面が次の文字を探し始めて、この要求をやめたとき。もう返す相手がいない
		case err != nil:
			failSaved(w, r, logger, err)
		default:
			writeJSON(w, r, logger, http.StatusOK, newSearchResponse(found))
		}
	}
}

// searchTexts は、前後の空白を除いた言葉を返す。空の言葉はすべての行に当たるので、あれば false を返す。
func searchTexts(texts []string) ([]string, bool) {
	size := 0
	trimmed := make([]string, 0, len(texts))

	for _, text := range texts {
		size += len(text)

		text = strings.TrimSpace(text)
		if text == "" {
			return nil, false
		}

		trimmed = append(trimmed, text)
	}

	return trimmed, size > 0 && size <= maxSearchText
}

func newSearchResponse(found usecase.CodeSearch) SearchResponse {
	res := SearchResponse{Hits: make([]SearchHit, 0, len(found.Hits)), Count: found.Count, Unread: found.Unread}
	for _, hit := range found.Hits {
		res.Hits = append(res.Hits, SearchHit(hit))
	}

	return res
}
