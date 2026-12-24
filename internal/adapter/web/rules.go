package web

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
	"github.com/yukihito-jokyu/atlas-tool/internal/usecase"
)

// RulesResponse の State の値。
const (
	// rulesChecked は、atlas.yml を読み、ルールを確かめたこと。
	rulesChecked = "checked"
	// rulesInvalid は、atlas.yml の書き方が違うので、ルールを確かめなかったこと。
	rulesInvalid = "invalid"
	// rulesMissing は、リポジトリの一番上に atlas.yml がないこと。
	rulesMissing = "missing"
	// rulesUnreadable は、atlas.yml があるのに読めないこと。
	rulesUnreadable = "unreadable"
)

// Rules は、保存した解析結果が、atlas.yml のルールを守っているかを返す（RUL-01〜RUL-04、RUL-08）。
// 登録していなければ usecase.ErrProjectNotFound を、使える解析結果がなければ usecase.ErrNotAnalyzed を、
// atlas.yml がなければ、Example に例を入れて、domain.ErrNoRuleFile を返す。
type Rules interface {
	Rules(ctx context.Context, id string) (usecase.Rules, error)
}

// RulesResponse は、GET /api/projects/{id}/rules の応答（RUL-01〜RUL-04、RUL-08）。読むたびに atlas.yml を読み直す。
type RulesResponse struct {
	// State は、checked、invalid、missing、unreadable のどれか。
	State string `json:"state"`
	// Unreadable は、unreadable のときの読めない理由で、usecase.UnreadableReason の値。画面の文は、画面で決める。
	Unreadable string `json:"unreadable"`
	// Source は、atlas.yml の中身。missing と unreadable では空にする。
	Source string `json:"source"`
	// Layers は、上の層から順に並べた層。1 つの層は、atlas.yml に書いた順のフォルダ。checked のほかでは空にする。
	Layers [][]string `json:"layers"`
	// Results は、atlas.yml の rules の順に並べた、ルールごとの結果。checked のほかでは空にする。
	Results []RuleItem `json:"results"`
	// Problems は、invalid のときの書き方の誤りで、行の順に並べる。
	Problems []RuleProblemItem `json:"problems"`
	// Example は、missing のときに、解析結果のパッケージから作った atlas.yml の例（RUL-07）。ほかでは空にする。
	Example string `json:"example"`
}

// RuleItem は、ルール 1 つを確かめた結果。
type RuleItem struct {
	Name string `json:"name"`
	// Kind は、layer-order、deny、has-test のどれか。
	Kind string `json:"kind"`
	// From と To は、deny の A と B を、atlas.yml の書き方（internal/* など）で書いたもの。deny のほかでは空にする。
	From string `json:"from"`
	To   string `json:"to"`
	// Unchecked は、テストを解析しない設定なので、has-test のルールを確かめなかったこと。
	Unchecked bool `json:"unchecked"`
	// Checked は、確かめたものの数。import のルールでは、import をパッケージの組ごとに 1 つにして数え、has-test ではパッケージを数える。
	Checked int `json:"checked"`
	// Matched は、deny の A に当たる、読めたパッケージの数。deny のほかでは 0 にする。
	Matched int `json:"matched"`
	// Used は、deny の A に当たるパッケージが import したパッケージのフォルダ。フォルダの順に並べる。
	Used []string `json:"used"`
	// Violations は、import の違反ならファイルと行の順に、テストがない違反ならフォルダの順に並べる。
	Violations []RuleViolationItem `json:"violations"`
}

// RuleViolationItem は、ルールの違反 1 件。
type RuleViolationItem struct {
	// Package と Dir は、import を書いたパッケージか、テストのないパッケージの path とフォルダ。
	Package string `json:"package"`
	Dir     string `json:"dir"`
	// Imported は、import したパッケージのフォルダ。テストがない違反では空にする。
	Imported string `json:"imported"`
	// File と Line は、import を書いた行。テストがない違反では空と 0 にする。
	File string `json:"file"`
	Line int    `json:"line"`
}

// RuleProblemItem は、atlas.yml の書き方の誤り 1 つ。
type RuleProblemItem struct {
	// Line は、誤りのある行で、1 から数える。わからなければ 0 にする。
	Line int `json:"line"`
	// Reason は、domain.RuleReason の値。画面の文は、画面で決める。
	Reason string `json:"reason"`
	// Key は、unknown-key と duplicate-key のときの鍵。ほかでは空にする。
	Key string `json:"key"`
}

func handleRules(logger *slog.Logger, rules Rules) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		view, err := rules.Rules(r.Context(), r.PathValue("id"))

		switch {
		case errors.Is(err, domain.ErrNoRuleFile):
			writeJSON(w, r, logger, http.StatusOK, newRulesResponse(rulesMissing, view))
		case r.Context().Err() != nil:
			// 画面を離れて、要求をやめたとき。もう返す相手がいない
		case err != nil:
			failSaved(w, r, logger, err)
		case view.Unreadable != "":
			writeJSON(w, r, logger, http.StatusOK, newRulesResponse(rulesUnreadable, view))
		case len(view.Problems) > 0:
			writeJSON(w, r, logger, http.StatusOK, newRulesResponse(rulesInvalid, view))
		default:
			writeJSON(w, r, logger, http.StatusOK, newRulesResponse(rulesChecked, view))
		}
	}
}

func newRulesResponse(state string, view usecase.Rules) RulesResponse {
	res := RulesResponse{
		State:      state,
		Unreadable: string(view.Unreadable),
		Source:     string(view.Source),
		Layers:     make([][]string, 0, len(view.File.Layers)),
		Results:    make([]RuleItem, 0, len(view.Results)),
		Problems:   make([]RuleProblemItem, 0, len(view.Problems)),
		Example:    string(view.Example),
	}

	for _, layer := range view.File.Layers {
		res.Layers = append(res.Layers, append([]string{}, layer...))
	}

	for _, result := range view.Results {
		res.Results = append(res.Results, newRuleItem(result))
	}

	for _, p := range view.Problems {
		res.Problems = append(res.Problems, RuleProblemItem{Line: p.Line, Reason: string(p.Reason), Key: p.Key})
	}

	return res
}

func newRuleItem(result domain.RuleResult) RuleItem {
	item := RuleItem{
		Name:       result.Rule.Name,
		Kind:       string(result.Rule.Kind),
		Unchecked:  result.Unchecked,
		Checked:    result.Checked,
		Matched:    result.Matched,
		Used:       make([]string, 0, len(result.Used)),
		Violations: make([]RuleViolationItem, 0, len(result.Violations)),
	}

	if result.Rule.Kind == domain.RuleDeny {
		item.From, item.To = folderPattern(result.Rule.Deny.From), folderPattern(result.Rule.Deny.To)
	}

	for _, pkg := range result.Used {
		item.Used = append(item.Used, pkg.Dir)
	}

	for _, v := range result.Violations {
		item.Violations = append(item.Violations, RuleViolationItem{
			Package: v.Package.Path, Dir: v.Package.Dir, Imported: v.Imported.Dir, File: v.File, Line: v.Line,
		})
	}

	return item
}

// folderPattern は、deny のフォルダを、atlas.yml に書いたとおりの形に戻す。
func folderPattern(p domain.FolderPattern) string {
	if p.Below {
		return p.Folder + "/*"
	}

	return p.Folder
}
