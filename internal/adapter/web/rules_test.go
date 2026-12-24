package web

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"testing"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
	"github.com/yukihito-jokyu/atlas-tool/internal/usecase"
)

// RUL-01〜RUL-04。ルールを確かめた結果を、atlas.yml の中身と層とともに返す
func TestRulesAPI(t *testing.T) {
	t.Parallel()

	api := domain.Package{Path: "m/cmd/api", Dir: "cmd/api"}
	order := domain.Package{Path: "m/internal/order", Dir: "internal/order"}
	model := domain.Package{Path: "m/internal/model", Dir: "internal/model"}
	deny := domain.Rule{
		Name: "model はほかの internal を使わない",
		Kind: domain.RuleDeny,
		Deny: domain.Deny{
			From: domain.FolderPattern{Folder: "internal/model"},
			To:   domain.FolderPattern{Folder: "internal", Below: true},
		},
	}
	projects := &projectList{rules: map[string]usecase.Rules{"app": {
		Source: []byte("layers: []\n"),
		File:   domain.RuleFile{Layers: [][]string{{"cmd/api"}, {"internal/order", "internal/db"}}},
		Results: []domain.RuleResult{
			{
				Rule:    deny,
				Checked: 1,
				Matched: 1,
				Used:    []domain.Package{order},
				Violations: []domain.RuleViolation{
					{Package: model, Imported: order, File: "internal/model/m.go", Line: 4},
				},
			},
			{
				Rule: domain.Rule{Name: "テスト", Kind: domain.RuleHasTest}, Checked: 3,
				Violations: []domain.RuleViolation{{Package: api}},
			},
			{Rule: domain.Rule{Name: "層", Kind: domain.RuleLayerOrder}},
			{Rule: domain.Rule{Name: "テスト", Kind: domain.RuleHasTest}, Unchecked: true},
		},
	}}}
	base := startServerWith(t, slog.New(slog.DiscardHandler), projects)

	status, contentType, body := get(t, base+"/api/projects/app/rules")
	want := `{"state":"checked","unreadable":"","source":"layers: []\n",` +
		`"layers":[["cmd/api"],["internal/order","internal/db"]],` +
		`"results":[` +
		`{"name":"model はほかの internal を使わない","kind":"deny","from":"internal/model","to":"internal/*",` +
		`"unchecked":false,"checked":1,"matched":1,"used":["internal/order"],` +
		`"violations":[{"package":"m/internal/model",` +
		`"dir":"internal/model","imported":"internal/order","file":"internal/model/m.go","line":4}]},` +
		`{"name":"テスト","kind":"has-test","from":"","to":"","unchecked":false,"checked":3,"matched":0,"used":[],` +
		`"violations":[{"package":"m/cmd/api","dir":"cmd/api","imported":"","file":"","line":0}]},` +
		`{"name":"層","kind":"layer-order","from":"","to":"","unchecked":false,"checked":0,"matched":0,"used":[],` +
		`"violations":[]},` +
		`{"name":"テスト","kind":"has-test","from":"","to":"","unchecked":true,"checked":0,"matched":0,"used":[],` +
		`"violations":[]}` +
		`],"problems":[],"example":""}` + "\n"

	if status != http.StatusOK || contentType != "application/json" || body != want {
		t.Errorf("GET rules = %d %s\n%s\nwant 200 application/json\n%s", status, contentType, body, want)
	}
}

// RUL-08、RUL-07。書き方の誤りと、atlas.yml がないことと、読めないことは、確かめた結果と同じく 200 で返す。
// atlas.yml がないときは、作った例も返す
func TestRulesAPIWithoutRules(t *testing.T) {
	t.Parallel()

	projects := &projectList{rules: map[string]usecase.Rules{
		"invalid": {
			Source: []byte("rule:\n"),
			Problems: []domain.RuleProblem{
				{Line: 1, Reason: domain.RuleReasonUnknownKey, Key: "rule"},
				{Line: 1, Reason: domain.RuleReasonRules},
			},
		},
		"outside": {Unreadable: usecase.UnreadableOutside},
	}}
	base := startServerWith(t, slog.New(slog.DiscardHandler), projects)

	status, _, body := get(t, base+"/api/projects/invalid/rules")
	want := `{"state":"invalid","unreadable":"","source":"rule:\n","layers":[],"results":[],"problems":[` +
		`{"line":1,"reason":"unknown-key","key":"rule"},{"line":1,"reason":"rules","key":""}],"example":""}` + "\n"

	if status != http.StatusOK || body != want {
		t.Errorf("GET rules of invalid = %d %s, want 200 %s", status, body, want)
	}

	status, _, body = get(t, base+"/api/projects/missing/rules")
	want = `{"state":"missing","unreadable":"","source":"","layers":[],"results":[],"problems":[],` +
		`"example":"rules:\n  - name: どのパッケージにもテストを置く\n    kind: has-test\n"}` + "\n"

	if status != http.StatusOK || body != want {
		t.Errorf("GET rules of missing = %d %s, want 200 %s", status, body, want)
	}

	status, _, body = get(t, base+"/api/projects/outside/rules")
	want = `{"state":"unreadable","unreadable":"outside","source":"","layers":[],"results":[],"problems":[],` +
		`"example":""}` + "\n"

	if status != http.StatusOK || body != want {
		t.Errorf("GET rules of outside = %d %s, want 200 %s", status, body, want)
	}
}

func TestRulesAPIFailures(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		err    error
		status int
		body   string
	}{
		{"登録していない", usecase.ErrProjectNotFound, http.StatusNotFound, "404 page not found\n"},
		{"解析結果がない", usecase.ErrNotAnalyzed, http.StatusConflict, `{"problem":"notAnalyzed"}` + "\n"},
		{
			"読めない", errors.New("read atlas.yml: permission denied"), http.StatusInternalServerError,
			"Internal Server Error\n",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			projects := &projectList{rulesErr: fmt.Errorf("check rules of app: %w", tc.err)}
			base := startServerWith(t, slog.New(slog.DiscardHandler), projects)

			if status, _, body := get(t, base+"/api/projects/app/rules"); status != tc.status || body != tc.body {
				t.Errorf("GET rules = %d %q, want %d %q", status, body, tc.status, tc.body)
			}
		})
	}
}

func (p *projectList) Rules(_ context.Context, id string) (usecase.Rules, error) {
	if p.rulesErr != nil {
		return usecase.Rules{}, p.rulesErr
	}

	rules, ok := p.rules[id]
	if !ok {
		example := []byte("rules:\n  - name: どのパッケージにもテストを置く\n    kind: has-test\n")

		return usecase.Rules{Example: example}, fmt.Errorf("check rules of %s: %w", id, domain.ErrNoRuleFile)
	}

	return rules, nil
}
