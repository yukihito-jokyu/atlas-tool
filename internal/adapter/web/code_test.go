package web

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
	"github.com/yukihito-jokyu/atlas-tool/internal/usecase"
)

// MAP-11、MAP-12
func TestCodeAPI(t *testing.T) {
	t.Parallel()

	b := &domain.Definition{Name: "B", File: "b/b.go", Line: 4, Function: "m/b.B"}
	typ := &domain.Definition{Name: "T", File: "a/a.go", Line: 1}
	code := usecase.Code{
		Lines: [][]domain.Token{
			{{Text: "package a"}},
			{},
			{{Text: "x := "}, {Text: `"s"`, Kind: domain.TokenString}},
			{
				{Text: "B", Definition: b},
				{Text: "("},
				{Text: "T", Definition: typ},
				{Text: "{}, "},
				{Text: "B", Definition: b},
			},
		},
		Functions: []domain.Function{{FullName: "m/a.A", Name: "A", File: "a/a.go", StartLine: 3, EndLine: 5}},
		Types:     []domain.Type{{Name: "T", File: "a/a.go", Line: 1}, {Name: "U", File: "a/a.go", Line: 2}},
		Uses: []domain.NameUse{
			{Name: "T", Line: 1, Users: 4},
			{Name: "A", Line: 3, Unused: true, Function: "m/a.A"},
		},
		Changed: true,
	}
	list := &projectList{code: map[string]usecase.Code{"app a/a.go": code}}
	base := startServerWith(t, slog.New(slog.DiscardHandler), list)

	status, contentType, body := get(t, base+"/api/projects/app/code?file="+url.QueryEscape("a/a.go"))
	if status != http.StatusOK || contentType != "application/json" {
		t.Errorf("GET code = %d %s, want 200 application/json", status, contentType)
	}

	want := `{"lines":[[{"text":"package a","kind":""}],[],` +
		`[{"text":"x := ","kind":""},{"text":"\"s\"","kind":"string"}],` +
		`[{"text":"B","kind":"","definition":0},{"text":"(","kind":""},{"text":"T","kind":"","definition":1},` +
		`{"text":"{}, ","kind":""},{"text":"B","kind":"","definition":0}]],` +
		`"functions":[{"fullName":"m/a.A","startLine":3,"endLine":5}],"types":2,"changed":true,` +
		`"definitions":[{"file":"b/b.go","line":4,"function":"m/b.B"},{"file":"a/a.go","line":1,"function":""}],` +
		`"uses":[{"name":"T","line":1,"users":4,"unused":false,"function":""},` +
		`{"name":"A","line":3,"users":0,"unused":true,"function":"m/a.A"}]}` + "\n"
	if body != want {
		t.Errorf("GET code body = %s, want %s", body, want)
	}

	status, _, body = get(t, base+"/api/projects/app/code?file=empty.go")

	empty := `{"lines":[],"functions":[],"types":0,"changed":false,"definitions":[],"uses":[]}` + "\n"
	if status != http.StatusOK || body != empty {
		t.Errorf("GET code of an empty file = %d %s, want 200 %s", status, body, empty)
	}
}

// 読めない理由は名前で返す。登録していなければ 404、使える解析結果がなければ 409 にする
func TestCodeAPIProblems(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer

	base := startServerWith(t, slog.New(slog.NewTextHandler(&logs, nil)), &projectList{codeErrs: map[string]error{
		"app gone.go":   fmt.Errorf("read code of gone.go in app: %w", usecase.ErrCodeUnreadable),
		"app big.go":    usecase.ErrCodeTooLarge,
		"app ../x.go":   usecase.ErrCodeNotAnalyzed,
		"draft a.go":    fmt.Errorf("read code of draft: %w", usecase.ErrNotAnalyzed),
		"unknown a.go":  fmt.Errorf("read code of unknown: %w", usecase.ErrProjectNotFound),
		"app broken.go": errors.New("read code of broken.go in app: disk"),
	}})

	tests := []struct {
		project, file string
		status        int
		body          string
	}{
		{"app", "gone.go", http.StatusUnprocessableEntity, `{"problem":"unreadable"}` + "\n"},
		{"app", "big.go", http.StatusUnprocessableEntity, `{"problem":"tooLarge"}` + "\n"},
		{"app", "../x.go", http.StatusUnprocessableEntity, `{"problem":"notInAnalysis"}` + "\n"},
		{"draft", "a.go", http.StatusConflict, `{"problem":"notAnalyzed"}` + "\n"},
		{"unknown", "a.go", http.StatusNotFound, "404 page not found\n"},
		{"app", "broken.go", http.StatusInternalServerError, "Internal Server Error\n"},
	}
	for _, tt := range tests {
		status, _, body := get(t, base+"/api/projects/"+tt.project+"/code?file="+url.QueryEscape(tt.file))
		if status != tt.status || body != tt.body {
			t.Errorf("GET code of %s %s = %d %q, want %d %q", tt.project, tt.file, status, body, tt.status, tt.body)
		}
	}

	// 読めない理由は、調べられるよう記録に出す。500 の理由は、応答に入れず記録にだけ出す
	for _, want := range []string{"gone.go", "disk"} {
		if !strings.Contains(logs.String(), want) {
			t.Errorf("logs = %s, want %q", logs.String(), want)
		}
	}
}

func (p *projectList) Code(_ context.Context, id, path string) (usecase.Code, error) {
	if err, ok := p.codeErrs[id+" "+path]; ok {
		return usecase.Code{}, err
	}

	return p.code[id+" "+path], nil
}
