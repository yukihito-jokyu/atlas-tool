package gosource

import (
	"cmp"
	"path/filepath"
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

// go は、取得できなかった依存を、フォルダのないパッケージとして返す。
func (r repository) findMissing(pkgs []*packages.Package, skip []string) []domain.Missing {
	var found []domain.Missing

	seen := map[string]bool{}

	for _, root := range pkgs {
		if isGeneratedMain(root) || isSkipped(r.folder(root), skip) {
			continue
		}

		from := r.moduleOf(packagePath(root))

		packages.Visit([]*packages.Package{root}, func(pkg *packages.Package) bool {
			if seen[pkg.ID] {
				return false
			}

			seen[pkg.ID] = true
			if pkg.Dir == "" && len(pkg.Errors) > 0 && r.isDependency(pkg.ID) && !isMisused(pkg.Errors[0].Msg) {
				found = append(found, r.newMissing(pkg.ID, pkg.Errors[0].Msg, from))
			}

			return true
		}, nil)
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

// go.mod に書かれた依存のうち、名前の頭が path に最も長く合うものを返す。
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

// 取得とは別の、import の書き方か、モジュールの選び方の誤り。
func isMisused(msg string) bool {
	return strings.HasPrefix(msg, "malformed import path ") ||
		strings.HasPrefix(msg, "can only use path@version ") ||
		strings.HasPrefix(msg, "ambiguous import: ")
}

// msg には proxy の URL や手元のパスが入るので、直し方を選ぶためにだけ使う。
func (r repository) newMissing(path, msg string, from module) domain.Missing {
	if file := r.brokenReplace(r.provider(path)); file != "" {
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

	for _, m := range r.modules {
		for _, required := range m.require {
			isRequired = isRequired || contains(required.Path, path)

			// 版が違うモジュールのフォルダで打っても、go の求める版は取得されない。
			if strings.HasPrefix(msg, required.Path+"@"+required.Version+":") {
				stopped = m
			}
		}
	}

	switch {
	// 効いている go.work の use にないフォルダでは、go mod download は、そのモジュールの依存を取得しない。
	case !isRequired || r.work.file != "" && !r.work.uses(stopped.dir):
		return tidy, stopped
	// モジュールをつなぐと、go は、1 つのときには読まない依存の依存の go.mod も読む。
	case len(r.modules) > 1:
		return downloadAll, stopped
	default:
		return download, stopped
	}
}

// go は、go.work に同じモジュールの replace があれば、go.mod のものを使わない。
func (r repository) brokenReplace(name string) string {
	for _, to := range r.work.replace {
		if to.Old.Path == name {
			if to.isBroken() {
				return relativeName(r.root, r.work.file)
			}

			return ""
		}
	}

	for _, m := range r.modules {
		for _, to := range m.replace {
			if to.Old.Path == name && to.isBroken() {
				return goModFile(r.root, m.dir)
			}
		}
	}

	return ""
}

func (r replacement) isBroken() bool {
	return r.New.Version == "" && !exists(filepath.Join(r.New.Path, "go.mod"))
}
