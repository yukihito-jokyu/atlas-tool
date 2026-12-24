package domain

import (
	"reflect"
	"testing"
)

func TestCheckRulesLayerOrder(t *testing.T) {
	t.Parallel()

	rule := Rule{Name: "下の層から上の層を使わない", Kind: RuleLayerOrder}

	got := CheckRules(ruleRepository(), RuleFile{Layers: ruleLayers(), Rules: []Rule{rule}})

	// 上の層への import だけを、行ごとに違反にする。層を飛ばして下を使う app → model、同じ層の api → web、
	// layers に書いていない web/x と tools、テストのファイルの import は違反にしない。
	// 確かめるのは、layers に書いたフォルダどうしの、app → api、app → model、api → web、api → core、
	// core → api、core → web の 6 組。
	want := []RuleResult{{
		Rule:    rule,
		Checked: 6,
		Violations: []RuleViolation{
			importViolation("core", "web", "core/core.go", 4),
			importViolation("core", "api", "core/core.go", 5),
			importViolation("core", "api", "core/more.go", 7),
		},
	}}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("CheckRules() = %+v, want %+v", got, want)
	}
}

func TestCheckRulesLayerOrderKeepsWhatIsObeyed(t *testing.T) {
	t.Parallel()

	rule := Rule{Name: "下の層から上の層を使わない", Kind: RuleLayerOrder}

	// core を api と同じ層に入れると、core → api も core → web も同じ層の中の import になる。
	layers := [][]string{{"app"}, {"api", "web", "core"}, {"model"}}

	got := CheckRules(ruleRepository(), RuleFile{Layers: layers, Rules: []Rule{rule}})
	if want := []RuleResult{{Rule: rule, Checked: 6}}; !reflect.DeepEqual(got, want) {
		t.Errorf("CheckRules() = %+v, want %+v", got, want)
	}
}

func TestCheckRulesDeny(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		deny Deny
		// matched は、A に当たるパッケージの数。used は、A に当たるパッケージが import したパッケージのフォルダ。
		matched int
		used    []string
		want    []RuleViolation
	}{
		{
			"A が B を import した行",
			Deny{From: FolderPattern{Folder: "core"}, To: FolderPattern{Folder: "api"}},
			1,
			[]string{"api", "web"},
			[]RuleViolation{
				importViolation("core", "api", "core/core.go", 5),
				importViolation("core", "api", "core/more.go", 7),
			},
		},
		{
			"守れている",
			Deny{From: FolderPattern{Folder: "app"}, To: FolderPattern{Folder: "core"}},
			1,
			[]string{"api", "model"},
			nil,
		},
		{
			"/* のないフォルダは、その下のフォルダに当たらない",
			Deny{From: FolderPattern{Folder: "api"}, To: FolderPattern{Folder: "web"}},
			1,
			[]string{"core", "web"},
			[]RuleViolation{importViolation("api", "web", "api/api.go", 3)},
		},
		{
			"/* は、その下のフォルダに当たる",
			Deny{From: FolderPattern{Folder: "web", Below: true}, To: FolderPattern{Folder: "app"}},
			1,
			[]string{"app"},
			[]RuleViolation{importViolation("web/x", "app", "web/x/x.go", 3)},
		},
		{
			"/* は、そのフォルダには当たらない",
			Deny{From: FolderPattern{Folder: "core"}, To: FolderPattern{Folder: "web", Below: true}},
			1,
			[]string{"api", "web"},
			nil,
		},
		{
			"テストのファイルの import は調べない",
			Deny{From: FolderPattern{Folder: "model"}, To: FolderPattern{Folder: "core"}},
			1,
			nil,
			nil,
		},
		{
			"A に当たるパッケージがない",
			Deny{From: FolderPattern{Folder: "models"}, To: FolderPattern{Folder: "core"}},
			0,
			nil,
			nil,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rule := Rule{Name: tc.name, Kind: RuleDeny, Deny: tc.deny}

			var used []Package
			for _, dir := range tc.used {
				used = append(used, Package{Path: "m/" + dir, Dir: dir})
			}

			got := CheckRules(ruleRepository(), RuleFile{Rules: []Rule{rule}})
			want := []RuleResult{{Rule: rule, Checked: len(used), Matched: tc.matched, Used: used, Violations: tc.want}}

			if !reflect.DeepEqual(got, want) {
				t.Errorf("CheckRules() = %+v, want %+v", got, want)
			}
		})
	}
}

