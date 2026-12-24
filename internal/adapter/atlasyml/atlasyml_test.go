package atlasyml

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

func TestParseReadsTheExampleInChapter7(t *testing.T) {
	t.Parallel()

	file, problems := Parse(chapter7Example(t))
	if problems != nil {
		t.Fatalf("problems = %v, want none", problems)
	}

	want := domain.RuleFile{
		Layers: [][]string{
			{"cmd/api"},
			{"internal/handler"},
			{"internal/order"},
			{"internal/auth", "internal/payment", "internal/db"},
			{"internal/model"},
		},
		Rules: []domain.Rule{
			{Name: "下の層から上の層を使わない", Kind: domain.RuleLayerOrder},
			{
				Name: "handler は db を直接使わない",
				Kind: domain.RuleDeny,
				Deny: domain.Deny{
					From: domain.FolderPattern{Folder: "internal/handler"},
					To:   domain.FolderPattern{Folder: "internal/db"},
				},
			},
			{
				Name: "model はほかの internal を使わない",
				Kind: domain.RuleDeny,
				Deny: domain.Deny{
					From: domain.FolderPattern{Folder: "internal/model"},
					To:   domain.FolderPattern{Folder: "internal", Below: true},
				},
			},
			{Name: "どのパッケージにもテストを置く", Kind: domain.RuleHasTest},
		},
	}
	if !reflect.DeepEqual(file, want) {
		t.Errorf("Parse(chapter 7) = %+v, want %+v", file, want)
	}
}

func TestParseAcceptsOtherWaysToWriteTheSameRules(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		src  string
		want domain.RuleFile
	}{
		{
			name: "no layers when no rule needs them",
			src:  "rules:\n  - name: tests\n    kind: has-test\n",
			want: domain.RuleFile{Rules: []domain.Rule{{Name: "tests", Kind: domain.RuleHasTest}}},
		},
		{
			name: "a number as a name, deny without spaces, a block list as a layer",
			src:  "layers:\n  - - a\n    - b\nrules:\n  - name: 1\n    deny: a->b/*\n",
			want: domain.RuleFile{
				Layers: [][]string{{"a", "b"}},
				Rules: []domain.Rule{{
					Name: "1",
					Kind: domain.RuleDeny,
					Deny: domain.Deny{
						From: domain.FolderPattern{Folder: "a"},
						To:   domain.FolderPattern{Folder: "b", Below: true},
					},
				}},
			},
		},
		{
			name: "folders with the signs Go allows in import paths",
			src:  "layers:\n  - [a-b, .c_d.e, f~g, h++]\nrules:\n  - name: x\n    deny: a-b -> h++/*\n",
			want: domain.RuleFile{
				Layers: [][]string{{"a-b", ".c_d.e", "f~g", "h++"}},
				Rules: []domain.Rule{{
					Name: "x",
					Kind: domain.RuleDeny,
					Deny: domain.Deny{
						From: domain.FolderPattern{Folder: "a-b"},
						To:   domain.FolderPattern{Folder: "h++", Below: true},
					},
				}},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			file, problems := Parse([]byte(tt.src))
			if problems != nil {
				t.Fatalf("problems = %v, want none", problems)
			}

			if !reflect.DeepEqual(file, tt.want) {
				t.Errorf("Parse = %+v, want %+v", file, tt.want)
			}
		})
	}
}

