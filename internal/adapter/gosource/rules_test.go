package gosource

import (
	"context"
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

	got, err := Load(context.Background(), dir, nil)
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

func ruleViolationCases(result domain.RuleResult) []ruleViolationCase {
	var found []ruleViolationCase
	for _, v := range result.Violations {
		found = append(found, ruleViolationCase{v.Package.Dir, v.Imported.Dir, v.File, v.Line})
	}

	return found
}
