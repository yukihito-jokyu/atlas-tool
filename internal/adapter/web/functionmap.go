package web

import (
	"log/slog"
	"net/http"
	"net/url"
	"strconv"

	"github.com/yukihito-jokyu/atlas-tool/internal/usecase"
)

// defaultDepth は、depth を選ばないときの、呼んでいる側の段の上限。
const defaultDepth = 3

// FunctionMapResponse は、GET /api/projects/{id}/function-map?file=<path>&function=<FullName>&line=<始まる行>&depth=<深さ> の
// 応答（FUN-01）。
// function がなければ file の中で、file もなければ全体で、最も多くの関数から呼ばれている関数を選ぶ（MAP-14）。
// 深さは 1、3、all で、ないときとほかの値のときは、3 にする（FUN-03、NAV-03）。
type FunctionMapResponse struct {
	// Functions は、描く関数。初めが選んだ関数で、解析結果にないものを選んだときは空にする。
	Functions []MapFunction `json:"functions"`
	Calls     []MapCall     `json:"calls"`
	// Depth は、呼んでいる側を描いた段の上限。0 なら、すべて。
	Depth  int            `json:"depth"`
	Counts FunctionCounts `json:"counts"`
	// Entries は、選んだ関数から届く入口。描いた段の先にあるものも入る（FUN-04）。
	Entries []ReachedEntry `json:"entries"`
}

// MapFunction は、図に描く関数。depth は、選んだ関数が 0、呼んでいる側が段、呼ばれる側だけのものが -1。
type MapFunction struct {
	FullName string `json:"fullName"`
	// Name は、箱に出す短い名前。メソッドは、型の名前を付ける。
	Name  string `json:"name"`
	File  string `json:"file"`
	Line  int    `json:"line"`
	Test  bool   `json:"test"`
	Depth int    `json:"depth"`
}

// MapCall は、from が to を呼ぶこと。どちらも functions の番号。lines は、from のファイルの、呼び出しを書いた行。
type MapCall struct {
	From  int   `json:"from"`
	To    int   `json:"to"`
	Lines []int `json:"lines"`
}

// FunctionCounts は、選んだ関数とじかにつながる関数の数（FUN-06）。callers にテストを入れない。
type FunctionCounts struct {
	Callers int `json:"callers"`
	Tests   int `json:"tests"`
	Callees int `json:"callees"`
}

// ReachedEntry は、届く入口。method と path は、コードから読み取れないと空になる。file と line は、登録を書いた場所。
// calls は、登録する関数が受け付ける関数を呼ぶ線の、calls の番号。登録する関数が、描いた段の先にあれば空にする。
type ReachedEntry struct {
	Method string `json:"method"`
	Path   string `json:"path"`
	File   string `json:"file"`
	Line   int    `json:"line"`
	Calls  []int  `json:"calls"`
}

func handleFunctionMap(logger *slog.Logger, projects Projects) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		choice := usecase.FunctionChoice{File: query.Get("file"), Function: query.Get("function")}

		// 行が壊れていても、名前で選ぶ（NAV-03）
		if line, err := strconv.Atoi(query.Get("line")); err == nil {
			choice.Line = line
		}

		limit := depthLimit(query)

		view, err := projects.FunctionMap(r.PathValue("id"), choice, limit)
		if err != nil {
			failSaved(w, r, logger, err)

			return
		}

		writeJSON(w, r, logger, http.StatusOK, newFunctionMapResponse(view, limit))
	}
}

// depthLimit は、条件の depth を、たどる段の上限にする。0 は、すべてたどること（FUN-03）。
func depthLimit(query url.Values) int {
	switch query.Get("depth") {
	case "1":
		return 1
	case "all":
		return 0
	default:
		return defaultDepth
	}
}

func newFunctionMapResponse(view usecase.FunctionView, limit int) FunctionMapResponse {
	res := FunctionMapResponse{
		Functions: make([]MapFunction, 0, len(view.Map.Functions)),
		Calls:     make([]MapCall, 0, len(view.Map.Links)),
		Depth:     limit,
		Counts:    FunctionCounts(view.Map.Counts()),
		Entries:   make([]ReachedEntry, 0, len(view.Entries)),
	}

	for _, fn := range view.Map.Functions {
		res.Functions = append(res.Functions, MapFunction{
			FullName: fn.FullName,
			Name:     fn.ShortName(),
			File:     fn.File,
			Line:     fn.StartLine,
			Test:     fn.IsTest(),
			Depth:    fn.Depth,
		})
	}

	for _, link := range view.Map.Links {
		res.Calls = append(res.Calls, MapCall(link))
	}

	for _, entry := range view.Entries {
		res.Entries = append(res.Entries, ReachedEntry{
			Method: entry.Method, Path: entry.Path, File: entry.File, Line: entry.Line,
			Calls: append([]int{}, view.Map.LinksTo(entry)...),
		})
	}

	return res
}
