package domain

import (
	"cmp"
	"slices"
	"strings"
)

// RuleResult は、atlas.yml のルール 1 つを確かめた結果（RUL-02）。
type RuleResult struct {
	Rule Rule
	// Unchecked は、テストを解析しなかったので、kind: has-test のルールを確かめなかったこと。
	Unchecked bool
	// Violations は、import の違反なら File、Line の順に、テストがない違反なら Package の Dir の順に並べる。
	Violations []RuleViolation
}

// RuleViolation は、ルールの違反の 1 つ。
type RuleViolation struct {
	// Package は、import を書いたパッケージか、テストのないパッケージ。
	Package Package
	// Imported は、import したパッケージ。テストがない違反では空にする。
	Imported Package
	// File と Line は、import を書いた行。テストがない違反では、指す場所は Package の Dir で、File と Line は空と 0 にする。
	File string
	Line int
}

// CheckRules は、a が、file のルールを守っているかを、file の rules の順に返す（RUL-02、7 章）。
func CheckRules(a *Analysis, file RuleFile) []RuleResult {
	imports := packageImportLines(a)

	layerOf := map[string]int{}

	for i, layer := range file.Layers {
		for _, folder := range layer {
			layerOf[folder] = i
		}
	}

	results := make([]RuleResult, len(file.Rules))
	for i, rule := range file.Rules {
		results[i].Rule = rule

		switch rule.Kind {
		case RuleLayerOrder:
			results[i].Violations = violationsOf(imports, func(from, to Package) bool {
				fromLayer, ok := layerOf[from.Dir]
				toLayer, found := layerOf[to.Dir]

				return ok && found && fromLayer > toLayer
			})

		case RuleDeny:
			results[i].Violations = violationsOf(imports, func(from, to Package) bool {
				return rule.Deny.From.matches(from.Dir) && rule.Deny.To.matches(to.Dir)
			})

		case RuleHasTest:
			if a.Condition.SkipTests {
				results[i].Unchecked = true
			} else {
				results[i].Violations = untestedPackages(a)
			}
		}
	}

	return results
}

// matches は、dir が p に当たるかを返す。/* がなければそのフォルダだけに、/* があればその下のすべてのフォルダに当たる。
func (p FolderPattern) matches(dir string) bool {
	if p.Below {
		return strings.HasPrefix(dir, p.Folder+"/")
	}

	return dir == p.Folder
}

// packageImportLines は、テスト以外のファイルの、解析したリポジトリのパッケージへの import を、File、Line の順に返す。
// 外部テストパッケージは、確かめる相手を import する。テストのファイルを入れると、それが別のパッケージへの import に見えてしまう。
func packageImportLines(a *Analysis) []RuleViolation {
	byPath := map[string]Package{}
	for _, pkg := range a.Packages {
		byPath[pkg.Path] = pkg
	}

	packageOf := map[string]string{}
	for _, f := range a.Files {
		packageOf[f.Path] = f.Package
	}

	var lines []RuleViolation

	for _, imp := range a.Imports {
		from, ok := byPath[packageOf[imp.File]]
		to, found := byPath[imp.Package]

		if ok && found && !isTestFile(imp.File) {
			lines = append(lines, RuleViolation{Package: from, Imported: to, File: imp.File, Line: imp.Line})
		}
	}

	slices.SortFunc(lines, func(x, y RuleViolation) int {
		return cmp.Or(cmp.Compare(x.File, y.File), cmp.Compare(x.Line, y.Line))
	})

	return lines
}

func violationsOf(imports []RuleViolation, violates func(from, to Package) bool) []RuleViolation {
	var violations []RuleViolation

	for _, imp := range imports {
		if violates(imp.Package, imp.Imported) {
			violations = append(violations, imp)
		}
	}

	return violations
}

// untestedPackages は、テストのファイルが 1 つもないパッケージを、Dir の順に返す。
// テストだけが読めなかったパッケージは、テストのファイルが Files に入らないが、テストのファイルはあるので、違反にしない。
func untestedPackages(a *Analysis) []RuleViolation {
	tested := map[string]bool{}

	for _, f := range a.Files {
		if f.IsTest() {
			tested[f.Package] = true
		}
	}

	for _, u := range a.Unreadable {
		if u.Test {
			tested[u.Package] = true
		}
	}

	var violations []RuleViolation

	for _, pkg := range a.Packages {
		if !tested[pkg.Path] {
			violations = append(violations, RuleViolation{Package: pkg})
		}
	}

	slices.SortFunc(violations, func(x, y RuleViolation) int { return cmp.Compare(x.Package.Dir, y.Package.Dir) })

	return violations
}
