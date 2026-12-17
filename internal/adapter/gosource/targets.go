package gosource

import (
	"go/ast"
	"go/token"
	"go/types"
	"maps"
	"slices"

	"golang.org/x/tools/go/callgraph"
	"golang.org/x/tools/go/callgraph/vta"
	"golang.org/x/tools/go/packages"
	"golang.org/x/tools/go/ssa"
	"golang.org/x/tools/go/ssa/ssautil"
)

type targets struct {
	fset  *token.FileSet
	files map[string]string
	sites map[token.Position]map[string]bool
}

func findTargets(pkgs []*packages.Package, files map[string]string) targets {
	t := targets{files: files, sites: map[token.Position]map[string]bool{}}
	if len(pkgs) == 0 {
		return t
	}

	t.fset = pkgs[0].Fset

	graph := newCallGraph(pkgs)
	for _, node := range graph.Nodes {
		for _, edge := range node.Out {
			t.add(edge.Site.Common().Pos(), edge.Callee)
		}

		for _, block := range node.Func.Blocks {
			for _, instr := range block.Instrs {
				if pos, fn := methodValue(instr); graph.Nodes[fn] != nil {
					t.add(pos, graph.Nodes[fn])
				}
			}
		}
	}

	return t
}

func methodValue(instr ssa.Instruction) (token.Pos, *ssa.Function) {
	ref, ok := instr.(*ssa.DebugRef)
	if !ok {
		return token.NoPos, nil
	}

	selector, ok := ref.Expr.(*ast.SelectorExpr)
	if !ok {
		return token.NoPos, nil
	}

	value := ref.X
	if closure, ok := value.(*ssa.MakeClosure); ok {
		value = closure.Fn
	}

	fn, _ := value.(*ssa.Function)

	return selector.Sel.Pos(), fn
}

func (t targets) of(m mention) []string {
	switch {
	case m.fn == nil || isAbstract(m.fn):
		at, _ := t.locate(m.site)

		return slices.Sorted(maps.Keys(t.sites[at]))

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

func (t targets) add(pos token.Pos, node *callgraph.Node) {
	at, ok := t.locate(pos)
	if !ok {
		return
	}

	if t.sites[at] == nil {
		t.sites[at] = map[string]bool{}
	}

	t.follow(node, t.sites[at], map[*callgraph.Node]bool{})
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

func newCallGraph(pkgs []*packages.Package) *callgraph.Graph {
	var graph *callgraph.Graph

	isIllTyped := func(pkg *packages.Package) bool { return pkg.IllTyped }
	if slices.ContainsFunc(pkgs, isIllTyped) && survives(func() {
		funcs := buildFunctions(pkgs, ssa.BuildSerially, func(pkg *packages.Package) bool {
			return !pkg.IllTyped || canBuild(pkg)
		})

		if !survives(func() { graph = resolve(funcs) }) {
			maps.DeleteFunc(funcs, func(fn *ssa.Function, _ bool) bool { return hasMissingType(fn) })

			graph = resolve(funcs)
		}
	}) {
		return graph
	}

	return resolve(buildFunctions(pkgs, 0, func(pkg *packages.Package) bool { return !pkg.IllTyped }))
}

func canBuild(pkg *packages.Package) bool {
	only := func(p *packages.Package) bool { return p == pkg }

	return !isBroken(pkg) && survives(func() {
		buildFunctions([]*packages.Package{pkg}, ssa.BuildSerially, only)
	})
}

func hasMissingType(fn *ssa.Function) bool {
	return slices.ContainsFunc(fn.Blocks, func(block *ssa.BasicBlock) bool {
		return slices.ContainsFunc(block.Instrs, func(instr ssa.Instruction) bool {
			value, ok := instr.(ssa.Value)

			return ok && (value.Type() == nil || value.Type() == types.Typ[types.Invalid])
		})
	})
}

// go/ssa と vta は、型の欠けた式があると panic する。ほかの goroutine の panic は受け取れないので、build は並行に作らない。
func survives(build func()) bool {
	survived := false

	func() {
		defer func() { survived = recover() == nil }()

		build()
	}()

	return survived
}

func buildFunctions(
	pkgs []*packages.Package, mode ssa.BuilderMode, hasBody func(*packages.Package) bool,
) map[*ssa.Function]bool {
	prog := ssa.NewProgram(pkgs[0].Fset, ssa.InstantiateGenerics|mode)

	packages.Visit(pkgs, nil, func(pkg *packages.Package) {
		if hasBody(pkg) {
			prog.CreatePackage(pkg.Types, pkg.Syntax, pkg.TypesInfo, true).SetDebugMode(slices.Contains(pkgs, pkg))
		} else {
			prog.CreatePackage(pkg.Types, nil, nil, true)
		}
	})

	prog.Build()

	return ssautil.AllFunctions(prog)
}

// 1 回目は、interface 越しの呼び出しが、同じメソッドを持つ型のすべてにつながるとみなすので、2 回目で絞る。
func resolve(funcs map[*ssa.Function]bool) *callgraph.Graph {
	return vta.CallGraph(funcs, vta.CallGraph(funcs, nil))
}
