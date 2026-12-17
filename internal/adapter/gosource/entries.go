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

	gin := c.newRouters(found, bodies)

	for _, b := range c.bodies {
		if (domain.File{Path: b.src.file}).IsTest() {
			continue
		}

		for node := range ast.Preorder(b.root) {
			call, ok := node.(*ast.CallExpr)
			if !ok {
				continue
			}

			c.analysis.Entries = append(c.analysis.Entries, gin.newEntries(b, call)...)

			name, fn := b.function(call.Fun)
			if !registrations[fullName(fn)] {
				continue
			}

			entry := newResolver(found, bodies, isHTTPHandler).newEntry(b, call.Args)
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

type served struct {
	handler    step
	middleware []step
}

type step struct {
	name     string
	literals []domain.Literal
}

type resolver struct {
	found     targets
	bodies    map[string]body
	isHandler func(types.Type) bool
	resolved  map[ast.Expr]served
	passed    map[ast.Expr][]step
}

func newResolver(found targets, bodies map[string]body, isHandler func(types.Type) bool) resolver {
	return resolver{
		found: found, bodies: bodies, isHandler: isHandler,
		resolved: map[ast.Expr]served{}, passed: map[ast.Expr][]step{},
	}
}

func (r resolver) newEntry(in body, args []ast.Expr) domain.Entry {
	// Handle(pair()) のように 1 つの呼び出しで両方を渡すと、引数は 1 つになる。
	last := len(args) - 1
	if last == 0 {
		return domain.Entry{}
	}

	method, path := in.pattern(args[last-1])

	return r.resolve(in, args[last]).newEntry(method, path)
}

func (s served) newEntry(method, path string) domain.Entry {
	entry := domain.Entry{Method: method, Path: path, Handler: s.handler.name}

	for _, m := range s.middleware {
		entry.Middleware = append(entry.Middleware, m.name)
	}

	for _, part := range append([]step{s.handler}, s.middleware...) {
		entry.Literals = union(entry.Literals, part.literals)
	}

	return entry
}

func union(literals, others []domain.Literal) []domain.Literal {
	isKnown := func(literal domain.Literal) bool { return slices.Contains(literals, literal) }

	return slices.Concat(literals, slices.DeleteFunc(slices.Clone(others), isKnown))
}

func (r resolver) resolve(in body, expr ast.Expr) served {
	expr = ast.Unparen(expr)
	if _, ok := r.resolved[expr]; !ok {
		// 自分に戻る書き方でも終わるように、たどる前に空の結果を入れておく。
		r.resolved[expr] = served{}
		r.resolved[expr] = r.follow(in, expr)
	}

	return r.resolved[expr]
}

func (r resolver) follow(in body, expr ast.Expr) served {
	switch expr := expr.(type) {
	case *ast.FuncLit:
		return served{handler: in.literal(expr)}
	case *ast.CallExpr:
		return r.resolveCall(in, expr)
	case *ast.UnaryExpr:
		if expr.Op == token.AND {
			return r.resolve(in, expr.X)
		}

	case *ast.CompositeLit:
		if r.holdsHandler(in, expr) {
			return served{}
		}

	case *ast.SelectorExpr:
		if _, fn := in.function(expr); isServeHTTP(fn) && fn.Signature().Recv() != nil {
			return r.resolve(in, expr.X)
		}

	case *ast.Ident:
		value := in.assignedOnce(expr)
		if value == nil {
			break
		}

		found := r.resolve(in, value)
		if _, ok := in.typeOf(value).(*types.Tuple); ok {
			return found.or(r.method(in.typeOf(expr)))
		}

		return found
	}

	if name, fn := in.function(expr); fn != nil {
		return served{handler: step{name: r.name(fn, name.Pos())}}
	}

	return served{handler: step{name: r.method(in.typeOf(expr))}}
}

func (r resolver) resolveCall(in body, call *ast.CallExpr) served {
	callee := in.typeOf(call.Fun)
	if in.info.Types[call.Fun].IsType() {
		return r.resolve(in, call.Args[0]).through(step{name: r.method(callee)})
	}

	signature, ok := callee.Underlying().(*types.Signature)
	if !ok || in.info.Types[call.Fun].IsBuiltin() {
		return served{handler: step{name: r.method(in.typeOf(call))}}
	}

	_, fn := in.function(in.definition(call.Fun))
	made := r.bodies[fullName(fn)]

	switch wrapped := r.handlerArgs(signature, call); {
	case len(wrapped) > 1 || len(wrapped) == 1 && made.buildsMux():
		return served{}
	case len(wrapped) == 1:
		return r.resolve(in, wrapped[0]).through(r.middleware(in, call)...)
	case made.decl == nil:
		return served{handler: step{name: r.method(in.typeOf(call))}}
	default:
		return r.returned(made, made.typed.Body, signature).or(r.method(in.typeOf(call)))
	}
}

func (r resolver) middleware(in body, call *ast.CallExpr) []step {
	if _, fn := in.function(call.Fun); fn != nil {
		return []step{{name: r.name(fn, call.Lparen)}}
	}

	made := in.definition(call.Fun)
	if _, ok := r.passed[made]; !ok {
		r.passed[made] = nil
		r.passed[made] = r.followMiddleware(in, made)
	}

	return r.passed[made]
}

func (r resolver) followMiddleware(in body, made ast.Expr) []step {
	switch made := made.(type) {
	case *ast.CallExpr:
		return r.middleware(in, made)
	case *ast.FuncLit:
		signature, _ := in.typeOf(made).(*types.Signature)

		inside := r.returned(in, made.Body, signature)
		if inside.handler.name == in.caller {
			inside.handler = in.literal(made)
		}

		return slices.Concat(inside.middleware, []step{inside.handler})

	default:
		if name, fn := in.function(made); fn != nil {
			return []step{{name: r.name(fn, name.Pos())}}
		}

		return nil
	}
}

func (r resolver) returned(in body, block *ast.BlockStmt, signature *types.Signature) served {
	var handlers []int

	for i, result := range slices.Collect(signature.Results().Variables()) {
		if r.isHandler(result.Type()) || r.method(result.Type()) != "" {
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
			found = append(found, r.resolve(in, values[index]).named())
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

func (s served) or(handler string) served {
	if s.handler.name == "" && len(s.middleware) == 0 {
		return served{handler: step{name: handler}}
	}

	return s
}

func (s served) through(middleware ...step) served {
	known := slices.DeleteFunc(slices.Clone(middleware), func(m step) bool { return m.name == "" })
	s.middleware = slices.Concat(known, s.middleware)

	return s
}

func (s served) named() served {
	middleware := slices.Clone(s.middleware)
	for i := range middleware {
		middleware[i].literals = nil
	}

	return served{step{name: s.handler.name}, middleware}
}

func (b body) literal(expr *ast.FuncLit) step {
	if b.caller == "" {
		return step{}
	}

	return step{b.caller, []domain.Literal{{
		Function: b.caller, File: b.src.file, StartLine: b.line(expr.Pos()), EndLine: b.line(expr.End()),
	}}}
}

func (b body) buildsMux() bool {
	if b.decl == nil {
		return false
	}

	for node := range ast.Preorder(b.typed.Body) {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			continue
		}

		// http.Handle は別の ServeMux を組み立てないので、メソッドの登録だけを見る。
		_, fn := b.function(call.Fun)
		if isRegistration(fn) || registrations[fullName(fn)] && fn.Signature().Recv() != nil {
			return true
		}
	}

	return slices.ContainsFunc(returns(b.typed.Body), func(values []ast.Expr) bool {
		return slices.ContainsFunc(values, func(value ast.Expr) bool { return isMux(b.typeOf(value)) })
	})
}

func (r resolver) holdsHandler(in body, literal *ast.CompositeLit) bool {
	fields, ok := in.typeOf(literal).Underlying().(*types.Struct)
	if !ok {
		return false
	}

	for i, element := range literal.Elts {
		field := fields.Field(i).Type()
		if pair, ok := element.(*ast.KeyValueExpr); ok {
			field = in.typeOf(pair.Key)
		}

		if r.isHandler(field) {
			return true
		}
	}

	return false
}

// go/types は、型が invalid の値のメンバーを選ぶ式に、型を付けない。
func (c code) typeOf(expr ast.Expr) types.Type {
	if t := c.info.TypeOf(expr); t != nil {
		return t
	}

	return types.Typ[types.Invalid]
}

func (c code) definition(expr ast.Expr) ast.Expr {
	expr = c.unconverted(expr)
	if name, ok := expr.(*ast.Ident); ok {
		if value := c.assignedOnce(name); value != nil {
			return c.unconverted(value)
		}
	}

	return expr
}

func (c code) unconverted(expr ast.Expr) ast.Expr {
	expr = ast.Unparen(expr)
	if call, ok := expr.(*ast.CallExpr); ok && c.info.Types[call.Fun].IsType() && len(call.Args) == 1 {
		return c.unconverted(call.Args[0])
	}

	return expr
}

func (c code) assignedOnce(name *ast.Ident) ast.Expr {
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

	case *ast.RangeStmt:
		// 値は繰り返しのたびに変わるので、2 回代入したとみなす。
		return []ast.Expr{node.Key, node.Value, node.Key, node.Value}, []ast.Expr{node.X}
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

// Gin と net/http のハンドラーを両方渡すと、返すものと同じ種類のほうだけを数える。
func (r resolver) handlerArgs(signature *types.Signature, call *ast.CallExpr) []ast.Expr {
	var same, other []ast.Expr

	returnsGin := slices.ContainsFunc(slices.Collect(signature.Results().Variables()), func(result *types.Var) bool {
		return isGinHandler(result.Type())
	})

	params := slices.Collect(signature.Params().Variables())
	for i, arg := range call.Args[:min(len(call.Args), len(params))] {
		given, param := []ast.Expr{arg}, params[i].Type()

		if rest, ok := param.(*types.Slice); ok && signature.Variadic() && i == len(params)-1 {
			given, param = call.Args[i:], rest.Elem()
			if call.Ellipsis.IsValid() {
				// スライスの中の数はわからないので、2 つ渡したとみなす。
				given = []ast.Expr{arg, arg}
			}
		}

		switch {
		case !r.isHandler(param):
		case isGinHandler(param) == returnsGin:
			same = append(same, given...)
		default:
			other = append(other, given...)
		}
	}

	if len(same) > 0 {
		return same
	}

	return other
}

func isHTTPHandler(t types.Type) bool {
	if _, ok := t.Underlying().(*types.Signature); !ok {
		return isMux(t) || types.IsInterface(t) && serveMethod(t) != nil
	}

	return takes(t, "net/http.ResponseWriter", "*net/http.Request")
}

// エラーを受け取る関数は、失敗したときの処理なので含めない。
func takes(t types.Type, names ...string) bool {
	signature, ok := t.Underlying().(*types.Signature)
	if !ok {
		return false
	}

	params := map[string]bool{}
	for param := range signature.Params().Variables() {
		params[typeName(param.Type())] = true
	}

	return !params["error"] && !slices.ContainsFunc(names, func(name string) bool { return !params[name] })
}

func isMux(t types.Type) bool {
	return typeName(t) == "*net/http.ServeMux"
}

func serveMethod(t types.Type) *types.Func {
	object, _, _ := types.LookupFieldOrMethod(t, true, nil, serveHTTP)

	fn, _ := object.(*types.Func)
	if !isServeHTTP(fn) {
		return nil
	}

	return fn
}

func isServeHTTP(fn *types.Func) bool {
	if fn == nil || fn.Name() != serveHTTP {
		return false
	}

	params, results := fn.Signature().Params(), fn.Signature().Results()

	return params.Len() == 2 && results.Len() == 0 &&
		typeName(params.At(0).Type()) == "net/http.ResponseWriter" &&
		typeName(params.At(1).Type()) == "*net/http.Request"
}

func typeName(t types.Type) string {
	if pointer, ok := types.Unalias(t).(*types.Pointer); ok {
		return "*" + typeName(pointer.Elem())
	}

	return types.Unalias(t).String()
}

func fullName(fn *types.Func) string {
	if fn == nil {
		return ""
	}

	return fn.Origin().FullName()
}
