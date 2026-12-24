package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/yukihito-jokyu/atlas-tool/internal/adapter/atlasyml"
	"github.com/yukihito-jokyu/atlas-tool/internal/adapter/web"
	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
	"github.com/yukihito-jokyu/atlas-tool/internal/usecase"
)

// RUL-01〜RUL-04、RUL-08。testdata/sample の写しを解析すると、画面案と同じく、4 件中 3 件を守れていて、
// テストがないのは cmd/api、internal/handler、internal/model になる。atlas.yml は読むたびに読み直す。
func TestRunChecksTheRulesOfTheSample(t *testing.T) {
	t.Parallel()

	repo := filepath.Join(t.TempDir(), "shop-api")
	if err := os.CopyFS(repo, os.DirFS("../../testdata/sample")); err != nil {
		t.Fatal(err)
	}

	runGit(t, repo, "init", "-q", "-b", "main")
	runGit(t, repo, "add", ".")
	runGit(t, repo, "commit", "-q", "-m", "first")

	site, _ := startRunIn(t, t.TempDir(), anyLoopbackPort, nil)
	analyzeProject(t, site, repo)

	got := readRules(t, site)
	if got.State != "checked" || got.Source != readFile(t, filepath.Join(repo, "atlas.yml")) {
		t.Errorf("GET rules = %s with %q, want checked with the atlas.yml", got.State, got.Source)
	}

	layers := [][]string{
		{"cmd/api"},
		{"internal/handler"},
		{"internal/order"},
		{"internal/auth", "internal/payment", "internal/db"},
		{"internal/model"},
	}
	if !reflect.DeepEqual(got.Layers, layers) {
		t.Errorf("layers = %v, want %v", got.Layers, layers)
	}

	if results := sampleRuleResults(got.Results); !reflect.DeepEqual(results, expectedRules(t)) {
		t.Errorf("results = %+v, want %+v", results, expectedRules(t))
	}

	write(t, repo, "atlas.yml", "rule:\n  - name: x\n")

	got = readRules(t, site)
	problems := []web.RuleProblemItem{{Line: 1, Reason: "unknown-key", Key: "rule"}, {Line: 1, Reason: "rules"}}

	if got.State != "invalid" || !reflect.DeepEqual(got.Problems, problems) || len(got.Results) != 0 {
		t.Errorf("GET rules after breaking atlas.yml = %+v, want invalid with %+v", got, problems)
	}

	if err := os.Remove(filepath.Join(repo, "atlas.yml")); err != nil {
		t.Fatal(err)
	}

	if got = readRules(t, site); got.State != "missing" || got.Source != "" {
		t.Errorf("GET rules after removing atlas.yml = %+v, want missing", got)
	}
}

// RUL-07。atlas.yml がなければ、解析したパッケージと import から例を作って返す。例をそのまま atlas.yml に置くと、
// 書き方の誤りなく読めて、違反なくルールを確かめる。
func TestRunMakesAnExampleThatChecksAsItIs(t *testing.T) {
	t.Parallel()

	repo := filepath.Join(t.TempDir(), "shop-api")
	if err := os.CopyFS(repo, os.DirFS("../../testdata/sample")); err != nil {
		t.Fatal(err)
	}

	if err := os.Remove(filepath.Join(repo, "atlas.yml")); err != nil {
		t.Fatal(err)
	}

	runGit(t, repo, "init", "-q", "-b", "main")
	runGit(t, repo, "add", ".")
	runGit(t, repo, "commit", "-q", "-m", "first")

	site, _ := startRunIn(t, t.TempDir(), anyLoopbackPort, nil)
	analyzeProject(t, site, repo)

	got := readRules(t, site)
	if got.State != "missing" || got.Example != sampleExample {
		t.Fatalf(
			"GET rules without atlas.yml = %s with example %q, want missing with %q",
			got.State,
			got.Example,
			sampleExample,
		)
	}

	write(t, repo, "atlas.yml", got.Example)

	got = readRules(t, site)
	if got.State != "checked" || got.Source != sampleExample || got.Example != "" || len(got.Results) != 1 {
		t.Fatalf("GET rules with the example = %+v, want checked with 1 rule", got)
	}

	if rule := got.Results[0]; rule.Kind != "layer-order" || rule.Checked != 7 || len(rule.Violations) != 0 {
		t.Errorf("result of the example = %+v, want layer-order checking 7 imports without violations", rule)
	}
}

