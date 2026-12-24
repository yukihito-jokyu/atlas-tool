package gosource

import (
	"testing"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// RUL-02。読めなかった db と order は解析の結果にないが、handler からの import は違反にする。
// order は //line で誤りの場所がファイルを指さないので、読めなかったパッケージの File が空になる。
func TestLoadRulesCheckImportsOfUnreadablePackages(t *testing.T) {
	t.Parallel()

	dir := writeModule(t, map[string]string{
		"go.mod": goMod,
		"internal/handler/h.go": "package handler\n\nimport (\n" +
			"\t_ \"example.com/app/internal/db\"\n\t_ \"example.com/app/internal/order\"\n)\n",
		"internal/handler/h_test.go":   "package handler\n",
		"internal/db/db.go":            "package db\n\nfunc F( {\n",
		"internal/db/db_test.go":       "package db\n",
		"internal/order/order.go":      "package order\n\n//line gen.y:10\nfunc F( {\n",
		"internal/order/order_test.go": "package order\n",
	})

	got, err := Load(t.Context(), dir, nil)
	if err != nil {
		t.Fatal(err)
	}

	layer := domain.Rule{Name: "下の層から上の層を使わない", Kind: domain.RuleLayerOrder}
	deny := domain.Rule{
		Name: "handler は db を直接使わない",
		Kind: domain.RuleDeny,
		Deny: domain.Deny{
			From: domain.FolderPattern{Folder: "internal/handler"},
			To:   domain.FolderPattern{Folder: "internal/db"},
		},
	}
	results := domain.CheckRules(got, domain.RuleFile{
		Layers: [][]string{{"internal/db", "internal/order"}, {"internal/handler"}},
		Rules:  []domain.Rule{layer, deny},
	})

	want := [][]ruleViolationCase{
		{
			{"internal/handler", "internal/db", "internal/handler/h.go", 4},
			{"internal/handler", "internal/order", "internal/handler/h.go", 5},
		},
		{{"internal/handler", "internal/db", "internal/handler/h.go", 4}},
	}

	if len(results) != len(want) {
		t.Fatalf("rules: got %d, want %d", len(results), len(want))
	}

	for i, result := range results {
		assertSame(t, "violations of "+result.Rule.Name, ruleViolationCases(result), want[i])
	}
}

// RUL-02。解析しないフォルダのパッケージへの import は、読めても読めなくても調べない。外の db への import は調べる。
// gen は //line で誤りの場所がファイルを指さないので、読めなかったパッケージの File が空になる。
func TestLoadRulesSkipImportsOfSkippedFolders(t *testing.T) {
	t.Parallel()

	dir := writeModule(t, map[string]string{
		"go.mod": goMod,
		"internal/handler/h.go": "package handler\n\nimport (\n" +
			"\t_ \"example.com/app/internal/db\"\n\t_ \"example.com/app/internal/legacy/ok\"\n" +
			"\t_ \"example.com/app/internal/legacy/bad\"\n\t_ \"example.com/app/internal/legacy/gen\"\n)\n",
		"internal/handler/h_test.go": "package handler\n",
		"internal/db/db.go":          "package db\n\nfunc F( {\n",
		"internal/legacy/ok/ok.go":   "package ok\n",
		"internal/legacy/bad/bad.go": "package bad\n\nvar X int = \"s\"\n",
		"internal/legacy/gen/gen.go": "package gen\n\n//line gen.y:10\nfunc F( {\n",
	})

	got, err := Load(t.Context(), dir, []string{"internal/legacy"})
	if err != nil {
		t.Fatal(err)
	}

	layer := domain.Rule{Name: "下の層から上の層を使わない", Kind: domain.RuleLayerOrder}
	deny := domain.Rule{
		Name: "handler は internal の下を直接使わない",
		Kind: domain.RuleDeny,
		Deny: domain.Deny{
			From: domain.FolderPattern{Folder: "internal/handler"},
			To:   domain.FolderPattern{Folder: "internal", Below: true},
		},
	}
	results := domain.CheckRules(got, domain.RuleFile{
		Layers: [][]string{
			{"internal/db", "internal/legacy/ok", "internal/legacy/bad", "internal/legacy/gen"},
			{"internal/handler"},
		},
		Rules: []domain.Rule{layer, deny},
	})

	want := []ruleViolationCase{{"internal/handler", "internal/db", "internal/handler/h.go", 4}}

	if len(results) != 2 {
		t.Fatalf("rules: got %d, want 2", len(results))
	}

	for _, result := range results {
		assertSame(t, "violations of "+result.Rule.Name, ruleViolationCases(result), want)
	}
}

// RUL-02。ビルドの条件で外れたテストのファイルも、ディスクにあるので、そのパッケージにはテストがあるとする。
// plan9 は、この端末でも CI でも外れる。
func TestLoadRulesCountTestsExcludedByBuildConstraints(t *testing.T) {
	t.Parallel()

	dir := writeModule(t, map[string]string{
		"go.mod":            goMod,
		"a/a.go":            "package a\n",
		"a/a_test.go":       "//go:build integration\n\npackage a\n",
		"b/b.go":            "package b\n",
		"b/b_plan9_test.go": "package b\n",
		"c/c.go":            "package c\n",
	})

	got, err := Load(t.Context(), dir, nil)
	if err != nil {
		t.Fatal(err)
	}

	results := domain.CheckRules(got, domain.RuleFile{
		Rules: []domain.Rule{{Name: "どのパッケージにもテストを置く", Kind: domain.RuleHasTest}},
	})

	assertSame(t, "violations", ruleViolationCases(results[0]), []ruleViolationCase{{Dir: "c"}})

	// テストを読まないときは、どのテストのファイルもビルドの条件で外して読むが、外れたテストのファイルとしない。
	skipped, err := LoadWithProgress(t.Context(), dir, domain.Scope{SkipTests: true}, func(domain.Progress) {})
	if err != nil {
		t.Fatal(err)
	}

	if skipped.ExcludedTests != nil {
		t.Errorf("ExcludedTests without tests = %+v, want none", skipped.ExcludedTests)
	}
}

func ruleViolationCases(result domain.RuleResult) []ruleViolationCase {
	var found []ruleViolationCase
	for _, v := range result.Violations {
		found = append(found, ruleViolationCase{v.Package.Dir, v.Imported.Dir, v.File, v.Line})
	}

	return found
}
