package gosource

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"reflect"
	"slices"
	"strings"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

const serveHTTP = "ServeHTTP"

var registrations = map[string]bool{
	"net/http.Handle":                 true,
	"net/http.HandleFunc":             true,
	"(*net/http.ServeMux).Handle":     true,
	"(*net/http.ServeMux).HandleFunc": true,
}

func (c *collector) addEntries(found targets) {
	bodies := map[string]body{}
	for _, b := range c.bodies {
		bodies[b.caller] = b
	}

	for _, b := range c.bodies {
		if (domain.File{Path: b.src.file}).IsTest() {
			continue
		}

		for node := range ast.Preorder(b.root) {
			call, ok := node.(*ast.CallExpr)
			if !ok {
				continue
			}

			name, fn := b.function(call.Fun)
			if !registrations[fullName(fn)] {
				continue
			}

			r := resolver{found: found, bodies: bodies, seen: map[ast.Node]bool{}}
			entry := r.newEntry(b, call.Args)
			entry.File, entry.Line = b.src.file, b.line(name.Pos())
			c.analysis.Entries = append(c.analysis.Entries, entry)
		}
	}
}

func (c code) pattern(expr ast.Expr) (string, string) {
	value := c.info.Types[expr].Value
	if value == nil {
		return "", ""
	}

	pattern := constant.StringVal(value)
	if i := strings.IndexAny(pattern, " \t"); i >= 0 {
		return pattern[:i], strings.TrimLeft(pattern[i:], " \t")
	}

	return "", pattern
}

// served は、ハンドラーの値からわかったこと。handler は、1 つに決められなければ空にする。
type served struct {
	handler    string
	middleware []string
}

type resolver struct {
	found  targets
	bodies map[string]body
	// 自分自身を返す関数や、自分自身を使って代入する変数で止まるように、たどっている途中の所を覚える。
	seen map[ast.Node]bool
}

func (r resolver) newEntry(in body, args []ast.Expr) domain.Entry {
	// Handle(pair()) のように 1 つの呼び出しで両方を渡すと、引数は 1 つになる。
	last := len(args) - 1
	if last == 0 {
		return domain.Entry{}
	}

	method, path := in.pattern(args[last-1])
	value := r.resolve(in, args[last])

	return domain.Entry{Method: method, Path: path, Handler: value.handler, Middleware: value.middleware}
}

func (r resolver) resolve(in body, expr ast.Expr) served {
	expr = ast.Unparen(expr)
	if r.seen[expr] {
		return served{}
	}

	r.seen[expr] = true
	defer delete(r.seen, expr)

	switch expr := expr.(type) {
	case *ast.FuncLit:
		return served{handler: in.caller}
	case *ast.CallExpr:
		return r.resolveCall(in, expr)
	case *ast.UnaryExpr:
		return r.resolve(in, expr.X)
	case *ast.CompositeLit:
		if in.holdsHandler(expr) {
			return served{}
		}

	case *ast.SelectorExpr:
		if _, fn := in.function(expr); fn != nil && fn.Name() == serveHTTP && r.name(fn, token.NoPos) == "" {
			return r.resolve(in, expr.X)
		}

	case *ast.Ident:
		if value := in.assigned(expr); value != nil {
			return r.resolve(in, value)
		}
	}

	if name, fn := in.function(expr); fn != nil {
		return served{handler: r.name(fn, name.Pos())}
	}

	return served{handler: r.method(in.typeOf(expr))}
}

func (r resolver) resolveCall(in body, call *ast.CallExpr) served {
	callee := in.typeOf(call.Fun)
	if in.info.Types[call.Fun].IsType() {
		return r.resolve(in, call.Args[0]).through(r.method(callee))
	}

	signature, ok := callee.Underlying().(*types.Signature)
	if !ok || in.info.Types[call.Fun].IsBuiltin() {
		return served{handler: r.method(in.typeOf(call))}
	}

	_, fn := in.function(call.Fun)
	made := r.bodies[fullName(fn)]

	switch wrapped := handlerArgs(signature, call.Args); {
	case len(wrapped) > 1 || len(wrapped) == 1 && made.returnsMux():
		return served{}
	case len(wrapped) == 1:
		return r.resolve(in, wrapped[0]).through(r.middleware(in, call)...)
	case made.decl == nil:
		return served{handler: r.method(in.typeOf(call))}
	default:
		return r.returned(made, made.typed.Body, signature)
	}
}

// Middleware を作って返す関数を呼ぶ timeout(5)(h) では、timeout を Middleware とする。
func (r resolver) middleware(in body, call *ast.CallExpr) []string {
	if _, fn := in.function(call.Fun); fn != nil {
		return []string{r.name(fn, call.Lparen)}
	}

	made := ast.Unparen(call.Fun)
	if name, ok := made.(*ast.Ident); ok {
		made = in.assigned(name)
	}

	if r.seen[made] {
		return nil
	}

	r.seen[made] = true
	defer delete(r.seen, made)

	switch made := made.(type) {
	case *ast.CallExpr:
		return r.middleware(in, made)
	case *ast.FuncLit:
		signature, _ := in.typeOf(made).(*types.Signature)
		inside := r.returned(in, made.Body, signature)

		return append(inside.middleware, inside.handler)

	default:
		return nil
	}
}

