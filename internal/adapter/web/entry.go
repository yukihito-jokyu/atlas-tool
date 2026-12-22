package web

import (
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
	"github.com/yukihito-jokyu/atlas-tool/internal/usecase"
)

// EntryResponse は、GET /api/projects/{id}/entry?method=<メソッド>&path=<パス>&file=<登録のパス>&line=<登録の行> の応答
// （ENT-01〜ENT-07）。file がなければ、呼ばれる関数のファイルが最も多い入口を選ぶ。
type EntryResponse struct {
	// Entries は、メニューに出す入口。パスの順に並べ、パスの決まらない入口は後ろに置く。
	Entries []EntryItem `json:"entries"`
	// Selected は、entries の中の、選んだ入口の番号。選んだ入口が解析結果になければ -1。
	Selected int             `json:"selected"`
	Steps    []EntryStepItem `json:"steps"`
	// Tests は、選んだ入口を通しで確かめるテスト。Unsure は、確かめているかもしれないが、コードを読むだけでは決まらないテスト。
	Tests  []EntryFunction `json:"tests"`
	Unsure []EntryFunction `json:"unsure"`
}

// EntryItem は、メニューに出す入口。file と line は、登録を書いた場所。middleware は、通る Middleware の数。
type EntryItem struct {
	Method string `json:"method"`
	Path   string `json:"path"`
	File   string `json:"file"`
	Line   int    `json:"line"`
	// Handler は、受け付ける関数。わからなければ、fullName も name も空。
	Handler    EntryFunction `json:"handler"`
	Middleware int           `json:"middleware"`
}

// EntryStepItem は、入口から呼ばれる関数の 1 行（ENT-02、ENT-03、ENT-06）。
type EntryStepItem struct {
	Number int `json:"number"`
	Depth  int `json:"depth"`
	// First は、同じ関数が前の行にあるときの、その行の number。初めて出たときは 0。
	First int           `json:"first"`
	Fn    EntryFunction `json:"fn"`
	// Comment は、関数のコメントの 1 行目。「Create は」のように、関数の名前で始まれば、それを除く。
	Comment string `json:"comment"`
	// CallFile と CallLine は、呼んでいる行。Middleware と受け付ける関数では、登録の行。
	CallFile string `json:"callFile"`
	CallLine int    `json:"callLine"`
}

// EntryFunction は、関数と、それを書いた場所。宣言が解析結果になければ、name は fullName で、file は空。
type EntryFunction struct {
	FullName string `json:"fullName"`
	Name     string `json:"name"`
	File     string `json:"file"`
	Line     int    `json:"line"`
}

func handleEntry(logger *slog.Logger, entries Entries) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		choice := usecase.EntryChoice{Method: query.Get("method"), Path: query.Get("path"), File: query.Get("file")}

		// 行が壊れていれば、どの入口にも合わないので、選んだ入口がないと答える（NAV-03）
		if line, err := strconv.Atoi(query.Get("line")); err == nil {
			choice.Line = line
		}

		view, err := entries.Entry(r.PathValue("id"), choice)
		if err != nil {
			failSaved(w, r, logger, err)

			return
		}

		writeJSON(w, r, logger, http.StatusOK, newEntryResponse(view))
	}
}

func newEntryResponse(view usecase.EntryView) EntryResponse {
	res := EntryResponse{
		Entries:  make([]EntryItem, 0, len(view.Entries)),
		Selected: view.Selected,
		Steps:    make([]EntryStepItem, 0, len(view.Steps)),
		Tests:    make([]EntryFunction, 0, len(view.Tests)),
		Unsure:   make([]EntryFunction, 0, len(view.Unsure)),
	}

	for _, entry := range view.Entries {
		var handler EntryFunction
		if entry.Handler != "" {
			handler = entryFunctionOf(entry.Handler, entry.HandlerFunction)
		}

		res.Entries = append(res.Entries, EntryItem{
			Method: entry.Method, Path: entry.Path, File: entry.File, Line: entry.Line,
			Handler: handler, Middleware: len(entry.Middleware),
		})
	}

	for _, step := range view.Steps {
		res.Steps = append(res.Steps, EntryStepItem{
			Number:   step.Number,
			Depth:    step.Depth,
			First:    step.First,
			Fn:       entryFunctionOf(step.EntryStep.Function, step.Function),
			Comment:  summaryOf(step.Function),
			CallFile: step.File,
			CallLine: step.Line,
		})
	}

	for _, fn := range view.Tests {
		res.Tests = append(res.Tests, entryFunctionOf(fn.FullName, fn))
	}

	for _, fn := range view.Unsure {
		res.Unsure = append(res.Unsure, entryFunctionOf(fn.FullName, fn))
	}

	return res
}

func entryFunctionOf(fullName string, fn domain.Function) EntryFunction {
	if fn.FullName == "" {
		return EntryFunction{FullName: fullName, Name: fullName}
	}

	return EntryFunction{FullName: fullName, Name: fn.ShortName(), File: fn.File, Line: fn.StartLine}
}

// summaryOf は、fn のコメントの 1 行目を返す。Go のコメントは関数の名前から書くので、行に並べたときに名前が重ならないよう除く。
func summaryOf(fn domain.Function) string {
	line, _, _ := strings.Cut(strings.TrimSpace(fn.Comment), "\n")

	rest, ok := strings.CutPrefix(line, fn.Name)
	if !ok || fn.Name == "" {
		return line
	}

	if after, isJapanese := strings.CutPrefix(strings.TrimLeft(rest, " "), "は"); isJapanese {
		return strings.TrimSpace(after)
	}

	return line
}
