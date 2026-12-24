package atlasyml

import (
	"reflect"
	"testing"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// RUL-07。例は、画面案 Fin-RulesEmpty と同じ形に書く。
func TestFormatWritesLayersAndRulesLikeTheMockup(t *testing.T) {
	t.Parallel()

	file := domain.RuleFile{
		Layers: [][]string{{"cmd/api"}, {"internal/handler"}, {"internal/auth", "internal/db"}},
		Rules:  []domain.Rule{{Name: "下の層から上の層を使わない", Kind: domain.RuleLayerOrder}},
	}

	got, err := Format(file)
	if err != nil {
		t.Fatal(err)
	}

	want := "layers:\n" +
		"  - cmd/api\n" +
		"  - internal/handler\n" +
		"  - [internal/auth, internal/db]\n" +
		"\n" +
		"rules:\n" +
		"  - name: 下の層から上の層を使わない\n" +
		"    kind: layer-order\n"
	if string(got) != want {
		t.Errorf("Format() = %q, want %q", got, want)
	}
}

// 書いたものを Parse で読むと、誤りなく元に戻る。~ や null のように、そのままでは文字にならないフォルダも囲んで書く。
func TestFormatIsReadBackByParse(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		file domain.RuleFile
	}{
		{"7 章の例", mustParse(t, chapter7Example(t))},
		{
			"文字にならないフォルダ",
			domain.RuleFile{
				Layers: [][]string{{"~"}, {"null", "true", "1.0"}, {"-", "-a", "a~"}},
				Rules:  []domain.Rule{{Name: "null", Kind: domain.RuleLayerOrder}},
			},
		},
		{
			"layers のない例",
			domain.RuleFile{Rules: []domain.Rule{{Name: "どのパッケージにもテストを置く", Kind: domain.RuleHasTest}}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			src, err := Format(tt.file)
			if err != nil {
				t.Fatal(err)
			}

			got, problems := Parse(src)
			if len(problems) > 0 || !reflect.DeepEqual(got, tt.file) {
				t.Errorf("Parse(Format()) = %+v, %+v, want %+v without problems\n%s", got, problems, tt.file, src)
			}
		})
	}
}

func mustParse(t *testing.T, src []byte) domain.RuleFile {
	t.Helper()

	file, problems := Parse(src)
	if len(problems) > 0 {
		t.Fatalf("Parse() problems = %+v", problems)
	}

	return file
}