// RUL-07。go.mod が、空白や日本語を含むフォルダにあっても、go はそのパッケージを読める。atlas.yml には書けない
// フォルダなので例に入れず、例をそのまま置くと、書き方の誤りなく読める。
func TestRunLeavesFoldersThatAtlasYmlCannotNameOutOfTheExample(t *testing.T) {
	t.Parallel()

	for _, module := range []string{"my app", "サーバー"} {
		t.Run(module, func(t *testing.T) {
			t.Parallel()

			repo := filepath.Join(t.TempDir(), "shop-api")
			if err := os.MkdirAll(filepath.Join(repo, module, "lib"), 0o750); err != nil {
				t.Fatal(err)
			}

			write(t, repo, module+"/go.mod", "module example.com/app\n\ngo 1.23\n")
			write(t, repo, module+"/main.go", "package main\n\nimport _ \"example.com/app/lib\"\n\nfunc main() {}\n")
			write(t, repo, module+"/lib/lib.go", "package lib\n")
			runGit(t, repo, "init", "-q", "-b", "main")
			runGit(t, repo, "add", ".")
			runGit(t, repo, "commit", "-q", "-m", "first")

			site, _ := startRunIn(t, t.TempDir(), anyLoopbackPort, nil)
			analyzeProject(t, site, repo)

			const want = "rules:\n  - name: どのパッケージにもテストを置く\n    kind: has-test\n"

			got := readRules(t, site)
			if got.State != "missing" || got.Example != want {
				t.Errorf(
					"GET rules without atlas.yml = %s with example %q, want missing with %q",
					got.State,
					got.Example,
					want,
				)
			}

			write(t, repo, "atlas.yml", got.Example)

			if got = readRules(t, site); got.State != "checked" || len(got.Problems) != 0 {
				t.Errorf("GET rules with the example = %+v, want checked without problems", got)
			}
		})
	}
}

// sampleExample は、testdata/sample から作る例。web/e2e/rules-server.ts の exampleLines と同じにする
const sampleExample = "layers:\n" +
	"  - cmd/api\n" +
	"  - internal/handler\n" +
	"  - [internal/auth, internal/order]\n" +
	"  - [internal/db, internal/model, internal/payment]\n" +
	"\n" +
	"rules:\n" +
	"  - name: 下の層から上の層を使わない\n" +
	"    kind: layer-order\n"

// RUL-03。deny の A に当たるパッケージの数を返し、A が標準ライブラリだけを import するときと、
// A に当たるパッケージがないとき（綴りの誤り）を、画面が見分けられるようにする。
func TestRunCountsThePackagesOfDenyFrom(t *testing.T) {
	t.Parallel()

	repo := filepath.Join(t.TempDir(), "shop-api")
	if err := os.CopyFS(repo, os.DirFS("../../testdata/sample")); err != nil {
		t.Fatal(err)
	}

	write(t, repo, "internal/model/stamp.go",
		"package model\n\nimport \"fmt\"\n\nfunc Stamp(id int) string { return fmt.Sprint(id) }\n")
	write(t, repo, "atlas.yml", "rules:\n"+
		"  - name: model はほかの internal を使わない\n    deny: internal/model -> internal/*\n"+
		"  - name: 綴りを誤った deny\n    deny: internal/models -> internal/db\n")

	runGit(t, repo, "init", "-q", "-b", "main")
	runGit(t, repo, "add", ".")
	runGit(t, repo, "commit", "-q", "-m", "first")

	site, _ := startRunIn(t, t.TempDir(), anyLoopbackPort, nil)
	analyzeProject(t, site, repo)

	type denyResult struct {
		Name    string   `json:"name"`
		Matched int      `json:"matched"`
		Used    []string `json:"used"`
	}

	var got struct {
		Results []denyResult `json:"results"`
	}

	readJSON(t, site+"/api/projects/shop-api/rules", &got)

	want := []denyResult{
		{Name: "model はほかの internal を使わない", Matched: 1, Used: []string{}},
		{Name: "綴りを誤った deny", Matched: 0, Used: []string{}},
	}
	if !reflect.DeepEqual(got.Results, want) {
		t.Errorf("results = %+v, want %+v", got.Results, want)
	}
}