func TestParseReportsTheLineAndReasonOfEachMistake(t *testing.T) {
	t.Parallel()

	const ok = "\n    kind: has-test\n"

	tests := []struct {
		name string
		src  string
		want []domain.RuleProblem
	}{
		{"not YAML", "rules:\n\t- name: x\n", problems(2, domain.RuleReasonYAML)},
		{"not UTF-8", "rules: \"\xff\"\n", problems(0, domain.RuleReasonYAML)},
		{"alias to nothing", "rules: *none\n", problems(1, domain.RuleReasonYAML)},
		{"two documents", "rules:\n  - name: x" + ok + "---\nrules: []\n", problems(4, domain.RuleReasonDocuments)},
		{"empty file", "", problems(1, domain.RuleReasonRules)},
		{"only comments", "# rules later\n", problems(1, domain.RuleReasonRules)},
		{"only ---", "---\n", problems(1, domain.RuleReasonRules)},
		{"only --- and a comment", "--- # rules later\n", problems(1, domain.RuleReasonRules)},
		{"only --- and a comment below", "---\n# rules later\n", problems(1, domain.RuleReasonRules)},
		{"null at the top", "~\n", problems(1, domain.RuleReasonTop)},
		{"top is a list", "- rules\n", problems(1, domain.RuleReasonTop)},
		{
			"unknown top key", "layer:\n  - a\nrules:\n  - name: x" + ok,
			[]domain.RuleProblem{{Line: 1, Reason: domain.RuleReasonUnknownKey, Key: "layer"}},
		},
		{
			"unknown rule key", "rules:\n  - name: x" + ok + "    when: always\n",
			[]domain.RuleProblem{{Line: 4, Reason: domain.RuleReasonUnknownKey, Key: "when"}},
		},
		{
			"duplicate key", "rules:\n  - name: x\n    name: y" + ok,
			[]domain.RuleProblem{{Line: 3, Reason: domain.RuleReasonDuplicateKey, Key: "name"}},
		},
		{"layers not a list", "layers: a\nrules:\n  - name: x" + ok, problems(1, domain.RuleReasonLayers)},
		{"no layers in the list", "layers: []\nrules:\n  - name: x" + ok, problems(1, domain.RuleReasonLayers)},
		{"empty group", "layers:\n  - a\n  - []\nrules:\n  - name: x" + ok, problems(3, domain.RuleReasonLayers)},
		{"nested group", "layers:\n  - [[a]]\nrules:\n  - name: x" + ok, problems(2, domain.RuleReasonLayers)},
		{"empty layer", "layers:\n  - a\n  -\nrules:\n  - name: x" + ok, problems(3, domain.RuleReasonLayers)},
		{"absolute folder", "layers:\n  - /a\nrules:\n  - name: x" + ok, problems(2, domain.RuleReasonFolder)},
		{"folder ending in /", "layers:\n  - a/\nrules:\n  - name: x" + ok, problems(2, domain.RuleReasonFolder)},
		{"folder with ..", "layers:\n  - [a/../b]\nrules:\n  - name: x" + ok, problems(2, domain.RuleReasonFolder)},
		{"folder with ./", "layers:\n  - ./a\nrules:\n  - name: x" + ok, problems(2, domain.RuleReasonFolder)},
		{"* in layers", "layers:\n  - a/*\nrules:\n  - name: x" + ok, problems(2, domain.RuleReasonFolder)},
		{
			"folder in two layers", "layers:\n  - a\n  - [b,\n     a]\nrules:\n  - name: x" + ok,
			problems(4, domain.RuleReasonLayerTwice),
		},
		{
			"anchor and alias", "layers:\n  - &a x\n  - *a\nrules:\n  - name: x" + ok,
			[]domain.RuleProblem{{Line: 2, Reason: domain.RuleReasonAlias}, {Line: 3, Reason: domain.RuleReasonAlias}},
		},
		{"anchor without alias", "rules:\n  - name: &n x" + ok, problems(2, domain.RuleReasonAlias)},
		{
			"anchor above its value", "rules:\n  - &r\n    name: x" + ok + "  - *r\n",
			[]domain.RuleProblem{{Line: 2, Reason: domain.RuleReasonAlias}, {Line: 5, Reason: domain.RuleReasonAlias}},
		},
		{
			"aliases on one line", "layers:\n  - &a x\n  - [*a, *a]\nrules:\n  - name: x" + ok,
			[]domain.RuleProblem{{Line: 2, Reason: domain.RuleReasonAlias}, {Line: 3, Reason: domain.RuleReasonAlias}},
		},
		{
			"anchor under an unknown key", "base: &b x\nrules:\n  - name: x" + ok,
			[]domain.RuleProblem{{Line: 1, Reason: domain.RuleReasonAlias}},
		},
		{
			"merge key", "rules:\n  - &r\n    name: x" + ok + "  - <<: *r\n    name: y\n",
			[]domain.RuleProblem{{Line: 2, Reason: domain.RuleReasonAlias}, {Line: 5, Reason: domain.RuleReasonAlias}},
		},
		{"too deep", strings.Repeat("[", 100_000), problems(1, domain.RuleReasonYAML)},
		{"no rules", "layers:\n  - a\n", problems(1, domain.RuleReasonRules)},
		{"rules is empty", "rules: []\n", problems(1, domain.RuleReasonRules)},
		{"rules is not a list", "rules:\n  name: x\n  kind: has-test\n", problems(2, domain.RuleReasonRules)},
		{"rule is not a mapping", "rules:\n  - has-test\n", problems(2, domain.RuleReasonRules)},
		{"no name", "rules:\n  - kind: has-test\n", problems(2, domain.RuleReasonName)},
		{"empty name", "rules:\n  - name: ''" + ok, problems(2, domain.RuleReasonName)},
		{"null name", "rules:\n  - name:" + ok, problems(2, domain.RuleReasonName)},
		{"list as name", "rules:\n  - name: [x]" + ok, problems(2, domain.RuleReasonName)},
		{"neither kind nor deny", "rules:\n  - name: x\n", problems(2, domain.RuleReasonKindOrDeny)},
		{
			"both kind and deny", "rules:\n  - name: x" + ok + "    deny: a -> b\n",
			problems(2, domain.RuleReasonKindOrDeny),
		},
		{"kind: deny", "rules:\n  - name: x\n    kind: deny\n", problems(3, domain.RuleReasonKind)},
		{"misspelled kind", "rules:\n  - name: x\n    kind: has_test\n", problems(3, domain.RuleReasonKind)},
		{
			"layer-order without layers",
			"rules:\n  - name: x\n    kind: layer-order\n",
			problems(3, domain.RuleReasonNoLayers),
		},
		{"deny without ->", "rules:\n  - name: x\n    deny: a\n", problems(3, domain.RuleReasonDeny)},
		{"deny with two ->", "rules:\n  - name: x\n    deny: a -> b -> c\n", problems(3, domain.RuleReasonDeny)},
		{"deny without A", "rules:\n  - name: x\n    deny: ' -> b'\n", problems(3, domain.RuleReasonDeny)},
		{"deny without B", "rules:\n  - name: x\n    deny: a ->\n", problems(3, domain.RuleReasonDeny)},
		{"null deny", "rules:\n  - name: x\n    deny:\n", problems(3, domain.RuleReasonDeny)},
		{"* alone", "rules:\n  - name: x\n    deny: a -> *\n", problems(3, domain.RuleReasonFolder)},
		{"* in the middle", "rules:\n  - name: x\n    deny: a/*/b -> c\n", problems(3, domain.RuleReasonFolder)},
		{"* in a name", "rules:\n  - name: x\n    deny: a -> b*\n", problems(3, domain.RuleReasonFolder)},
		{
			"two folders in a layer without [ ]",
			"layers:\n  - internal/a, internal/b\nrules:\n  - name: x\n    kind: layer-order\n",
			problems(2, domain.RuleReasonFolder),
		},
		{
			"two folders as B",
			"rules:\n  - name: x\n    deny: internal/handler -> internal/db, internal/auth\n",
			problems(3, domain.RuleReasonFolder),
		},
		{"->>", "rules:\n  - name: x\n    deny: internal/a ->> internal/b\n", problems(3, domain.RuleReasonFolder)},
		{"space in a folder", "layers:\n  - a b\nrules:\n  - name: x" + ok, problems(2, domain.RuleReasonFolder)},
		{"not ASCII", "layers:\n  - internal/注文\nrules:\n  - name: x" + ok, problems(2, domain.RuleReasonFolder)},
		{"ending in .", "layers:\n  - a.\nrules:\n  - name: x" + ok, problems(2, domain.RuleReasonFolder)},
		{"Windows name", "layers:\n  - internal/aux.x\nrules:\n  - name: x" + ok, problems(2, domain.RuleReasonFolder)},
		{"Windows short name", "layers:\n  - a~1\nrules:\n  - name: x" + ok, problems(2, domain.RuleReasonFolder)},
		{
			"all mistakes in line order", "rules:\n  - kind: has-test\n  - name: y\nlayers: [/a]\n",
			[]domain.RuleProblem{
				{Line: 2, Reason: domain.RuleReasonName},
				{Line: 3, Reason: domain.RuleReasonKindOrDeny},
				{Line: 4, Reason: domain.RuleReasonFolder},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			file, got := Parse([]byte(tt.src))
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Parse(%q) problems = %v, want %v", tt.src, got, tt.want)
			}

			if !reflect.DeepEqual(file, domain.RuleFile{}) {
				t.Errorf("Parse(%q) = %+v, want nothing when there are mistakes", tt.src, file)
			}
		})
	}
}

