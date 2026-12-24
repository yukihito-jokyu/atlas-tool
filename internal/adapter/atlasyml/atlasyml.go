// Package atlasyml は、リポジトリの一番上の atlas.yml を読む（RUL-01、RUL-08）。書き方は要件定義書の 7 章にある。
package atlasyml

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

const fileName = "atlas.yml"

// kinds は、kind に書ける値。deny は kind ではなく、deny の鍵で書く。
var kinds = map[string]domain.RuleKind{
	string(domain.RuleLayerOrder): domain.RuleLayerOrder,
	string(domain.RuleHasTest):    domain.RuleHasTest,
}

// Read は、root の一番上の atlas.yml を読む。ファイルがなければ domain.ErrNoRuleFile を返す。
// 書き方が違うときは、エラーではなく、誤りを行の順に返す（Parse）。
func Read(root string) (domain.RuleFile, []domain.RuleProblem, error) {
	src, err := os.ReadFile(filepath.Join(root, fileName))
	if errors.Is(err, fs.ErrNotExist) {
		return domain.RuleFile{}, nil, domain.ErrNoRuleFile
	}

	if err != nil {
		return domain.RuleFile{}, nil, fmt.Errorf("read %s: %w", fileName, err)
	}

	file, problems := Parse(src)

	return file, problems, nil
}

// Parse は、atlas.yml の中身を読む。書き方が違うときは、見つけた誤りをすべて行の順に返し、RuleFile は空にする。
func Parse(src []byte) (domain.RuleFile, []domain.RuleProblem) {
	top, problem := load(src)
	if problem != nil {
		return domain.RuleFile{}, []domain.RuleProblem{*problem}
	}

	if problems := aliases(top); len(problems) > 0 {
		return domain.RuleFile{}, problems
	}

	r := reader{}

	file := r.file(top)
	if len(r.problems) > 0 {
		slices.SortStableFunc(r.problems, func(a, b domain.RuleProblem) int { return cmp.Compare(a.Line, b.Line) })

		return domain.RuleFile{}, r.problems
	}

	return file, nil
}

// load は、src のただ 1 つの文書の、一番上の値を返す。
func load(src []byte) (*yaml.Node, *domain.RuleProblem) {
	loader, err := yaml.NewLoader(bytes.NewReader(src))
	if err != nil {
		return nil, yamlProblem(err)
	}

	var doc yaml.Node

	empty := &domain.RuleProblem{Line: 1, Reason: domain.RuleReasonRules}

	err = loader.Load(&doc)
	if errors.Is(err, io.EOF) {
		// 空のファイルとコメントだけのファイルは、ルールがないものとして 1 行目を指す。
		return nil, empty
	}

	if err != nil {
		return nil, yamlProblem(err)
	}

	var next yaml.Node

	err = loader.Load(&next)
	if err == nil {
		return nil, &domain.RuleProblem{Line: next.Line, Reason: domain.RuleReasonDocuments}
	}

	if !errors.Is(err, io.EOF) {
		return nil, yamlProblem(err)
	}

	top := doc.Content[0]

	// --- だけの文書は、部品が --- の次の行に空の値を置くので、空のファイルと同じにする。
	if top.Kind == yaml.ScalarNode && top.Value == "" && top.Style == 0 && top.Anchor == "" {
		return nil, empty
	}

	return top, nil
}

// yamlProblem は、部品の読めなかった理由を、行だけにする。部品の文は英語で、atlas.yml の中身も入るので出さない。
func yamlProblem(err error) *domain.RuleProblem {
	line := 0

	if loadErr, ok := errors.AsType[*yaml.LoadError](err); ok {
		line = loadErr.Mark.Line
	}

	return &domain.RuleProblem{Line: line, Reason: domain.RuleReasonYAML}
}