// テストのファイルの import は調べないので、外部テストパッケージが確かめる相手を import しても、
// そのフォルダが自分の下のフォルダを使う違反にならない。
func TestCheckRulesDenyIgnoresExternalTestsImportingTheirPackage(t *testing.T) {
	t.Parallel()

	a := &Analysis{
		Packages: []Package{{Path: "m/in/model", Dir: "in/model"}},
		Files: []File{
			{Path: "in/model/model.go", Package: "m/in/model"},
			{Path: "in/model/model_test.go", Package: "m/in/model"},
		},
		Imports: []Import{{File: "in/model/model_test.go", Package: "m/in/model", Line: 3}},
	}
	rule := Rule{
		Name: "model はほかの in を使わない",
		Kind: RuleDeny,
		Deny: Deny{From: FolderPattern{Folder: "in/model"}, To: FolderPattern{Folder: "in", Below: true}},
	}

	got := CheckRules(a, RuleFile{Rules: []Rule{rule}})
	if want := []RuleResult{{Rule: rule, Matched: 1}}; !reflect.DeepEqual(got, want) {
		t.Errorf("CheckRules() = %+v, want %+v", got, want)
	}
}

// 読めなかったパッケージは Packages にないが、読めたパッケージからの import は、Unreadable の File のフォルダで調べる。
// File がなければ、読めたパッケージの Path と Dir の対応から、フォルダを決める。
func TestCheckRulesChecksImportsOfUnreadablePackages(t *testing.T) {
	t.Parallel()

	a := &Analysis{
		Packages: []Package{{Path: "m/api", Dir: "api"}},
		Files:    []File{{Path: "api/api.go", Package: "m/api"}},
		Imports: []Import{
			{File: "api/api.go", Package: "m/core", Line: 3},
			{File: "api/api.go", Package: "m/app", Line: 4},
		},
		Unreadable: []Unreadable{
			{Package: "m/core", Reason: ReasonSyntax, File: "core/core.go", Line: 2},
			{Package: "m/app", Reason: ReasonSyntax},
		},
	}
	layer := Rule{Name: "下の層から上の層を使わない", Kind: RuleLayerOrder}
	deny := Rule{
		Name: "api は core を使わない",
		Kind: RuleDeny,
		Deny: Deny{From: FolderPattern{Folder: "api"}, To: FolderPattern{Folder: "core"}},
	}

	got := CheckRules(a, RuleFile{Layers: ruleLayers(), Rules: []Rule{layer, deny}})

	want := []RuleResult{
		{Rule: layer, Checked: 2, Violations: []RuleViolation{importViolation("api", "app", "api/api.go", 4)}},
		{
			Rule:       deny,
			Checked:    2,
			Matched:    1,
			Used:       []Package{{Path: "m/app", Dir: "app"}, {Path: "m/core", Dir: "core"}},
			Violations: []RuleViolation{importViolation("api", "core", "api/api.go", 3)},
		},
	}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("CheckRules() = %+v, want %+v", got, want)
	}
}