func TestParseDoesNotExpandAliases(t *testing.T) {
	t.Parallel()

	const rules = "rules:\n  - name: x\n    kind: layer-order\n"

	folders := "[f0" + strings.Repeat(", f", 3000) + "]"

	tests := []struct {
		name string
		src  string
		want []domain.RuleProblem
	}{
		{
			"many aliases on one line",
			"a: &a " + folders + "\nlayers: [*a" + strings.Repeat(", *a", 3000) + "]\n" + rules,
			[]domain.RuleProblem{{Line: 1, Reason: domain.RuleReasonAlias}, {Line: 2, Reason: domain.RuleReasonAlias}},
		},
		{
			"an alias on each line",
			"layers:\n  - &l " + folders + "\n" + strings.Repeat("  - *l\n", 3000) + rules,
			func() []domain.RuleProblem {
				want := []domain.RuleProblem{}
				for line := 2; line <= 3002; line++ {
					want = append(want, domain.RuleProblem{Line: line, Reason: domain.RuleReasonAlias})
				}

				return want
			}(),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			start := time.Now()
			_, got := Parse([]byte(tt.src))
			took := time.Since(start)

			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Parse(%d bytes) gave %d problems, want %d", len(tt.src), len(got), len(tt.want))
			}

			if took > time.Second {
				t.Errorf("Parse(%d bytes) took %v, want under 1s", len(tt.src), took)
			}
		})
	}
}