// aliases は、アンカー（&a）と別名（*a）を書いた行を返す。別名を展開すると、小さなファイルでも誤りの数と読む時間が何桁も
// 増えるので、別名は使えないことにし、別名の先はたどらない。
func aliases(top *yaml.Node) []domain.RuleProblem {
	problems := []domain.RuleProblem{}

	var walk func(n *yaml.Node)

	walk = func(n *yaml.Node) {
		if n.Anchor != "" || n.Kind == yaml.AliasNode {
			problems = append(problems, domain.RuleProblem{Line: n.Line, Reason: domain.RuleReasonAlias})
		}

		for _, child := range n.Content {
			walk(child)
		}
	}

	walk(top)

	slices.SortFunc(problems, func(a, b domain.RuleProblem) int { return cmp.Compare(a.Line, b.Line) })

	return slices.Compact(problems)
}

// text は、n を文字として読む。数や true も、書いたとおりの文字にする。値がなければ false を返す。
func text(n *yaml.Node) (string, bool) {
	if n == nil || n.Kind != yaml.ScalarNode || n.ShortTag() == "!!null" {
		return "", false
	}

	return n.Value, true
}

// isFolder は、s が、リポジトリの一番上から / で区切ったフォルダで、Go の import path に使えること。使えないフォルダの
// パッケージは import できない。決まりは golang.org/x/mod/module の CheckImportPath に合わせる。
func isFolder(s string) bool {
	for part := range strings.SplitSeq(s, "/") {
		if !isPathElement(part) {
			return false
		}
	}

	return true
}

// pathChars は、Go が import path に使わせる文字。
const pathChars = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-._~+"

// windowsNames は、Windows が使わせない名前。Go は、. の前がこの名前の要素を、大文字と小文字を区別せずに使わせない。
var windowsNames = []string{
	"CON", "PRN", "AUX", "NUL",
	"COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9",
	"LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9",
}

func isPathElement(e string) bool {
	if strings.Trim(e, ".") == "" || strings.HasSuffix(e, ".") {
		return false
	}

	if strings.ContainsFunc(e, func(r rune) bool { return !strings.ContainsRune(pathChars, r) }) {
		return false
	}

	short, _, _ := strings.Cut(e, ".")

	if slices.ContainsFunc(windowsNames, func(name string) bool { return strings.EqualFold(name, short) }) {
		return false
	}

	// ~ と数字で終わる名前は、Windows の短い名前に見えるので、Go は使わせない。
	tilde := strings.LastIndexByte(short, '~')

	return tilde < 0 || tilde == len(short)-1 || strings.Trim(short[tilde+1:], "0123456789") != ""
}

type reader struct {
	problems []domain.RuleProblem
}

func (r *reader) report(n *yaml.Node, reason domain.RuleReason) {
	r.problems = append(r.problems, domain.RuleProblem{Line: n.Line, Reason: reason})
}

// fields は、鍵と値の組 m から、keys の鍵の値を取り出す。ほかの鍵と、2 度目に書いた鍵は誤りにする。
func (r *reader) fields(m *yaml.Node, keys ...string) map[string]*yaml.Node {
	found := map[string]*yaml.Node{}

	for i := 0; i+1 < len(m.Content); i += 2 {
		key := m.Content[i]

		reason := domain.RuleReason("")

		switch {
		case !slices.Contains(keys, key.Value):
			reason = domain.RuleReasonUnknownKey
		case found[key.Value] != nil:
			reason = domain.RuleReasonDuplicateKey
		default:
			found[key.Value] = m.Content[i+1]

			continue
		}

		r.problems = append(r.problems, domain.RuleProblem{Line: key.Line, Reason: reason, Key: key.Value})
	}

	return found
}

func (r *reader) file(top *yaml.Node) domain.RuleFile {
	if top.Kind != yaml.MappingNode {
		r.report(top, domain.RuleReasonTop)

		return domain.RuleFile{}
	}

	f := r.fields(top, "layers", "rules")

	return domain.RuleFile{
		Layers: r.layers(f["layers"]),
		Rules:  r.rules(top, f["rules"], f["layers"] != nil),
	}
}

