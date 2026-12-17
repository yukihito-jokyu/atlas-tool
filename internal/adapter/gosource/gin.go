package gosource

import (
	"cmp"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"net/http"
	"path"
	"reflect"
	"slices"
	"strings"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

const (
	ginEngine  = "*github.com/gin-gonic/gin.Engine"
	ginContext = "*github.com/gin-gonic/gin.Context"
	ginUse     = "Use"
)

var routerTypes = map[string]bool{
	ginEngine:                               true,
	"*github.com/gin-gonic/gin.RouterGroup": true,
	"github.com/gin-gonic/gin.IRouter":      true,
	"github.com/gin-gonic/gin.IRoutes":      true,
}

type router struct {
	prefix     string
	middleware []step
}

// a.rg と b.rg は同じフィールドの別のルーターなので、書き方でも見分ける。
type place struct {
	variable token.Pos
	text     string
}

type given struct {
	variable *types.Var
	expr     ast.Expr
}

type origin struct {
	in               body
	expr             ast.Expr
	isArgOfNamedCall bool
	isLocal          bool
}

// メソッドかパスが決まらない登録と、パスのない登録では、path を nil にする。
type route struct {
	methods  []string
	path     *string
	handlers []ast.Expr
}

type routers struct {
	found   targets
	bodies  map[string]body
	values  map[token.Pos]code
	origins map[token.Pos][]origin
	traced  map[token.Pos][]router
	used    map[token.Pos][]step
}

func (c *collector) newRouters(found targets, bodies map[string]body) routers {
	r := routers{
		found: found, bodies: bodies, values: c.values,
		origins: map[token.Pos][]origin{token.NoPos: nil},
		traced:  map[token.Pos][]router{token.NoPos: {{prefix: domain.UnknownPart}}},
		used:    map[token.Pos][]step{token.NoPos: nil},
	}

	for _, b := range slices.Concat(c.bodies, c.initials) {
		if (domain.File{Path: b.src.file}).IsTest() {
			continue
		}

		for node := range ast.Preorder(b.root) {
			r.addOrigins(b, node)
		}
	}

	return r
}

func (r routers) addOrigins(in body, node ast.Node) {
	for _, value := range in.assigned(node) {
		r.add(value, origin{in: in, expr: value.expr, isLocal: isLocal(value.variable)})
	}

	call, ok := node.(*ast.CallExpr)
	if !ok {
		return
	}

	_, fn := in.function(call.Fun)
	for _, callee := range r.callees(in, call) {
		for _, value := range callee.passed(in, call) {
			r.add(value, origin{in: in, expr: value.expr, isArgOfNamedCall: fn != nil && !isAbstract(fn)})
		}
	}
}

func (r routers) add(to given, from origin) {
	if to.variable != nil && isRouter(to.variable.Type()) {
		r.origins[to.variable.Pos()] = append(r.origins[to.variable.Pos()], from)
	}
}

func (c code) assigned(node ast.Node) []given {
	var found []given

	left, right := assignment(node)
	for i, expr := range left {
		if len(right) > 0 {
			found = append(found, given{c.variable(expr), right[min(i, len(right)-1)]})
		}
	}

	literal, ok := node.(*ast.CompositeLit)
	if !ok {
		return found
	}

	made := c.typeOf(literal).Underlying()
	if pointer, isElided := made.(*types.Pointer); isElided {
		// []*server{{group: g}} のように & を省いたリテラルの型は、ポインタになる。
		made = pointer.Elem().Underlying()
	}

	fields, ok := made.(*types.Struct)
	if !ok {
		return found
	}

	for i, element := range literal.Elts {
		if pair, ok := element.(*ast.KeyValueExpr); ok {
			found = append(found, given{c.variable(pair.Key), pair.Value})
		} else {
			found = append(found, given{fields.Field(i), element})
		}
	}

	return found
}

func (r routers) callees(in body, call *ast.CallExpr) []body {
	signature, ok := in.typeOf(call.Fun).Underlying().(*types.Signature)
	if !ok || !slices.ContainsFunc(slices.Collect(signature.Params().Variables()), func(param *types.Var) bool {
		return isRouter(param.Type())
	}) {
		return nil
	}

	var callees []body

	_, fn := in.function(call.Fun)
	for _, name := range r.found.of(mention{fn: fn, site: call.Lparen}) {
		if callee := r.bodies[name]; callee.decl != nil {
			callees = append(callees, callee)
		}
	}

	return callees
}

func (b body) passed(in body, call *ast.CallExpr) []given {
	fn, _ := b.info.Defs[b.typed.Name].(*types.Func)
	params, args := slices.Collect(fn.Signature().Params().Variables()), call.Args

	// (*T).Method(t, r) のように書くと、レシーバが初めの引数になる。
	signature, _ := in.typeOf(call.Fun).Underlying().(*types.Signature)
	if signature.Params().Len() > len(params) {
		args = args[min(1, len(args)):]
	}

	var found []given
	for i := range min(len(params), len(args)) {
		found = append(found, given{params[i], args[i]})
	}

	return found
}

func (r routers) newEntries(in body, call *ast.CallExpr) []domain.Entry {
	name, fn := in.function(call.Fun)

	selector, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
	if !ok || !isRouterMethod(fn) {
		return nil
	}

	written, ok := r.route(in, fn.Name(), call)
	if !ok {
		return nil
	}

	var last served

	handlers := written.handlers
	if len(handlers) > 0 {
		last = r.newResolver().resolve(in, handlers[len(handlers)-1])
		handlers = handlers[:len(handlers)-1]
	}

	inner := slices.Concat(r.steps(in, handlers), last.middleware)

	on := r.trace(in, selector.X)
	for i := range on {
		if written.path == nil {
			on[i].prefix = ""
		} else {
			on[i].prefix = joinPaths(on[i].prefix, *written.path)
		}
	}

	var entries []domain.Entry

	for _, to := range merged(on) {
		for _, method := range written.methods {
			entry := served{last.handler, slices.Concat(to.middleware, inner)}.newEntry(method, to.prefix)
			entry.File, entry.Line = in.src.file, in.line(name.Pos())

			entries = append(entries, entry)
		}
	}

	return distinct(entries)
}

func (r routers) route(in body, name string, call *ast.CallExpr) (route, bool) {
	args, methods, suffix, isStatic := call.Args, []string{name}, "", false

	switch name {
	case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete,
		http.MethodHead, http.MethodOptions, "QUERY":
	case "Any":
		methods = []string{""}
	case "Handle":
		methods, args = in.texts(args[:1]), args[1:]
	case "Match":
		methods, args = r.methods(in, args[0]), args[1:]
	case "Static", "StaticFS":
		methods, suffix, isStatic = []string{http.MethodGet, http.MethodHead}, "/*filepath", true
	case "StaticFile", "StaticFileFS":
		methods, isStatic = []string{http.MethodGet, http.MethodHead}, true
	case "NoRoute", "NoMethod":
		return route{methods: []string{""}, handlers: in.handlers(args, call)}, true
	default:
		return route{}, false
	}

	// Handle(written()) のように 1 つの呼び出しで全部を渡すと、パスの引数はない。
	if len(args) == 0 {
		return route{methods: []string{""}}, true
	}

	var handlers []ast.Expr
	if !isStatic {
		handlers = in.handlers(args[1:], call)
	}

	pattern, ok := in.text(args[0])
	if !ok || len(methods) == 0 {
		return route{methods: []string{""}, handlers: handlers}, true
	}

	if suffix != "" {
		pattern = path.Join(pattern, suffix)
	}

	return route{methods: methods, path: &pattern, handlers: handlers}, true
}

func (r routers) trace(in body, expr ast.Expr) []router {
	expr = in.wholeRouter(expr)
	found := slices.Clone(r.follow(in, expr))

	// gin.New が作る Engine のパスは / で、変わらない。
	if typeName(in.typeOf(expr)) == ginEngine {
		for i := range found {
			found[i].prefix = "/"
		}
	}

	return merged(found)
}

// 関数リテラルの位置だけが違うルーターは、同じ登録になるので、1 つにまとめる。
func merged(routers []router) []router {
	var found []router

	for _, next := range routers {
		i := slices.IndexFunc(found, func(other router) bool {
			return next.prefix == other.prefix && slices.EqualFunc(next.middleware, other.middleware, step.isSame)
		})
		if i < 0 {
			found = append(found, next)

			continue
		}

		found[i].middleware = common(found[i].middleware, next.middleware)
	}

	return found
}

func (s step) isSame(other step) bool { return s.name == other.name }

func (r routers) follow(in body, expr ast.Expr) []router {
	if call, ok := expr.(*ast.CallExpr); ok {
		selector, isMethod := ast.Unparen(call.Fun).(*ast.SelectorExpr)
		if _, fn := in.function(call.Fun); isMethod && isRouterMethod(fn) {
			return r.after(in, r.trace(in, selector.X), fn.Name(), call)
		}
	}

	to := in.place(expr)
	found := slices.Clone(r.origin(to.variable))

	for i := range found {
		found[i].middleware = slices.Concat(found[i].middleware, r.uses(in, to, expr.Pos()))
	}

	return found
}

func (r routers) after(in body, on []router, name string, call *ast.CallExpr) []router {
	args, isGroup := call.Args, name == "Group"
	if !isGroup && name != ginUse {
		return on
	}

	prefix, isKnown := "", true
	if isGroup {
		prefix, isKnown = in.text(args[0])
		args = args[1:]
	}

	added := r.steps(in, in.handlers(args, call))

	var found []router

	for _, parent := range on {
		next := router{prefix: domain.UnknownPart, middleware: slices.Concat(parent.middleware, added)}
		if isKnown {
			next.prefix = joinPaths(parent.prefix, prefix)
		}

		found = append(found, next)
	}

	return found
}

func (r routers) origin(variable token.Pos) []router {
	if _, ok := r.traced[variable]; !ok {
		// 自分を呼ぶ関数でも終わるように、たどる前に、わからない結果を入れておく。
		r.traced[variable] = []router{{prefix: domain.UnknownPart}}
		r.traced[variable] = r.followOrigins(variable)
	}

	return r.traced[variable]
}

func (r routers) followOrigins(variable token.Pos) []router {
	origins := r.origins[variable]
	if value, ok := r.values[variable]; ok {
		if expr, isExpr := value.root.(ast.Expr); isExpr {
			origins = append([]origin{{in: body{code: value}, expr: expr}}, origins...)
		}
	}

	var found []router
	for _, o := range origins {
		found = append(found, r.trace(o.in, o.expr)...)
	}

	// 名前で呼んだ関数の引数は、どの呼び出しも実際に登録する。1 回だけ入れた関数の中の変数は、入れた値のとおりになる。
	// ほかは、どの値がどの登録に届くかわからないので、たどった先が 2 つ以上なら 1 つに決めない。
	isCalledByName := !slices.ContainsFunc(origins, func(o origin) bool { return !o.isArgOfNamedCall })
	if len(origins) > 0 && isCalledByName || len(origins) == 1 && origins[0].isLocal {
		return merged(found)
	}

	isOther := func(next router) bool { return next.prefix != found[0].prefix }
	if len(origins) == 0 || slices.ContainsFunc(found, isOther) {
		return []router{{prefix: domain.UnknownPart}}
	}

	one := found[0]
	for _, next := range found[1:] {
		one.middleware = common(one.middleware, next.middleware)
	}

	return []router{one}
}

func isLocal(variable *types.Var) bool {
	return variable != nil && !variable.IsField() && variable.Parent() != variable.Pkg().Scope()
}

func common(steps, others []step) []step {
	var found []step

	for _, one := range steps {
		if i := slices.IndexFunc(others, one.isSame); i >= 0 {
			found = append(found, step{one.name, union(one.literals, others[i].literals)})
			others = others[i+1:]
		}
	}

	return found
}

func (r routers) uses(in body, on place, before token.Pos) []step {
	var calls []*ast.CallExpr

	for node := range ast.Preorder(in.root) {
		if call, ok := node.(*ast.CallExpr); ok && call.Rparen < before {
			calls = append(calls, call)
		}
	}

	slices.SortFunc(calls, func(x, y *ast.CallExpr) int { return cmp.Compare(x.Rparen, y.Rparen) })

	var found []step
	for _, call := range calls {
		found = append(found, r.usesIn(in, call, on)...)
	}

	return found
}

func (r routers) usesIn(in body, call *ast.CallExpr, on place) []step {
	if _, fn := in.function(call.Fun); isRouterMethod(fn) {
		if fn.Name() != ginUse || !on.isSame(in.receiver(call)) {
			return nil
		}

		return r.steps(in, in.handlers(call.Args, call))
	}

	callees := r.callees(in, call)
	if len(callees) != 1 {
		return nil
	}

	var found []step

	for _, value := range callees[0].passed(in, call) {
		if on.isSame(in.place(value.expr)) {
			found = append(found, r.usesInside(callees[0], place{value.variable.Pos(), value.variable.Name()})...)
		}
	}

	return found
}

func (r routers) usesInside(callee body, param place) []step {
	if _, ok := r.used[param.variable]; !ok {
		r.used[param.variable] = nil
		r.used[param.variable] = r.uses(callee, param, callee.root.End())
	}

	return r.used[param.variable]
}

func (c code) receiver(call *ast.CallExpr) place {
	selector, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
	if !ok {
		return place{}
	}

	if before, ok := ast.Unparen(selector.X).(*ast.CallExpr); ok {
		if _, fn := c.function(before.Fun); isRouterMethod(fn) && fn.Name() != "Group" {
			return c.receiver(before)
		}
	}

	return c.place(selector.X)
}

func (c code) wholeRouter(expr ast.Expr) ast.Expr {
	expr = c.unconverted(expr)

	part := expr
	if address, ok := part.(*ast.UnaryExpr); ok && address.Op == token.AND {
		part = ast.Unparen(address.X)
	}

	if selector, ok := part.(*ast.SelectorExpr); ok && selector.Sel.Name == "RouterGroup" &&
		typeName(c.typeOf(selector.X)) == ginEngine {
		return ast.Unparen(selector.X)
	}

	return expr
}

func (c code) place(expr ast.Expr) place {
	expr = c.wholeRouter(expr)
	if variable := c.variable(expr); variable != nil {
		return place{variable.Pos(), types.ExprString(expr)}
	}

	return place{}
}

func (p place) isSame(other place) bool {
	return p.variable.IsValid() && p.variable == other.variable && p.text == other.text
}

func (c code) variable(expr ast.Expr) *types.Var {
	var name *ast.Ident

	switch expr := ast.Unparen(expr).(type) {
	case *ast.Ident:
		name = expr
	case *ast.SelectorExpr:
		name = expr.Sel
	default:
		return nil
	}

	variable, _ := c.info.ObjectOf(name).(*types.Var)

	return variable
}

func (c code) handlers(args []ast.Expr, call *ast.CallExpr) []ast.Expr {
	if !call.Ellipsis.IsValid() {
		return args
	}

	return elements(c.definition(args[len(args)-1]))
}

func (r routers) methods(in body, list ast.Expr) []string {
	if variable := in.variable(list); variable != nil {
		if value, ok := r.values[variable.Pos()]; ok {
			return value.texts(elements(value.root))
		}
	}

	return in.texts(elements(in.definition(list)))
}

func elements(made ast.Node) []ast.Expr {
	if literal, ok := made.(*ast.CompositeLit); ok {
		return literal.Elts
	}

	return nil
}

func (c code) texts(exprs []ast.Expr) []string {
	var found []string

	for _, expr := range exprs {
		text, ok := c.text(expr)
		if !ok {
			return nil
		}

		found = append(found, text)
	}

	return found
}

func (c code) text(expr ast.Expr) (string, bool) {
	value := c.info.Types[expr].Value
	if value == nil || value.Kind() != constant.String {
		return "", false
	}

	return constant.StringVal(value), true
}

func (r routers) steps(in body, handlers []ast.Expr) []step {
	var found []step

	for _, handler := range handlers {
		value := r.newResolver().resolve(in, handler)
		found = append(found, value.middleware...)

		if value.handler.name != "" {
			found = append(found, value.handler)
		}
	}

	return found
}

func (r routers) newResolver() resolver {
	return newResolver(r.found, r.bodies, func(t types.Type) bool { return isGinHandler(t) || isHTTPHandler(t) })
}

func isGinHandler(t types.Type) bool {
	return takes(t, ginContext)
}

func isRouter(t types.Type) bool {
	return routerTypes[typeName(t)]
}

func isRouterMethod(fn *types.Func) bool {
	return fn != nil && fn.Signature().Recv() != nil && isRouter(fn.Signature().Recv().Type())
}

// Gin では、パスを登録するメソッドと Use だけが IRoutes を返す。
func isRegistration(fn *types.Func) bool {
	if !isRouterMethod(fn) || fn.Name() == ginUse {
		return false
	}

	results := fn.Signature().Results()

	return results.Len() == 1 && typeName(results.At(0).Type()) == "github.com/gin-gonic/gin.IRoutes"
}

// joinPaths は、Gin の同じ名前の関数と同じ結果にする。
func joinPaths(prefix, relative string) string {
	if relative == "" {
		return prefix
	}

	joined := path.Join(prefix, relative)
	if strings.HasSuffix(relative, "/") && !strings.HasSuffix(joined, "/") {
		return joined + "/"
	}

	return joined
}

func distinct[T any](values []T) []T {
	var found []T

	for _, value := range values {
		if !slices.ContainsFunc(found, func(other T) bool { return reflect.DeepEqual(value, other) }) {
			found = append(found, value)
		}
	}

	return found
}
