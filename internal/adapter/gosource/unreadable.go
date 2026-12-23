package gosource

import (
	"cmp"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/tools/go/packages"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

type repository struct {
	root string
	// go を動かすフォルダ。go の出す場所は、ここからの相対パスになることがある。
	dir      string
	modules  []module
	packages map[string]bool
	work     workspace
	// tests は、テストのファイルも読むこと。
	tests bool
}

func (r repository) splitUnreadable(
	pkgs []*packages.Package, skip []string,
) ([]*packages.Package, []domain.Unreadable) {
	pkgs = slices.DeleteFunc(pkgs, isGeneratedMain)
	r.dropTestErrors(pkgs)

	isOut := func(pkg *packages.Package) bool { return isSkipped(r.folder(pkg), skip) }

	imported := map[string]bool{}

	for _, pkg := range pkgs {
		r.packages[packagePath(pkg)] = true

		if isOut(pkg) {
			continue
		}

		for _, imp := range pkg.Imports {
			imported[imp.PkgPath] = true
		}
	}

	var found []domain.Unreadable

	for _, pkg := range pkgs {
		isUsed := pkg.ForTest == "" && isBroken(pkg) && imported[packagePath(pkg)]
		if len(pkg.Errors) > 0 && (!isOut(pkg) || isUsed) {
			found = append(found, r.newUnreadable(pkg))
		}
	}

	found = onePerPackage(found)
	broken := map[string]bool{}

	for _, u := range found {
		broken[u.Package] = !u.Test
	}

	return slices.DeleteFunc(pkgs, func(pkg *packages.Package) bool {
		return isOut(pkg) || isBroken(pkg) || broken[packagePath(pkg)]
	}), found
}

// テストを読まなくても、go list は壊れたテストのファイルの誤りを本体に入れるので、読まないファイルの誤りとして除く。
func (r repository) dropTestErrors(pkgs []*packages.Package) {
	if r.tests {
		return
	}

	for _, pkg := range pkgs {
		pkg.Errors = slices.DeleteFunc(pkg.Errors, func(e packages.Error) bool {
			return e.Kind == packages.ListError && isInTestFile(e)
		})
	}
}

// go が自動で作るテストの main は、ファイルがビルドのキャッシュにある。
func isGeneratedMain(pkg *packages.Package) bool {
	return len(pkg.GoFiles) > 0 && filepath.Dir(pkg.GoFiles[0]) != pkg.Dir
}

// import のパスにできない名前のフォルダでは、Dir が空で、PkgPath は空白から後ろが欠ける。
func packagePath(pkg *packages.Package) string {
	switch {
	case pkg.Dir == "":
		return pkg.ID
	case pkg.PkgPath == pkg.ForTest+"_test":
		return pkg.ForTest
	default:
		return pkg.PkgPath
	}
}

func (r repository) folder(pkg *packages.Package) string {
	if pkg.Dir != "" {
		return fromRoot(r.root, pkg.Dir)
	}

	// go/packages は、Dir が空のパッケージにモジュールを付けないので、名前の頭が最も長く合うモジュールから求める。
	in := r.moduleOf(pkg.ID)

	return fromRoot(r.root, in.dir) + strings.TrimPrefix(pkg.ID, in.path)
}

// go list は、テストのファイルの誤りを、本体の Errors にも入れる。
func isBroken(pkg *packages.Package) bool {
	return slices.ContainsFunc(pkg.Errors, func(e packages.Error) bool {
		return pkg.ForTest != "" || e.Kind != packages.ListError || !isInTestFile(e)
	})
}

// go list は、場所を文にだけ書くことがある。文にはコードに書かれた名前も入るので、go がファイルを書く所だけを見る。
func isInTestFile(e packages.Error) bool {
	if name, _, ok := strings.Cut(cmp.Or(e.Pos, e.Msg), ".go:"); ok || e.Pos != "" {
		return strings.HasSuffix(name, "_test")
	}

	return strings.HasPrefix(e.Msg, "use of cgo in test ") ||
		strings.HasPrefix(e.Msg, "found packages ") && strings.Contains(e.Msg, "_test.go)")
}

func onePerPackage(found []domain.Unreadable) []domain.Unreadable {
	slices.SortStableFunc(found, func(x, y domain.Unreadable) int {
		return cmp.Or(
			cmp.Compare(x.Package, y.Package),
			cmp.Compare(strconv.FormatBool(x.Test), strconv.FormatBool(y.Test)),
			cmp.Compare(slices.Index(reasons(), x.Reason), slices.Index(reasons(), y.Reason)),
		)
	})

	return slices.CompactFunc(found, func(x, y domain.Unreadable) bool { return x.Package == y.Package })
}

func reasons() []domain.Reason {
	return []domain.Reason{domain.ReasonSyntax, domain.ReasonType, domain.ReasonList}
}

func reasonOf(e packages.Error) domain.Reason {
	switch e.Kind {
	case packages.ParseError:
		return domain.ReasonSyntax
	case packages.TypeError:
		return domain.ReasonType
	default:
		return domain.ReasonList
	}
}

func mainReason(pkg *packages.Package) domain.Reason {
	return reasonOf(slices.MinFunc(pkg.Errors, func(x, y packages.Error) int {
		return cmp.Compare(slices.Index(reasons(), reasonOf(x)), slices.Index(reasons(), reasonOf(y)))
	}))
}

func (r repository) newUnreadable(pkg *packages.Package) domain.Unreadable {
	path := packagePath(pkg)
	u := domain.Unreadable{Package: path, Test: pkg.ForTest != "" || !isBroken(pkg), Reason: mainReason(pkg)}

	if u.Reason == domain.ReasonType {
		u.Cause = r.cause(pkg, path, map[string]bool{})
	}

	for _, e := range pkg.Errors {
		if reasonOf(e) != u.Reason {
			continue
		}

		if u.File, u.Line = r.place(pkg, e.Pos); u.File != "" {
			break
		}
	}

	return u
}

func (r repository) cause(pkg *packages.Package, self string, seen map[string]bool) string {
	for _, name := range slices.Sorted(maps.Keys(pkg.Imports)) {
		imp := pkg.Imports[name]

		path := packagePath(imp)
		if !r.packages[path] || seen[imp.ID] {
			continue
		}

		seen[imp.ID] = true
		broken := path != self && isBroken(imp)

		if !broken || mainReason(imp) == domain.ReasonType {
			if cause := r.cause(imp, self, seen); cause != "" {
				return cause
			}
		}

		if broken {
			return path
		}
	}

	return ""
}

// //line があると pos はコードに書かれた名前を指すので、パッケージにあるファイルだけを場所にする。
func (r repository) place(pkg *packages.Package, pos string) (string, int) {
	if !filepath.IsAbs(pos) {
		pos = filepath.Join(r.dir, pos)
	}

	for _, name := range pkg.GoFiles {
		rest, ok := strings.CutPrefix(pos, name+":")
		if !ok {
			continue
		}

		number, _, _ := strings.Cut(rest, ":")
		if line, err := strconv.Atoi(number); err == nil {
			return filepath.ToSlash(strings.TrimPrefix(name, r.root+string(filepath.Separator))), line
		}
	}

	return "", 0
}