// 誤りの場所がわからない読めなかったパッケージのフォルダは、Path が最も長く合う読めたパッケージから決める。
// lib/x と api/h はどちらもモジュールの最後の名前と同じフォルダにあるが、lib/db は lib/x の隣にある。
func TestCheckRulesPlacesUnreadablePackagesBesideTheClosestPackage(t *testing.T) {
	t.Parallel()

	a := &Analysis{
		Packages: []Package{
			{Path: "example.com/api/h", Dir: "services/api/h"},
			{Path: "example.com/lib/x", Dir: "pkg/lib/x"},
		},
		Files:      []File{{Path: "services/api/h/h.go", Package: "example.com/api/h"}},
		Imports:    []Import{{File: "services/api/h/h.go", Package: "example.com/lib/db", Line: 3}},
		Unreadable: []Unreadable{{Package: "example.com/lib/db", Reason: ReasonSyntax}},
	}
	rule := Rule{
		Name: "h は db を使わない",
		Kind: RuleDeny,
		Deny: Deny{From: FolderPattern{Folder: "services/api/h"}, To: FolderPattern{Folder: "pkg/lib/db"}},
	}

	got := CheckRules(a, RuleFile{Rules: []Rule{rule}})

	db := Package{Path: "example.com/lib/db", Dir: "pkg/lib/db"}
	want := []RuleResult{{Rule: rule, Checked: 1, Matched: 1, Used: []Package{db}, Violations: []RuleViolation{{
		Package:  Package{Path: "example.com/api/h", Dir: "services/api/h"},
		Imported: db,
		File:     "services/api/h/h.go",
		Line:     3,
	}}}}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("CheckRules() = %+v, want %+v", got, want)
	}
}

func TestCheckRulesHasTest(t *testing.T) {
	t.Parallel()

	rule := Rule{Name: "どのパッケージにもテストを置く", Kind: RuleHasTest}

	// model_test.go は、model の関数を 1 つも呼ばないが、テストのファイルなので model は違反にしない。
	got := CheckRules(ruleRepository(), RuleFile{Rules: []Rule{rule}})

	want := []RuleResult{{
		Rule:    rule,
		Checked: 7,
		Violations: []RuleViolation{
			untested("app"), untested("tools"), untested("web"), untested("web/x"),
		},
	}}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("CheckRules() = %+v, want %+v", got, want)
	}
}

// テストだけが読めなかったパッケージには、テストのファイルがある。
func TestCheckRulesHasTestCountsUnreadableTests(t *testing.T) {
	t.Parallel()

	a := ruleRepository()
	a.Unreadable = []Unreadable{{Package: "m/web", Test: true, Reason: ReasonType, File: "web/web_test.go", Line: 5}}
	rule := Rule{Name: "どのパッケージにもテストを置く", Kind: RuleHasTest}

	got := CheckRules(a, RuleFile{Rules: []Rule{rule}})

	want := []RuleResult{{
		Rule:       rule,
		Checked:    7,
		Violations: []RuleViolation{untested("app"), untested("tools"), untested("web/x")},
	}}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("CheckRules() = %+v, want %+v", got, want)
	}
}

// ビルドの条件で外れたテストのファイルも、ディスクにあるテストのファイルなので、違反にしない。
func TestCheckRulesHasTestCountsExcludedTests(t *testing.T) {
	t.Parallel()

	a := ruleRepository()
	a.ExcludedTests = []File{{Path: "web/web_integration_test.go", Package: "m/web"}}
	rule := Rule{Name: "どのパッケージにもテストを置く", Kind: RuleHasTest}

	got := CheckRules(a, RuleFile{Rules: []Rule{rule}})

	want := []RuleResult{{
		Rule:       rule,
		Checked:    7,
		Violations: []RuleViolation{untested("app"), untested("tools"), untested("web/x")},
	}}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("CheckRules() = %+v, want %+v", got, want)
	}
}

// テストを解析しなかった結果では、どのパッケージにもテストのファイルがないように見えるので、確かめない。
func TestCheckRulesDoesNotCheckHasTestWithoutTests(t *testing.T) {
	t.Parallel()

	a := ruleRepository()
	a.Condition.SkipTests = true
	hasTest := Rule{Name: "どのパッケージにもテストを置く", Kind: RuleHasTest}
	deny := Rule{
		Name: "core は api を使わない",
		Kind: RuleDeny,
		Deny: Deny{From: FolderPattern{Folder: "core"}, To: FolderPattern{Folder: "api"}},
	}

	got := CheckRules(a, RuleFile{Rules: []Rule{hasTest, deny}})

	want := []RuleResult{
		{Rule: hasTest, Unchecked: true},
		{
			Rule:    deny,
			Checked: 2,
			Matched: 1,
			Used:    []Package{{Path: "m/api", Dir: "api"}, {Path: "m/web", Dir: "web"}},
			Violations: []RuleViolation{
				importViolation("core", "api", "core/core.go", 5),
				importViolation("core", "api", "core/more.go", 7),
			},
		},
	}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("CheckRules() = %+v, want %+v", got, want)
	}
}

