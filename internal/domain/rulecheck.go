package domain

import (
	"cmp"
	"maps"
	"path"
	"slices"
	"strings"
)

// RuleResult は、atlas.yml のルール 1 つを確かめた結果（RUL-02）。
type RuleResult struct {
	Rule Rule
	// Unchecked は、テストを解析しなかったので、kind: has-test のルールを確かめなかったこと。
	Unchecked bool
	// Checked は、確かめたものの数で、守れているときの理由に出す（RUL-03）。import のルールでは、確かめた import を
	// パッケージの組ごとに 1 つにして数え、kind: has-test では、パッケージを数える。
	Checked int
	// Matched は、deny のルールで、From に当たる読めたパッケージの数。0 なら、From の書き損じかもしれないと画面に出す。
	Matched int
	// Used は、deny のルールで、From に当たるパッケージが import したパッケージ。Dir の順に、重ねずに並べる。
	Used []Package
	// Violations は、import の違反なら File、Line の順に、テストがない違反なら Package の Dir の順に並べる。
	Violations []RuleViolation
}

// RuleViolation は、ルールの違反の 1 つ。
type RuleViolation struct {
	// Package は、import を書いたパッケージか、テストのないパッケージ。
	Package Package
	// Imported は、import したパッケージ。読めなかったパッケージでは、Analysis の Packages になく、Dir は unreadableDir で決める。
	// テストがない違反では空にする。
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
			results[i].Checked = len(importedBy(imports, func(from, to Package) bool {
				_, ok := layerOf[from.Dir]
				_, found := layerOf[to.Dir]

				return ok && found
			}))
			results[i].Violations = violationsOf(imports, func(from, to Package) bool {
				fromLayer, ok := layerOf[from.Dir]
				toLayer, found := layerOf[to.Dir]

				return ok && found && fromLayer > toLayer
			})

		case RuleDeny:
			pairs := importedBy(imports, func(from, _ Package) bool { return rule.Deny.From.matches(from.Dir) })
			results[i].Checked = len(pairs)
			results[i].Matched = countMatched(a.Packages, rule.Deny.From)
			results[i].Used = usedPackages(pairs)
			results[i].Violations = violationsOf(imports, func(from, to Package) bool {
				return rule.Deny.From.matches(from.Dir) && rule.Deny.To.matches(to.Dir)
			})

		case RuleHasTest:
			if a.Condition.SkipTests {
				results[i].Unchecked = true
			} else {
				results[i].Checked = len(a.Packages)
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

// countMatched は、packages のうち、Dir が p に当たるものの数を返す。
func countMatched(packages []Package, p FolderPattern) int {
	n := 0

	for _, pkg := range packages {
		if p.matches(pkg.Dir) {
			n++
		}
	}

	return n
}

// packageImportLines は、テスト以外のファイルの、解析したリポジトリのパッケージへの import を、File、Line の順に返す。
// つながりのパッケージの図（PackageMapOf）と同じく、テストのファイルの import は入れない。
// 読めなかったパッケージへの import も入れ、読めなかったパッケージからの import は、解析の結果にないので入れない。
// 解析しないフォルダのパッケージへの import は、読めたパッケージが解析の結果にないのにそろえて、読めなくても入れない。
func packageImportLines(a *Analysis) []RuleViolation {
	byPath := map[string]Package{}
	for _, pkg := range a.Packages {
		byPath[pkg.Path] = pkg
	}

	imported := maps.Clone(byPath)

	for _, u := range a.Unreadable {
		if dir, ok := unreadableDir(u, a.Packages); ok && !u.Test && !u.Skipped {
			imported[u.Package] = Package{Path: u.Package, Dir: dir}
		}
	}

	packageOf := map[string]string{}
	for _, f := range a.Files {
		packageOf[f.Path] = f.Package
	}

	var lines []RuleViolation

	for _, imp := range a.Imports {
		from, ok := byPath[packageOf[imp.File]]
		to, found := imported[imp.Package]

		if ok && found && !isTestFile(imp.File) {
			lines = append(lines, RuleViolation{Package: from, Imported: to, File: imp.File, Line: imp.Line})
		}
	}

	slices.SortFunc(lines, func(x, y RuleViolation) int {
		return cmp.Or(cmp.Compare(x.File, y.File), cmp.Compare(x.Line, y.Line))
	})

	return lines
}

// unreadableDir は、読めなかったパッケージ u のフォルダを返す。誤りのファイルがわかれば、そのフォルダにする。
// わからなければ、Path の頭が名前の区切りで最も長く u と合う読めたパッケージの隣に置く。
// 合う頭から後ろの名前でフォルダが終わらないパッケージは、フォルダの決め手にしない。
func unreadableDir(u Unreadable, readable []Package) (string, bool) {
	if u.File != "" {
		return path.Dir(u.File), true
	}

	dir, longest := "", 0

	for _, pkg := range readable {
		head := commonHead(pkg.Path, u.Package)
		if len(head) <= longest {
			continue
		}

		if base, ok := folderAbove(pkg.Dir, strings.TrimPrefix(strings.TrimPrefix(pkg.Path, head), "/")); ok {
			dir, longest = path.Join(base, strings.TrimPrefix(u.Package, head)), len(head)
		}
	}

	return dir, longest > 0
}

// commonHead は、x と y の頭で、/ で区切った名前が同じ所までを返す。
func commonHead(x, y string) string {
	xs, ys := strings.Split(x, "/"), strings.Split(y, "/")

	n := 0
	for n < len(xs) && n < len(ys) && xs[n] == ys[n] {
		n++
	}

	return strings.Join(xs[:n], "/")
}

// folderAbove は、dir が tail の名前で終わるとき、tail を除いたフォルダを返す。
func folderAbove(dir, tail string) (string, bool) {
	switch {
	case tail == "":
		return dir, true
	case dir == tail:
		return ".", true
	case strings.HasSuffix(dir, "/"+tail):
		return strings.TrimSuffix(dir, "/"+tail), true
	default:
		return "", false
	}
}

// importedBy は、imports のうち checks に当たるものを、パッケージの組ごとに 1 つにして返す。
func importedBy(imports []RuleViolation, checks func(from, to Package) bool) map[[2]string]Package {
	pairs := map[[2]string]Package{}

	for _, imp := range imports {
		if checks(imp.Package, imp.Imported) {
			pairs[[2]string{imp.Package.Path, imp.Imported.Path}] = imp.Imported
		}
	}

	return pairs
}

// usedPackages は、pairs の import したパッケージを、Dir の順に、重ねずに返す。
func usedPackages(pairs map[[2]string]Package) []Package {
	var used []Package

	for _, pkg := range pairs {
		if !slices.Contains(used, pkg) {
			used = append(used, pkg)
		}
	}

	slices.SortFunc(
		used,
		func(x, y Package) int { return cmp.Or(cmp.Compare(x.Dir, y.Dir), cmp.Compare(x.Path, y.Path)) },
	)

	return used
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
// テストだけが読めなかったパッケージと、テストのファイルがビルドの条件で外れたパッケージは、
// テストのファイルが Files に入らないが、テストのファイルはあるので、違反にしない。
func untestedPackages(a *Analysis) []RuleViolation {
	tested := map[string]bool{}

	for _, f := range a.Files {
		if f.IsTest() {
			tested[f.Package] = true
		}
	}

	for _, f := range a.ExcludedTests {
		tested[f.Package] = true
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
