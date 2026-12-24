package atlasyml

import (
	"bytes"
	"fmt"
	"strings"

	"go.yaml.in/yaml/v4"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// Format は、file を、7 章の例と同じ形の atlas.yml に書く（RUL-07）。Parse で読むと file に戻る。
// 1 つのフォルダの層は 1 行に、2 つ以上のフォルダの層は [ ] にまとめて書き、layers と rules の間に空の行を入れる。
// ルールの name は、1 行の文字とする。改行を含む name は、部品が複数の行に書き、ルールの形が崩れる。
func Format(file domain.RuleFile) ([]byte, error) {
	var b bytes.Buffer

	if len(file.Layers) > 0 {
		b.WriteString("layers:\n")

		for _, layer := range file.Layers {
			if err := writeLayer(&b, layer); err != nil {
				return nil, err
			}
		}

		b.WriteString("\n")
	}

	b.WriteString("rules:\n")

	for _, rule := range file.Rules {
		if err := writeRule(&b, rule); err != nil {
			return nil, err
		}
	}

	return b.Bytes(), nil
}

func writeLayer(b *bytes.Buffer, layer []string) error {
	folders := make([]string, len(layer))

	for i, folder := range layer {
		s, err := scalar(folder)
		if err != nil {
			return err
		}

		folders[i] = s
	}

	if len(folders) == 1 {
		fmt.Fprintf(b, "  - %s\n", folders[0])
	} else {
		fmt.Fprintf(b, "  - [%s]\n", strings.Join(folders, ", "))
	}

	return nil
}

func writeRule(b *bytes.Buffer, rule domain.Rule) error {
	name, err := scalar(rule.Name)
	if err != nil {
		return err
	}

	fmt.Fprintf(b, "  - name: %s\n", name)

	if rule.Kind != domain.RuleDeny {
		fmt.Fprintf(b, "    kind: %s\n", rule.Kind)

		return nil
	}

	deny, err := scalar(denyText(rule.Deny.From) + " -> " + denyText(rule.Deny.To))
	if err != nil {
		return err
	}

	fmt.Fprintf(b, "    deny: %s\n", deny)

	return nil
}

// scalar は、s を、文字として読める YAML の値にする。~ や null のように、そのままでは文字にならないものは、部品が囲む。
func scalar(s string) (string, error) {
	out, err := yaml.Marshal(s)
	if err != nil {
		return "", fmt.Errorf("write %s: %w", fileName, err)
	}

	return strings.TrimSuffix(string(out), "\n"), nil
}

func denyText(p domain.FolderPattern) string {
	if p.Below {
		return p.Folder + "/*"
	}

	return p.Folder
}
