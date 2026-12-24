package domain

import (
	"errors"
	"slices"
	"strings"
)

// ErrNoRuleFile は、リポジトリの一番上に atlas.yml がないこと（RUL-07）。
var ErrNoRuleFile = errors.New("atlas.yml not found")

// RuleFile は、atlas.yml に書いた層とルール（RUL-01、7 章）。
type RuleFile struct {
	// Layers は、上の層から順に並べた層。1 つの層は、リポジトリの一番上からのフォルダの集まりで、書いた順に並べる。
	Layers [][]string
	Rules  []Rule
}

// RuleKind は、ルールの種類（RUL-02）。
type RuleKind string

const (
	// RuleLayerOrder は、下の層が上の層を import したら違反とすること（kind: layer-order）。
	RuleLayerOrder RuleKind = "layer-order"
	// RuleDeny は、Deny の From が To を import したら違反とすること（deny: A -> B）。
	RuleDeny RuleKind = "deny"
	// RuleHasTest は、テストのファイルがないパッケージを違反とすること（kind: has-test）。
	RuleHasTest RuleKind = "has-test"
)

// Rule は、atlas.yml の rules の 1 つ。
type Rule struct {
	// Name は、画面に出す名前。
	Name string
	Kind RuleKind
	// Deny は、Kind が RuleDeny のときだけ使う。
	Deny Deny
}

// Deny は、deny: A -> B の A（From）と B（To）。
type Deny struct {
	From FolderPattern
	To   FolderPattern
}

// FolderPattern は、deny に書いたフォルダ。
type FolderPattern struct {
	// Folder は、リポジトリの一番上からのフォルダ。末尾の /* は含めない。
	Folder string
	// Below は、末尾に /* を書いて、Folder の下のすべてのフォルダを表すこと。
	Below bool
}

// RuleProblem は、atlas.yml の書き方の誤りの 1 つ（RUL-08）。
type RuleProblem struct {
	// Line は、誤りのある行。1 から数え、わからなければ 0 にする。
	Line   int
	Reason RuleReason
	// Key は、Reason が RuleReasonUnknownKey か RuleReasonDuplicateKey のときの鍵。ほかでは空にする。
	Key string
}

// RuleReason は、atlas.yml の書き方の誤りの種類。画面の文は、種類ごとに画面で決める。
type RuleReason string

const (
	// RuleReasonYAML は、YAML として読めないこと。
	RuleReasonYAML RuleReason = "yaml"
	// RuleReasonDocuments は、--- で文書を 2 つ以上書いたこと。
	RuleReasonDocuments RuleReason = "documents"
	// RuleReasonAlias は、アンカー（&a）か別名（*a）を書いたこと。別名は使えない。
	RuleReasonAlias RuleReason = "alias"
	// RuleReasonTop は、一番上が、鍵と値の組でないこと。
	RuleReasonTop RuleReason = "top"
	// RuleReasonUnknownKey は、書けない鍵を書いたこと。
	RuleReasonUnknownKey RuleReason = "unknown-key"
	// RuleReasonDuplicateKey は、同じ鍵を 2 度書いたこと。
	RuleReasonDuplicateKey RuleReason = "duplicate-key"
	// RuleReasonLayers は、layers が、フォルダかフォルダの [ ] を並べた列でないこと。
	RuleReasonLayers RuleReason = "layers"
	// RuleReasonLayerTwice は、同じフォルダを layers に 2 度書いたこと。
	RuleReasonLayerTwice RuleReason = "layer-twice"
	// RuleReasonRules は、ルールがないか、rules が、鍵と値の組を並べた列でないこと。
	RuleReasonRules RuleReason = "rules"
	// RuleReasonName は、ルールの name がないか、空であること。
	RuleReasonName RuleReason = "name"
	// RuleReasonKindOrDeny は、ルールに kind と deny のどちらもないか、両方あること。
	RuleReasonKindOrDeny RuleReason = "kind-or-deny"
	// RuleReasonKind は、kind が layer-order か has-test でないこと。
	RuleReasonKind RuleReason = "kind"
	// RuleReasonNoLayers は、kind: layer-order のルールがあるのに、layers がないこと。
	RuleReasonNoLayers RuleReason = "no-layers"
	// RuleReasonDeny は、deny が A -> B の形でないこと。
	RuleReasonDeny RuleReason = "deny"
	// RuleReasonFolder は、フォルダの書き方が違うこと。
	RuleReasonFolder RuleReason = "folder"
)

// IsRuleFolder は、s が、atlas.yml に書けるフォルダであること。リポジトリの一番上から / で区切ったフォルダで、
// Go の import path に使えるものに限る。使えないフォルダのパッケージは import できない。
// 決まりは golang.org/x/mod/module の CheckImportPath に合わせる。
func IsRuleFolder(s string) bool {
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