// layers は、上の層から順に読む。1 つの層は、フォルダ 1 つか、フォルダを [ ] でまとめたもの。
func (r *reader) layers(n *yaml.Node) [][]string {
	if n == nil {
		return nil
	}

	if n.Kind != yaml.SequenceNode || len(n.Content) == 0 {
		r.report(n, domain.RuleReasonLayers)

		return nil
	}

	seen := map[string]bool{}
	layers := make([][]string, 0, len(n.Content))

	for _, item := range n.Content {
		folders := []string{}

		for _, node := range r.layer(item) {
			if seen[node.Value] {
				r.report(node, domain.RuleReasonLayerTwice)
			}

			seen[node.Value] = true
			folders = append(folders, node.Value)
		}

		layers = append(layers, folders)
	}

	return layers
}

// layer は、層の 1 つに書いた、正しいフォルダの値を返す。
func (r *reader) layer(item *yaml.Node) []*yaml.Node {
	nodes := []*yaml.Node{item}

	if item.Kind == yaml.SequenceNode {
		if len(item.Content) == 0 {
			r.report(item, domain.RuleReasonLayers)

			return nil
		}

		nodes = item.Content
	}

	folders := []*yaml.Node{}

	for _, node := range nodes {
		folder, ok := text(node)

		switch {
		case !ok:
			r.report(node, domain.RuleReasonLayers)
		case !isFolder(folder):
			r.report(node, domain.RuleReasonFolder)
		default:
			folders = append(folders, node)
		}
	}

	return folders
}

func (r *reader) rules(top, n *yaml.Node, hasLayers bool) []domain.Rule {
	if n == nil {
		r.report(top, domain.RuleReasonRules)

		return nil
	}

	if n.Kind != yaml.SequenceNode || len(n.Content) == 0 {
		r.report(n, domain.RuleReasonRules)

		return nil
	}

	rules := make([]domain.Rule, 0, len(n.Content))

	for _, item := range n.Content {
		if item.Kind != yaml.MappingNode {
			r.report(item, domain.RuleReasonRules)

			continue
		}

		rules = append(rules, r.rule(item, hasLayers))
	}

	return rules
}

func (r *reader) rule(m *yaml.Node, hasLayers bool) domain.Rule {
	f := r.fields(m, "name", "kind", "deny")

	name, ok := text(f["name"])
	if !ok || name == "" {
		r.report(cmp.Or(f["name"], m), domain.RuleReasonName)
	}

	rule := domain.Rule{Name: name}

	switch kind, deny := f["kind"], f["deny"]; {
	case (kind == nil) == (deny == nil):
		r.report(m, domain.RuleReasonKindOrDeny)
	case deny != nil:
		rule.Kind = domain.RuleDeny
		rule.Deny = r.deny(deny)
	default:
		rule.Kind = r.kind(kind, hasLayers)
	}

	return rule
}

func (r *reader) kind(n *yaml.Node, hasLayers bool) domain.RuleKind {
	value, _ := text(n)

	kind, ok := kinds[value]
	if !ok {
		r.report(n, domain.RuleReasonKind)
	}

	if kind == domain.RuleLayerOrder && !hasLayers {
		r.report(n, domain.RuleReasonNoLayers)
	}

	return kind
}

// deny は、A -> B を読む。A と B は、フォルダか、末尾に /* を付けたフォルダ。
func (r *reader) deny(n *yaml.Node) domain.Deny {
	value, _ := text(n)

	sides := strings.Split(value, "->")
	if len(sides) != 2 { //nolint:mnd // A と B の 2 つ
		r.report(n, domain.RuleReasonDeny)

		return domain.Deny{}
	}

	from, to := strings.TrimSpace(sides[0]), strings.TrimSpace(sides[1])
	if from == "" || to == "" {
		r.report(n, domain.RuleReasonDeny)

		return domain.Deny{}
	}

	fromPattern, fromOK := pattern(from)
	toPattern, toOK := pattern(to)

	if !fromOK || !toOK {
		r.report(n, domain.RuleReasonFolder)
	}

	return domain.Deny{From: fromPattern, To: toPattern}
}

func pattern(s string) (domain.FolderPattern, bool) {
	folder, below := strings.CutSuffix(s, "/*")

	return domain.FolderPattern{Folder: folder, Below: below}, isFolder(folder)
}
