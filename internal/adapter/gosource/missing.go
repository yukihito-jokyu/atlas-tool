package gosource

import (
	"cmp"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/tools/go/packages"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

const (
	tidy        = "go mod tidy"
	download    = "go mod download"
	downloadAll = "go mod download all"
)

var namedVersion = regexp.MustCompile(`(\S+)@(v[^\s:]+)`)

// go は、取得できなかった依存を、フォルダのないパッケージとして返す。
func (r repository) findMissing(pkgs []*packages.Package, skip []string) []domain.Missing {
	var found []domain.Missing

	seen := map[string]bool{}

	var visit func(pkg *packages.Package, from module)

	visit = func(pkg *packages.Package, from module) {
		if seen[pkg.ID] {
			return
		}

		seen[pkg.ID] = true

		// 直すのは、依存を使っているモジュール。外の依存の先で足りないときは、その外の依存を使っているモジュール。
		if pkg.Module != nil && pkg.Module.Main {
			from = r.moduleOf(pkg.Module.Path)
		}

		if pkg.Dir == "" && len(pkg.Errors) > 0 && r.isDependency(pkg.ID) && !isMisused(pkg.Errors[0].Msg) {
			found = append(found, r.newMissing(pkg.ID, pkg.Errors[0].Msg, from))
		}

		for _, name := range slices.Sorted(maps.Keys(pkg.Imports)) {
			visit(pkg.Imports[name], from)
		}
	}

	for _, root := range pkgs {
		if !isGeneratedMain(root) && !isSkipped(r.folder(root), skip) {
			visit(root, module{})
		}
	}

	slices.SortFunc(found, func(x, y domain.Missing) int { return cmp.Compare(x.Package, y.Package) })

	return found
}

func (r repository) moduleOf(path string) module {
	var in module

	for _, m := range r.modules {
		if contains(m.path, path) && len(m.path) > len(in.path) {
			in = m
		}
	}

	return in
}

func contains(module, path string) bool {
	return strings.HasPrefix(path+"/", module+"/")
}

// go は、リポジトリの中にないパッケージと、require のない依存を、同じ文で知らせる。
func (r repository) isDependency(path string) bool {
	own := r.moduleOf(path).path
	if len(r.provider(path)) > len(own) {
		return true
	}

	// go は、最初の要素に点のない名前を、標準ライブラリのものとして扱う。
	first, _, _ := strings.Cut(path, "/")

	return own == "" && strings.Contains(first, ".") && !strings.HasPrefix(first, ".")
}

func (r repository) provider(path string) string {
	longest := ""

	for _, m := range r.modules {
		for _, name := range m.dependencies() {
			if contains(name, path) && len(name) > len(longest) {
				longest = name
			}
		}
	}

	return longest
}

func (m module) dependencies() []string {
	var names []string
	for _, r := range m.require {
		names = append(names, r.Path)
	}

	for _, r := range m.replace {
		names = append(names, r.Old.Path)
	}

	return names
}

func isMisused(msg string) bool {
	return strings.HasPrefix(msg, "malformed import path ") ||
		strings.HasPrefix(msg, "can only use path@version ") ||
		strings.HasPrefix(msg, "ambiguous import: ")
}

// msg には proxy の URL や手元のパスが入るので、直し方を選ぶためにだけ使う。
func (r repository) newMissing(path, msg string, from module) domain.Missing {
	if file := r.brokenReplace(path, msg); file != "" {
		return domain.Missing{Package: path, File: file}
	}

	missing := domain.Missing{Package: path, Command: tidy, File: goModFile(r.root, from.dir)}

	if strings.Contains(msg, "-mod=vendor") {
		missing.Command += " && go mod vendor"
		if r.work.file != "" {
			missing.Command = tidy + " && go work vendor"
		}

		return missing
	}

	if strings.Contains(msg, "cannot find module providing package") || strings.Contains(msg, "missing go.sum entry") {
		return missing
	}

	command, at := r.fetchCommand(path, msg, from)

	return domain.Missing{Package: path, Command: command, File: goModFile(r.root, at.dir)}
}

func (r repository) fetchCommand(path, msg string, from module) (string, module) {
	isRequired, stopped := false, from

	// 依存の依存を取得できないときも、最初に出る名前と版は、モジュールが求める依存のもの。
	named := namedVersion.FindString(msg)

	for _, m := range r.modules {
		for _, required := range m.require {
			isRequired = isRequired || contains(required.Path, path)

			// 版が違うモジュールのフォルダで打っても、go の求める版は取得されない。
			if required.Path+"@"+required.Version == named {
				stopped = m
			}
		}
	}

	switch {
	// 効いている go.work の use にないフォルダでは、go mod download は、そのモジュールの依存を取得しない。
	case !isRequired || r.work.file != "" && !r.work.uses(stopped.dir):
		return tidy, stopped
	// 同じ依存の版がモジュールどうしで違うと、go は、1 つのときには読まない依存の依存の go.mod も読む。
	case len(r.modules) > 1:
		return downloadAll, stopped
	default:
		return download, stopped
	}
}

// 使う版は、依存の依存が決めることがあり、go の出した文にしか書かれない。
// ほかのモジュールが求める版の replace の先がないときは、文に書かれないまま、コマンドが失敗する。
func (r repository) brokenReplace(path, msg string) string {
	var used []moduleVersion
	for _, named := range namedVersion.FindAllStringSubmatch(msg, -1) {
		used = append(used, moduleVersion{Path: named[1], Version: named[2]})
	}

	name := r.provider(path)

	for _, m := range r.modules {
		for _, required := range m.require {
			if required.Path == name {
				used = append(used, required)
			}
		}
	}

	for _, dependency := range used {
		if to, file := r.findReplace(dependency); file != "" && to.isBroken() {
			return file
		}
	}

	return ""
}

func (r repository) findReplace(of moduleVersion) (replacement, string) {
	if to, ok := choose(r.work.replace, of); ok {
		return to, relativeName(r.root, r.work.file)
	}

	var found replacement

	file := ""

	modules := slices.Clone(r.modules)
	if r.work.isKept {
		slices.SortFunc(modules, func(x, y module) int {
			return cmp.Compare(slices.Index(r.work.use, x.dir), slices.Index(r.work.use, y.dir))
		})
	}

	// go は、go.mod どうしの replace が違っても止まらないとき、go.work の use の並びで、後のモジュールのものを使う。
	for _, m := range modules {
		if to, ok := choose(m.replace, of); ok {
			found, file = to, goModFile(r.root, m.dir)
		}
	}

	return found, file
}

func choose(replaces []replacement, of moduleVersion) (replacement, bool) {
	for _, old := range []moduleVersion{of, {Path: of.Path}} {
		for _, to := range replaces {
			if to.Old == old {
				return to, true
			}
		}
	}

	return replacement{}, false
}

func (r replacement) isBroken() bool {
	return r.New.Version == "" && !exists(filepath.Join(r.New.Path, "go.mod"))
}