// 読めなかったパッケージは import がわからないので、deny の A に当たるパッケージに数えない。
func TestCheckRulesDenyDoesNotMatchUnreadablePackages(t *testing.T) {
	t.Parallel()

	a := &Analysis{
		Packages:   []Package{{Path: "m/api", Dir: "api"}},
		Files:      []File{{Path: "api/api.go", Package: "m/api"}},
		Unreadable: []Unreadable{{Package: "m/core", Reason: ReasonSyntax, File: "core/core.go", Line: 2}},
	}
	rule := Rule{
		Name: "core は api を使わない",
		Kind: RuleDeny,
		Deny: Deny{From: FolderPattern{Folder: "core"}, To: FolderPattern{Folder: "api"}},
	}

	got := CheckRules(a, RuleFile{Rules: []Rule{rule}})
	if want := []RuleResult{{Rule: rule}}; !reflect.DeepEqual(got, want) {
		t.Errorf("CheckRules() = %+v, want %+v", got, want)
	}
}

// ruleRepository は、上から app、[api, web]、core、model の層に並べた、小さなリポジトリの解析結果を返す。
// web/x と tools は layers に書いていないフォルダ。
func ruleRepository() *Analysis {
	return &Analysis{
		Packages: []Package{
			{Path: "m/app", Dir: "app"},
			{Path: "m/api", Dir: "api"},
			{Path: "m/web", Dir: "web"},
			{Path: "m/web/x", Dir: "web/x"},
			{Path: "m/core", Dir: "core"},
			{Path: "m/model", Dir: "model"},
			{Path: "m/tools", Dir: "tools"},
		},
		Files: []File{
			{Path: "app/main.go", Package: "m/app"},
			{Path: "api/api.go", Package: "m/api"},
			{Path: "api/api_test.go", Package: "m/api"},
			{Path: "web/web.go", Package: "m/web"},
			{Path: "web/x/x.go", Package: "m/web/x"},
			{Path: "core/core.go", Package: "m/core"},
			{Path: "core/more.go", Package: "m/core"},
			{Path: "core/core_test.go", Package: "m/core"},
			{Path: "model/model.go", Package: "m/model"},
			{Path: "model/model_test.go", Package: "m/model"},
			{Path: "tools/tools.go", Package: "m/tools"},
		},
		Imports: []Import{
			{File: "app/main.go", Package: "m/api", Line: 3},
			{File: "app/main.go", Package: "m/model", Line: 4},
			{File: "api/api.go", Package: "m/web", Line: 3},
			{File: "api/api.go", Package: "m/core", Line: 4},
			{File: "api/api_test.go", Package: "m/api", Line: 3},
			{File: "web/web.go", Package: "m/web/x", Line: 3},
			{File: "web/x/x.go", Package: "m/app", Line: 3},
			{File: "core/more.go", Package: "m/api", Line: 7},
			{File: "core/core.go", Package: "net/http", Line: 3},
			{File: "core/core.go", Package: "m/api", Line: 5},
			{File: "core/core.go", Package: "m/web", Line: 4},
			{File: "core/core_test.go", Package: "m/app", Line: 3},
			{File: "model/model_test.go", Package: "m/core", Line: 3},
			{File: "model/model_test.go", Package: "m/model", Line: 4},
			{File: "tools/tools.go", Package: "m/app", Line: 3},
		},
	}
}

func ruleLayers() [][]string {
	return [][]string{{"app"}, {"api", "web"}, {"core"}, {"model"}}
}

func importViolation(from, to, file string, line int) RuleViolation {
	return RuleViolation{
		Package:  Package{Path: "m/" + from, Dir: from},
		Imported: Package{Path: "m/" + to, Dir: to},
		File:     file,
		Line:     line,
	}
}

func untested(dir string) RuleViolation {
	return RuleViolation{Package: Package{Path: "m/" + dir, Dir: dir}}
}
