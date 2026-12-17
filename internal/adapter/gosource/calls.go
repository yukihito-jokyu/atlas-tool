package gosource

import (
	"cmp"
	"go/ast"
	"go/token"
	"go/types"
	"slices"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// cgo を使うファイルでは、decl は元のファイルの構文木、typed は cgo が書き換えた写しの構文木で、型の情報は typed にだけある。
type body struct {
	src    source
	info   *types.Info
	decl   *ast.FuncDecl
	typed  *ast.FuncDecl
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
			call := domain.Call{Caller: b.caller, File: b.src.file, Line: b.line(m.pos), Order: order, Kind: m.kind}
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

	if b.typed.Body == nil {
		return nil
	}

	for node := range ast.Preorder(b.typed.Body) {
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

// cgo が書き換えた写しは、行が元のファイルとずれるので、pos までに出てきた最後の名前を、何番目に出てくるかで元のファイルから探す。
func (b body) line(pos token.Pos) int {
	if b.decl == b.typed {
		return b.src.line(pos)
	}

	var last *ast.Ident

	count := map[string]int{}

	for _, name := range namesIn(b.typed) {
		if name.Pos() > pos {
			break
		}

		last = name
		count[name.Name]++
	}

	for _, name := range namesIn(b.decl) {
		count[name.Name]--
		if name.Name == last.Name && count[name.Name] == 0 {
			return b.src.line(name.Pos())
		}
	}

	return b.src.line(b.decl.Pos())
}

// cgo は C.name を別の名前に書き換えるので、除く。
func namesIn(decl *ast.FuncDecl) []*ast.Ident {
	var found []*ast.Ident

	ast.Inspect(decl, func(node ast.Node) bool {
		if selector, ok := node.(*ast.SelectorExpr); ok && types.ExprString(selector.X) == "C" {
			return false
		}

		if name, ok := node.(*ast.Ident); ok {
			found = append(found, name)
		}

		return true
	})

	return found
}

func isAbstract(fn *types.Func) bool {
	recv := fn.Signature().Recv()

	return recv != nil && types.IsInterface(recv.Type())
}