// ブランチを書き出して解析した結果は、atlas.yml も、作業中のフォルダ（main）でなく、解析したコミットから読む。
func TestRulesOfABranchReadTheAnalyzedCommit(t *testing.T) {
	t.Parallel()

	const source = "rules:\n  - name: どのパッケージにもテストを置く\n    kind: has-test\n"

	repo := branchProject(t, "feature", "atlas.yml", source)
	rules := usecase.NewRulesUsecase(repo.projects, atlasyml.Parse, atlasyml.Format)

	if _, err := repo.analyzeOn(t, "feature"); err != nil {
		t.Fatal(err)
	}

	got, err := rules.Rules(t.Context(), "app")
	if err != nil || string(got.Source) != source || len(got.Results) != 1 || len(got.Results[0].Violations) != 1 {
		t.Errorf("Rules() of feature = %+v, %v, want the has-test rule of the commit with 1 violation", got, err)
	}

	if _, err := repo.analyzeOn(t, ""); err != nil {
		t.Fatal(err)
	}

	if _, err := rules.Rules(t.Context(), "app"); !errors.Is(err, domain.ErrNoRuleFile) {
		t.Errorf("Rules() of the working folder error = %v, want %v", err, domain.ErrNoRuleFile)
	}
}

// atlas.yml がリポジトリの外を指すリンクか、輪になったリンクか、ファイルでなければ、500 にせず、読めない理由を返す。
func TestRunTellsWhyTheRuleFileIsUnreadable(t *testing.T) {
	t.Parallel()

	repo := filepath.Join(t.TempDir(), "shop-api")
	if err := os.CopyFS(repo, os.DirFS("../../testdata/sample")); err != nil {
		t.Fatal(err)
	}

	runGit(t, repo, "init", "-q", "-b", "main")
	runGit(t, repo, "add", ".")
	runGit(t, repo, "commit", "-q", "-m", "first")

	site, _ := startRunIn(t, t.TempDir(), anyLoopbackPort, nil)
	analyzeProject(t, site, repo)

	outside := filepath.Join(t.TempDir(), "atlas.yml")
	write(t, filepath.Dir(outside), "atlas.yml", readFile(t, filepath.Join(repo, "atlas.yml")))

	ruleFile := filepath.Join(repo, "atlas.yml")

	tests := []struct {
		name   string
		make   func() error
		reason string
	}{
		{"リポジトリの外を指すリンク", func() error { return os.Symlink(outside, ruleFile) }, "outside"},
		{"輪になったリンク", func() error { return os.Symlink("atlas.yml", ruleFile) }, "loop"},
		{"フォルダ", func() error { return os.Mkdir(ruleFile, 0o700) }, "not-file"},
	}
	for _, tc := range tests {
		if err := os.RemoveAll(ruleFile); err != nil {
			t.Fatal(err)
		}

		if err := tc.make(); err != nil {
			t.Fatal(err)
		}

		var got struct {
			State      string `json:"state"`
			Unreadable string `json:"unreadable"`
		}

		readJSON(t, site+"/api/projects/shop-api/rules", &got)

		if got.State != "unreadable" || got.Unreadable != tc.reason {
			t.Errorf("%s: GET rules = %+v, want unreadable for %s", tc.name, got, tc.reason)
		}
	}
}

// ブランチを書き出して解析した結果でも、作業中のフォルダと同じく、atlas.yml のリンクをコミットの中でたどって読む。
func TestRulesOfABranchFollowTheLinkInTheCommit(t *testing.T) {
	t.Parallel()

	const source = "rules:\n  - name: どのパッケージにもテストを置く\n    kind: has-test\n"

	repo := branchProject(t, "feature", "rules.yml", source)
	runGit(t, repo.dir, "switch", "-q", "feature")

	if err := os.Symlink("rules.yml", filepath.Join(repo.dir, "atlas.yml")); err != nil {
		t.Fatal(err)
	}

	runGit(t, repo.dir, "add", ".")
	runGit(t, repo.dir, "commit", "-q", "-m", "link")
	runGit(t, repo.dir, "switch", "-q", "main")

	if _, err := repo.analyzeOn(t, "feature"); err != nil {
		t.Fatal(err)
	}

	got, err := usecase.NewRulesUsecase(repo.projects, atlasyml.Parse, atlasyml.Format).Rules(t.Context(), "app")
	if err != nil || string(got.Source) != source || len(got.Results) != 1 {
		t.Errorf("Rules() of feature = %+v, %v, want the rule of rules.yml in the commit", got, err)
	}
}

