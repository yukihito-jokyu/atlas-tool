package gosource

import (
	"go/token"
	"go/types"
	"maps"
	"slices"
	"strings"

	"golang.org/x/tools/go/callgraph"
	"golang.org/x/tools/go/callgraph/vta"
	"golang.org/x/tools/go/packages"
	"golang.org/x/tools/go/ssa"
	"golang.org/x/tools/go/ssa/ssautil"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

type targets struct {
	fset  *token.FileSet
	files map[string]string
	// go/packages は同じファイルを 2 つのパッケージで返すことがあるので、鍵は Filename と Offset だけにして合わせる。
	sites map[token.Position]map[string]bool
	// go/ssa は、値にした interface のメソッドを、書かれた場所ごとではなく、メソッドごとに 1 つの関数にする。
	values map[string]map[string]bool
}

func findTargets(pkgs []*packages.Package, files map[string]string) targets {
	t := targets{files: files, sites: map[token.Position]map[string]bool{}, values: map[string]map[string]bool{}}
	if len(pkgs) == 0 {
		return t
	}

	t.fset = pkgs[0].Fset

	for _, node := range resolve(buildFunctions(pkgs)).Nodes {
		for _, edge := range node.Out {
			if at, ok := t.locate(edge.Site.Common().Pos()); ok {
				addTargets(t, t.sites, at, edge.Callee)
			}
		}

		if fn, ok := node.Func.Object().(*types.Func); ok && isAbstract(fn) && isMethodValue(node.Func) {
			addTargets(t, t.values, fn.Origin().FullName(), node)
		}
	}

	return t
}

func (t targets) of(m mention) []string {
	switch {
	case m.fn == nil || m.kind == domain.CallInterface:
		at, _ := t.locate(m.call)

		return slices.Sorted(maps.Keys(t.sites[at]))

	case isAbstract(m.fn):
		return slices.Sorted(maps.Keys(t.values[m.fn.Origin().FullName()]))
	case t.isInside(m.fn):
		return []string{m.fn.Origin().FullName()}
	default:
		return nil
	}
}

func (t targets) locate(pos token.Pos) (token.Position, bool) {
	file := t.fset.File(pos)
	if file == nil {
		return token.Position{}, false
	}

	name, _ := locate(file, t.files)

	return token.Position{Filename: name, Offset: file.Offset(pos)}, name != ""
}

func (t targets) isInside(fn *types.Func) bool {
	_, ok := t.locate(fn.Origin().Pos())

	return ok
}

func addTargets[K comparable](t targets, into map[K]map[string]bool, key K, node *callgraph.Node) {
	if into[key] == nil {
		into[key] = map[string]bool{}
	}

	t.follow(node, into[key], map[*callgraph.Node]bool{})
}

// go/ssa は、埋め込んだ interface のメソッドなどを呼ぶ関数を自動で作るので、その先の本物の関数まで進む。
func (t targets) follow(node *callgraph.Node, found map[string]bool, seen map[*callgraph.Node]bool) {
	fn, ok := node.Func.Object().(*types.Func)
	if !ok || seen[node] {
		return
	}

	seen[node] = true

	if !isAbstract(fn) {
		if t.isInside(fn) {
			found[fn.Origin().FullName()] = true
		}

		return
	}

	for _, edge := range node.Out {
		t.follow(edge.Callee, found, seen)
	}
}

func isMethodValue(fn *ssa.Function) bool {
	return strings.HasSuffix(fn.Name(), "$bound") || strings.HasSuffix(fn.Name(), "$thunk")
}

func buildFunctions(pkgs []*packages.Package) map[*ssa.Function]bool {
	prog := ssa.NewProgram(pkgs[0].Fset, ssa.InstantiateGenerics)

	packages.Visit(pkgs, nil, func(pkg *packages.Package) {
		if pkg.IllTyped {
			prog.CreatePackage(pkg.Types, nil, nil, true)
		} else {
			prog.CreatePackage(pkg.Types, pkg.Syntax, pkg.TypesInfo, true)
		}
	})

	prog.Build()

	return ssautil.AllFunctions(prog)
}

// 1 回目は、interface 越しの呼び出しが、同じメソッドを持つ型のすべてにつながるとみなすので、2 回目で絞る。
func resolve(funcs map[*ssa.Function]bool) *callgraph.Graph {
	return vta.CallGraph(funcs, vta.CallGraph(funcs, nil))
}