func (r resolver) returned(in body, block *ast.BlockStmt, signature *types.Signature) served {
	var handlers []int

	for i, result := range slices.Collect(signature.Results().Variables()) {
		if isHandler(result.Type()) || r.method(result.Type()) != "" {
			handlers = append(handlers, i)
		}
	}

	if len(handlers) != 1 {
		return served{}
	}

	index := handlers[0]

	var found []served

	for _, values := range returns(block) {
		if len(values) <= index {
			return served{}
		}

		if !in.info.Types[values[index]].IsNil() {
			found = append(found, r.resolve(in, values[index]))
		}
	}

	if len(found) == 0 || slices.ContainsFunc(found, func(s served) bool { return !reflect.DeepEqual(s, found[0]) }) {
		return served{}
	}

	return found[0]
}

func (r resolver) name(fn *types.Func, site token.Pos) string {
	names := r.found.of(mention{fn: fn, site: site})
	if len(names) != 1 {
		return ""
	}

	return names[0]
}

func (r resolver) method(t types.Type) string {
	if fn := serveMethod(t); fn != nil {
		return r.name(fn, token.NoPos)
	}

	return ""
}

func (s served) through(middleware ...string) served {
	for _, name := range slices.Backward(middleware) {
		if name != "" {
			s.middleware = slices.Insert(s.middleware, 0, name)
		}
	}

	return s
}

func (b body) returnsMux() bool {
	return b.decl != nil && slices.ContainsFunc(returns(b.typed.Body), func(values []ast.Expr) bool {
		return slices.ContainsFunc(values, func(value ast.Expr) bool { return isMux(b.typeOf(value)) })
	})
}

// 別のハンドラーを持つ値は、受け付ける関数か Middleware かを見分けられない。
func (c code) holdsHandler(literal *ast.CompositeLit) bool {
	fields, ok := c.typeOf(literal).Underlying().(*types.Struct)
	if !ok {
		return false
	}

	for i, element := range literal.Elts {
		field := fields.Field(i).Type()
		if pair, ok := element.(*ast.KeyValueExpr); ok {
			field = c.typeOf(pair.Key)
		}

		if isHandler(field) {
			return true
		}
	}

	return false
}

// go/types は、壊れたパッケージの型を使う式に、型を付けない。
func (c code) typeOf(expr ast.Expr) types.Type {
	if t := c.info.TypeOf(expr); t != nil {
		return t
	}

	return types.Typ[types.Invalid]
}

// assigned は、この関数の中で 1 回だけ代入した変数の値を返す。ほかの変数では nil を返す。
func (c code) assigned(name *ast.Ident) ast.Expr {
	var values []ast.Expr

	variable := c.info.ObjectOf(name)
	declared := false

	for node := range ast.Preorder(c.root) {
		left, right := assignment(node)
		for i, expr := range left {
			target, ok := ast.Unparen(expr).(*ast.Ident)
			if !ok || c.info.ObjectOf(target) != variable {
				continue
			}

			declared = declared || c.info.Defs[target] != nil

			if len(right) > 0 {
				values = append(values, right[min(i, len(right)-1)])
			}
		}
	}

	if !declared || len(values) != 1 {
		return nil
	}

	return values[0]
}

func assignment(node ast.Node) ([]ast.Expr, []ast.Expr) {
	switch node := node.(type) {
	case *ast.AssignStmt:
		return node.Lhs, node.Rhs
	case *ast.ValueSpec:
		names := make([]ast.Expr, 0, len(node.Names))
		for _, name := range node.Names {
			names = append(names, name)
		}

		return names, node.Values

	case *ast.UnaryExpr:
		// &v を取った変数は、ほかの所で書き換えられるので、2 回代入したとみなす。
		if node.Op == token.AND {
			return []ast.Expr{node.X, node.X}, []ast.Expr{node}
		}
	}

	return nil, nil
}

func returns(block *ast.BlockStmt) [][]ast.Expr {
	var found [][]ast.Expr

	ast.Inspect(block, func(node ast.Node) bool {
		if statement, ok := node.(*ast.ReturnStmt); ok {
			found = append(found, statement.Results)
		}

		_, isInside := node.(*ast.FuncLit)

		return !isInside
	})

	return found
}

func handlerArgs(signature *types.Signature, args []ast.Expr) []ast.Expr {
	var found []ast.Expr

	for i, param := range slices.Collect(signature.Params().Variables()) {
		if i < len(args) && isHandler(param.Type()) {
			found = append(found, args[i])
		}
	}

	return found
}

// isHandler は、型が http.Handler か *http.ServeMux か、リクエストを受け付ける関数かどうかを返す。
// func(w, r) error のように、引数や戻り値を足した関数も含める。エラーを受け取る関数は、失敗したときの処理なので含めない。
func isHandler(t types.Type) bool {
	signature, ok := t.Underlying().(*types.Signature)
	if !ok {
		return isMux(t) || types.IsInterface(t) && serveMethod(t) != nil
	}

	params := map[string]bool{}
	for param := range signature.Params().Variables() {
		params[types.Unalias(param.Type()).String()] = true
	}

	return params["net/http.ResponseWriter"] && params["*net/http.Request"] && !params["error"]
}

func isMux(t types.Type) bool {
	return types.Unalias(t).String() == "*net/http.ServeMux"
}

func serveMethod(t types.Type) *types.Func {
	object, _, _ := types.LookupFieldOrMethod(t, true, nil, serveHTTP)
	fn, _ := object.(*types.Func)

	return fn
}

func fullName(fn *types.Func) string {
	if fn == nil {
		return ""
	}

	return fn.Origin().FullName()
}