func TestReadReadsAtlasYmlAtTheTopOfTheRepository(t *testing.T) {
	t.Parallel()

	root := t.TempDir()

	if _, _, err := Read(root); !errors.Is(err, domain.ErrNoRuleFile) {
		t.Fatalf("Read without atlas.yml: err = %v, want %v", err, domain.ErrNoRuleFile)
	}

	if err := os.WriteFile(filepath.Join(root, "atlas.yml"), []byte("rules:\n  - name: x\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	_, got, err := Read(root)
	if err != nil {
		t.Fatal(err)
	}

	if want := problems(2, domain.RuleReasonKindOrDeny); !reflect.DeepEqual(got, want) {
		t.Errorf("Read problems = %v, want %v", got, want)
	}
}

// testdata/sample の atlas.yml は、7 章の例と同じルールを読む。解析のテストは、この中身で sample を確かめる。
func TestReadReadsTheSample(t *testing.T) {
	t.Parallel()

	want, _ := Parse(chapter7Example(t))

	got, problems, err := Read(filepath.Join("..", "..", "..", "testdata", "sample"))
	if err != nil || problems != nil {
		t.Fatalf("Read(sample): problems = %v, err = %v", problems, err)
	}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("Read(sample) = %+v, want %+v", got, want)
	}
}

func TestReadFailsWhenAtlasYmlCannotBeRead(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "atlas.yml"), 0o700); err != nil {
		t.Fatal(err)
	}

	if _, _, err := Read(root); err == nil || errors.Is(err, domain.ErrNoRuleFile) {
		t.Errorf("Read with a folder named atlas.yml: err = %v, want a read error", err)
	}
}

// 画面は、誤りの行を、ここで数えるのと同じ改行で分けて出す。web/e2e/rules-server.ts の答えは、この中身と行を使う
func TestParseCountsLinesByEveryLineBreak(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		src  string
		want []domain.RuleProblem
	}{
		{"error after the last line break", "layers: [a, b\n", problems(2, domain.RuleReasonYAML)},
		{
			"CR, CRLF and U+2028", "layers:\r  - a\r\n# x\u2028rule: x\n",
			[]domain.RuleProblem{
				{Line: 1, Reason: domain.RuleReasonRules},
				{Line: 4, Reason: domain.RuleReasonUnknownKey, Key: "rule"},
			},
		},
		{
			"NEL and U+2029", "layers:\u0085  - a\u2029rule: x\n",
			[]domain.RuleProblem{
				{Line: 1, Reason: domain.RuleReasonRules},
				{Line: 3, Reason: domain.RuleReasonUnknownKey, Key: "rule"},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if _, got := Parse([]byte(tt.src)); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Parse(%q) problems = %+v, want %+v", tt.src, got, tt.want)
			}
		})
	}
}

func problems(line int, reason domain.RuleReason) []domain.RuleProblem {
	return []domain.RuleProblem{{Line: line, Reason: reason}}
}

// chapter7Example は、要件定義書の 7 章の例を、書いてあるとおりに返す。
func chapter7Example(t *testing.T) []byte {
	t.Helper()

	doc, err := os.ReadFile(filepath.Join("..", "..", "..", "docs", "requirements.md"))
	if err != nil {
		t.Fatal(err)
	}

	_, chapter, ok := strings.Cut(string(doc), "\n## 7. `atlas.yml` の書き方\n")
	if !ok {
		t.Fatal("chapter 7 not found in docs/requirements.md")
	}

	_, example, ok := strings.Cut(chapter, "```yaml\n")
	if !ok {
		t.Fatal("no yaml example in chapter 7")
	}

	example, _, ok = strings.Cut(example, "```")
	if !ok {
		t.Fatal("yaml example in chapter 7 is not closed")
	}

	return []byte(example)
}
