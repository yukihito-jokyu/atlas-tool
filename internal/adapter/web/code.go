package web

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
	"github.com/yukihito-jokyu/atlas-tool/internal/usecase"
)

// CodeResponse は、GET /api/projects/{id}/code?file=<path> の応答（MAP-11、MAP-12）。
type CodeResponse struct {
	// Lines は、行ごとに、同じ種類が続く部分を並べたもの。
	Lines [][]CodeToken `json:"lines"`
	// Functions は、ファイルに書いた、本体のある関数とメソッド。
	Functions []CodeFunction `json:"functions"`
	// Types は、ファイルに書いた、パッケージの直下の型の数。
	Types int `json:"types"`
	// Changed は、ファイルを解析の後に書き換えたこと。行が、Functions の行とずれていることがある。
	Changed bool `json:"changed"`
	// Definitions は、Lines の名前が指す定義。同じ定義は 1 件だけにする。
	Definitions []CodeDefinition `json:"definitions"`
	// Uses は、ファイルで宣言した名前を使っているファイルの数と、使われていない関数を、行と名前の順に並べたもの（HOT-08）。
	Uses []CodeUse `json:"uses"`
}

// CodeUse は、ファイルで宣言した名前に添える印。
type CodeUse struct {
	Name string `json:"name"`
	Line int    `json:"line"`
	// Users は、名前を書いた、テスト以外の別のファイルの数。
	Users int `json:"users"`
	// Unused は、関数かメソッドが、テストも含めてどこからも使われていないこと。Users は 0 になる。
	Unused bool `json:"unused"`
	// Function は、Unused のときの、関数とメソッドの FullName。ほかは空にする。
	Function string `json:"function"`
}

// CodeToken は、1 行の中の、同じ種類が続く部分。
type CodeToken struct {
	Text string `json:"text"`
	// Kind は、comment か string。色を付けない部分は空にする。
	Kind string `json:"kind"`
	// Definition は、Text がリポジトリの中で定義した関数、メソッド、型の名前のときの、Definitions の番号（MAP-11）。
	// 同じ定義を指す名前は多いので、応答が大きくならないよう、定義を字句ごとに書かない。
	Definition *int `json:"definition,omitempty"`
}

// CodeDefinition は、名前の定義の場所。
type CodeDefinition struct {
	File string `json:"file"`
	// Line は、関数とメソッドでは始まる行、型と interface のメソッドでは名前の行。
	Line int `json:"line"`
	// Function は、関数とメソッドの FullName。型と interface のメソッドでは空にする。
	Function string `json:"function"`
}

// CodeFunction は、ファイルに書いた関数と、その行の範囲。
type CodeFunction struct {
	FullName  string `json:"fullName"`
	StartLine int    `json:"startLine"`
	EndLine   int    `json:"endLine"`
}

// CodeProblem は、GET /api/projects/{id}/code で、ファイルを読めないときの、422 の応答。
type CodeProblem struct {
	// Problem は、notInAnalysis、unreadable、tooLarge のどれか。
	Problem string `json:"problem"`
}

var codeProblems = []struct {
	err     error
	problem string
}{
	{usecase.ErrCodeNotAnalyzed, "notInAnalysis"},
	{usecase.ErrCodeUnreadable, "unreadable"},
	{usecase.ErrCodeTooLarge, "tooLarge"},
}

func handleCode(logger *slog.Logger, projects Projects) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		code, err := projects.Code(r.Context(), r.PathValue("id"), r.URL.Query().Get("file"))
		if problem := codeProblem(err); problem != "" {
			// 消えたのか、リポジトリの外を指すリンクなのかを調べられるよう、記録に出す
			logger.WarnContext(r.Context(), "code not shown", "path", r.URL.Path, "error", err)
			writeJSON(w, r, logger, http.StatusUnprocessableEntity, CodeProblem{Problem: problem})

			return
		}

		if err != nil {
			failSaved(w, r, logger, err)

			return
		}

		writeJSON(w, r, logger, http.StatusOK, newCodeResponse(code))
	}
}

func codeProblem(err error) string {
	for _, p := range codeProblems {
		if errors.Is(err, p.err) {
			return p.problem
		}
	}

	return ""
}

func newCodeResponse(code usecase.Code) CodeResponse {
	res := CodeResponse{
		Lines:       make([][]CodeToken, 0, len(code.Lines)),
		Functions:   make([]CodeFunction, 0, len(code.Functions)),
		Types:       len(code.Types),
		Changed:     code.Changed,
		Definitions: []CodeDefinition{},
		Uses:        make([]CodeUse, 0, len(code.Uses)),
	}
	numbers := map[*domain.Definition]int{}

	for _, line := range code.Lines {
		tokens := make([]CodeToken, 0, len(line))
		for _, t := range line {
			token := CodeToken{Text: t.Text, Kind: string(t.Kind)}
			if d := t.Definition; d != nil {
				n, ok := numbers[d]
				if !ok {
					n = len(res.Definitions)
					numbers[d] = n
					res.Definitions = append(
						res.Definitions,
						CodeDefinition{File: d.File, Line: d.Line, Function: d.Function},
					)
				}

				token.Definition = &n
			}

			tokens = append(tokens, token)
		}

		res.Lines = append(res.Lines, tokens)
	}

	for _, fn := range code.Functions {
		res.Functions = append(res.Functions, CodeFunction{
			FullName: fn.FullName, StartLine: fn.StartLine, EndLine: fn.EndLine,
		})
	}

	for _, use := range code.Uses {
		res.Uses = append(res.Uses, CodeUse{
			Name: use.Name, Line: use.Line, Users: use.Users, Unused: use.Unused, Function: use.Function,
		})
	}

	return res
}
