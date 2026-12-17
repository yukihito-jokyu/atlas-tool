package gosource

import (
	"cmp"
	"go/ast"
	"go/token"
	"go/types"
	"slices"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

type code struct {
	root ast.Node
	info *types.Info
}

// cgo を使うファイルでは、decl は元のファイルの構文木、typed は cgo が書き換えた写しの構文木で、型の情報は typed にだけある。
type body struct {
	code

	src    source
	decl   *ast.FuncDecl
	typed  *ast.FuncDecl
	caller string
}

type mention struct {
	pos  token.Pos
	kind domain.CallKind
	fn   *types.Func
	// 値として書いた変数の、宣言の位置。
	held token.Pos
	// 呼び出しは開き括弧、range に渡した関数は式の終わり、値にしたメソッドはその名前の位置。
	site token.Pos
}

func (c *collector) addCalls(found targets) {
	for _, b := range c.bodies {
		order := 1

		for _, m := range b.mentions() {
			call := domain.Call{Caller: b.caller, File: b.src.file, Line: b.line(m.pos), Order: order, Kind: m.kind}
			if m.fn != nil && isAbstract(m.fn) {
				call.Via = m.fn.Origin().FullName()
			}

			callees := c.callees(found, m)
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

// 囲む関数のない、パッケージの変数の初めの値に書いた関数は、変数の名前を書いた所につなげる。
func (c *collector) callees(found targets, m mention) []string {
	var names []string

	seen := map[token.Pos]bool{token.NoPos: true}
	mentions := []mention{m}

	for i := 0; i < len(mentions); i++ {
		names = append(names, found.of(mentions[i])...)

		held := mentions[i].held
		if value, ok := c.values[held]; ok && !seen[held] {
			mentions = append(mentions, value.mentions()...)
			seen[held] = true
		}
	}

	slices.Sort(names)

	return slices.Compact(names)
}

func (c code) mentions() []mention {
	var found []mention

	called := map[*ast.Ident]bool{}

	for node := range ast.Preorder(c.root) {
		switch node := node.(type) {
		case *ast.CallExpr:
			found = append(found, c.newCall(node.Fun, node.Lparen, called))
		case *ast.RangeStmt:
			found = append(found, c.newCall(node.X, node.X.End(), called))
		case *ast.Ident:
			m := mention{pos: node.Pos(), kind: domain.CallPassed, site: node.Pos()}

			switch object := c.info.Uses[node].(type) {
			case *types.Func:
				m.fn = object
			case *types.Var:
				m.held = object.Pos()
			}

			if m.held.IsValid() || m.fn != nil && !called[node] {
				found = append(found, m)
			}
		}
	}

	slices.SortStableFunc(found, func(x, y mention) int { return cmp.Compare(x.pos, y.pos) })

	return found
}

func (c code) newCall(callee ast.Expr, site token.Pos, called map[*ast.Ident]bool) mention {
	m := mention{pos: site, kind: domain.CallFuncValue, site: site}

	name, fn := c.function(callee)
	if name != nil {
		m.pos = name.Pos()
		called[name] = true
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

func (c code) function(expr ast.Expr) (*ast.Ident, *types.Func) {
	switch expr := ast.Unparen(expr).(type) {
	case *ast.Ident:
		fn, _ := c.info.Uses[expr].(*types.Func)

		return expr, fn

	case *ast.SelectorExpr:
		return c.function(expr.Sel)
	case *ast.IndexExpr:
		return c.function(expr.X)
	case *ast.IndexListExpr:
		return c.function(expr.X)
	default:
		return nil, nil
	}
}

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