// ブランチを書き出して解析した結果でも、作業中のフォルダと同じく、atlas.yml を読めない理由を返す。
func TestRulesOfABranchTellWhyTheRuleFileIsUnreadable(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		make func(dir string) error
		want usecase.UnreadableReason
	}{
		{
			"リポジトリの外を指すリンク",
			func(dir string) error { return os.Symlink("../atlas.yml", filepath.Join(dir, "atlas.yml")) },
			usecase.UnreadableOutside,
		},
		{
			"フォルダ",
			func(dir string) error { return os.MkdirAll(filepath.Join(dir, "atlas.yml", "conf"), 0o700) },
			usecase.UnreadableNotFile,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			repo := branchProject(t, "feature", "rules.yml", "rules: []\n")
			runGit(t, repo.dir, "switch", "-q", "feature")

			if err := tc.make(repo.dir); err != nil {
				t.Fatal(err)
			}

			// git はフォルダだけを記録しないので、中にファイルを置く
			if tc.want == usecase.UnreadableNotFile {
				write(t, filepath.Join(repo.dir, "atlas.yml", "conf"), "rules.yml", "rules: []\n")
			}

			runGit(t, repo.dir, "add", "-A")
			runGit(t, repo.dir, "commit", "-q", "-m", "unreadable")
			runGit(t, repo.dir, "switch", "-q", "main")

			if _, err := repo.analyzeOn(t, "feature"); err != nil {
				t.Fatal(err)
			}

			got, err := usecase.NewRulesUsecase(repo.projects, atlasyml.Parse, atlasyml.Format).
				Rules(t.Context(), "app")
			if err != nil || got.Unreadable != tc.want {
				t.Errorf("Rules() of feature = %+v, %v, want unreadable for %s", got, err, tc.want)
			}
		})
	}
}

// sampleRule は、expected.json の rules の 1 件。
type sampleRule struct {
	Name       string                `json:"name"`
	Checked    int                   `json:"checked"`
	Matched    int                   `json:"matched"`
	Used       []string              `json:"used"`
	Violations []sampleRuleViolation `json:"violations"`
}

type sampleRuleViolation struct {
	Dir      string `json:"dir"`
	Imported string `json:"imported"`
	File     string `json:"file"`
	Line     int    `json:"line"`
}

func expectedRules(t *testing.T) []sampleRule {
	t.Helper()

	var expected struct {
		Rules []sampleRule `json:"rules"`
	}

	if err := json.Unmarshal([]byte(readFile(t, "../../testdata/sample/expected.json")), &expected); err != nil {
		t.Fatal(err)
	}

	return expected.Rules
}

func sampleRuleResults(results []web.RuleItem) []sampleRule {
	rules := make([]sampleRule, 0, len(results))

	for _, r := range results {
		rule := sampleRule{
			Name: r.Name, Checked: r.Checked, Matched: r.Matched, Used: r.Used, Violations: []sampleRuleViolation{},
		}
		for _, v := range r.Violations {
			rule.Violations = append(rule.Violations, sampleRuleViolation{v.Dir, v.Imported, v.File, v.Line})
		}

		rules = append(rules, rule)
	}

	return rules
}

func analyzeProject(t *testing.T, site, repo string) {
	t.Helper()

	if got := postJSON(t, site+"/api/projects", `{"location":`+strconv.Quote(repo)+`}`); got != http.StatusCreated {
		t.Fatalf("POST /api/projects = %d, want %d", got, http.StatusCreated)
	}

	if got := postJSON(t, site+"/api/projects/shop-api/analysis", ""); got != http.StatusAccepted {
		t.Fatalf("POST analysis = %d, want %d", got, http.StatusAccepted)
	}

	var run web.AnalysisResponse
	// 混んだ PC で遅くても、go test の上限まで待つ
	for readJSON(t, site+"/api/projects/shop-api/analysis", &run); run.State == string(domain.ProjectAnalyzing); {
		time.Sleep(50 * time.Millisecond)
		readJSON(t, site+"/api/projects/shop-api/analysis", &run)
	}

	if run.State != string(domain.ProjectAnalyzed) {
		t.Fatalf("analysis = %+v, want analyzed", run)
	}
}

func readRules(t *testing.T, site string) web.RulesResponse {
	t.Helper()

	var got web.RulesResponse

	readJSON(t, site+"/api/projects/shop-api/rules", &got)

	return got
}
