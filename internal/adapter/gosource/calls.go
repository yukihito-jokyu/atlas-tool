package gosource

import (
	"cmp"
	"go/ast"
	"go/token"
	"go/types"
	"slices"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

type body struct {
	src    source
	info   *types.Info
	decl   *ast.FuncDecl
	caller string
}

type mention struct {
	pos  token.Pos
	kind domain.CallKind
	fn   *types.Func
	// go/ssa は、呼び出しの位置を開き括弧にする。
	call token.Pos
}

func (c *collector) addCalls(found targets) {
	for _, b := range c.bodies {
		order := 1

		for _, m := range b.mentions() {
			call := domain.Call{Caller: b.caller, File: b.src.file, Line: b.src.line(m.pos), Order: order, Kind: m.kind}
			if m.fn != nil && isAbstract(m.fn) {
				call.Via = m.fn.Origin().FullName()
			}

			callees := found.of(m)
			for _, callee := range callees {
				call.Callee = callee
				c.analysis.Calls = append(c.analysis.Calls, call)
			}

			if len(callees) > 0 {
				order++
			}
		}
	}
}

func (b body) mentions() []mention {
	var found []mention

	if b.decl.Body == nil {
		return nil
	}

	for node := range ast.Preorder(b.decl.Body) {
		switch node := node.(type) {
		case *ast.CallExpr:
			found = append(found, b.newCall(node))

			for _, arg := range node.Args {
				if name, fn := b.function(arg); fn != nil {
					found = append(found, mention{pos: name.Pos(), kind: domain.CallPassed, fn: fn})
				}
			}

		case *ast.RangeStmt:
			if name, fn := b.function(node.X); fn != nil && !isAbstract(fn) {
				found = append(found, mention{pos: name.Pos(), kind: domain.CallDirect, fn: fn})
			}
		}
	}

	slices.SortStableFunc(found, func(x, y mention) int { return cmp.Compare(x.pos, y.pos) })

	return found
}

func (b body) newCall(call *ast.CallExpr) mention {
	m := mention{pos: call.Lparen, kind: domain.CallFuncValue, call: call.Lparen}

	name, fn := b.function(call.Fun)
	if name != nil {
		m.pos = name.Pos()
	}

	if fn != nil {
		m.fn = fn
		m.kind = domain.CallDirect

		if isAbstract(fn) {
			m.kind = domain.CallInterface
		}
	}

	return m
}

func (b body) function(expr ast.Expr) (*ast.Ident, *types.Func) {
	switch expr := ast.Unparen(expr).(type) {
	case *ast.Ident:
		fn, _ := b.info.Uses[expr].(*types.Func)

		return expr, fn

	case *ast.SelectorExpr:
		return b.function(expr.Sel)
	case *ast.IndexExpr:
		return b.function(expr.X)
	case *ast.IndexListExpr:
		return b.function(expr.X)
	default:
		return nil, nil
	}
}

func isAbstract(fn *types.Func) bool {
	recv := fn.Signature().Recv()

	return recv != nil && types.IsInterface(recv.Type())
}
