package gosource

import (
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
	ginEngine     = "*github.com/gin-gonic/gin.Engine"
	ginContext    = "*github.com/gin-gonic/gin.Context"
	unknownPrefix = "…"
)

var routerTypes = map[string]bool{
	ginEngine:                               true,
	"*github.com/gin-gonic/gin.RouterGroup": true,
	"github.com/gin-gonic/gin.IRouter":      true,
	"github.com/gin-gonic/gin.IRoutes":      true,
}

type router struct {
	prefix     string
	middleware []string
}

// given は、variable に入れる値。
type given struct {
	variable *types.Var
	expr     ast.Expr
}

// origin は、ルーターの変数に入る値と、それを書いた所。isPassed は、名前で呼んだ関数の引数に渡したこと。
type origin struct {
	in       body
	expr     ast.Expr
	isPassed bool
}

// route は、登録に書いたもの。メソッドかパスが決まらない登録と、パスのない登録では、path を nil にする。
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
}

func (c *collector) newRouters(found targets, bodies map[string]body) routers {
	r := routers{
		found: found, bodies: bodies, values: c.values,
		origins: map[token.Pos][]origin{token.NoPos: nil},
		traced:  map[token.Pos][]router{token.NoPos: {{prefix: unknownPrefix}}},
	}

	for _, b := range c.bodies {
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
		r.add(value, origin{in: in, expr: value.expr})
	}

	call, ok := node.(*ast.CallExpr)
	if !ok {
		return
	}

	_, fn := in.function(call.Fun)
	for _, callee := range r.callees(in, call) {
		for _, value := range callee.passed(in, call) {
			r.add(value, origin{in: in, expr: value.expr, isPassed: fn != nil && !isAbstract(fn)})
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

	fields, _ := c.typeOf(literal).Underlying().(*types.Struct)
	for i, element := range literal.Elts {
		if pair, ok := element.(*ast.KeyValueExpr); ok {
			found = append(found, given{c.variable(pair.Key), pair.Value})
		} else if fields != nil {
			found = append(found, given{fields.Field(i), element})
		}
	}

	return found
}

// ルーターを受け取らない関数の呼び出しでは、何も返さない。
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

// passed は、in に書いた call が、b の引数に入れる値。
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
		last = newResolver(r.found, r.bodies).resolve(in, handlers[len(handlers)-1])
		handlers = handlers[:len(handlers)-1]
	}

	inner := slices.Concat(r.names(in, handlers), last.middleware)

	var entries []domain.Entry

	for _, to := range r.trace(in, selector.X) {
		for _, method := range written.methods {
			entry := domain.Entry{
				Method: method, Handler: last.handler, File: in.src.file, Line: in.line(name.Pos()),
				Middleware: slices.Concat(to.middleware, inner),
			}
			if written.path != nil {
				entry.Path = joinPaths(to.prefix, *written.path)
			}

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
	expr = in.unconverted(expr)
	found := r.follow(in, expr)

	// gin.New が作る Engine のパスは / で、変わらない。
	if typeName(in.typeOf(expr)) == ginEngine {
		found = slices.Clone(found)
		for i := range found {
			found[i].prefix = "/"
		}
	}

	return distinct(found)
}

func (r routers) follow(in body, expr ast.Expr) []router {
	if call, ok := expr.(*ast.CallExpr); ok {
		selector, isMethod := ast.Unparen(call.Fun).(*ast.SelectorExpr)
		if _, fn := in.function(call.Fun); isMethod && isRouterMethod(fn) {
			return r.after(in, r.trace(in, selector.X), fn.Name(), call)
		}
	}

	variable := in.variable(expr)
	if variable == nil {
		return []router{{prefix: unknownPrefix}}
	}

	return r.origin(variable.Pos())
}

// after は、on のメソッドを呼んだ結果のルーター。Group のほかは、on をそのまま返す。
func (r routers) after(in body, on []router, name string, call *ast.CallExpr) []router {
	args, isGroup := call.Args, name == "Group"
	if !isGroup && name != "Use" {
		return on
	}

	prefix, isKnown := "", true
	if isGroup {
		prefix, isKnown = in.text(args[0])
		args = args[1:]
	}

	added := r.names(in, in.handlers(args, call))

	var found []router

	for _, parent := range on {
		next := router{prefix: unknownPrefix, middleware: slices.Concat(parent.middleware, added)}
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
		r.traced[variable] = []router{{prefix: unknownPrefix}}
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

	isOther := func(next router) bool { return next.prefix != found[0].prefix }

	// 名前で呼んだ関数の引数だけは、どの呼び出しも実際に登録する。
	isCalledByName := !slices.ContainsFunc(origins, func(o origin) bool { return !o.isPassed })
	if len(origins) == 0 || len(origins) > 1 && !isCalledByName && slices.ContainsFunc(found, isOther) {
		return []router{{prefix: unknownPrefix}}
	}

	return distinct(found)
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

// methods は、Match に渡したメソッドの並び。パッケージの変数では、初めの値から変わらないとみなす。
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

func (r routers) names(in body, handlers []ast.Expr) []string {
	var found []string

	for _, handler := range handlers {
		value := newResolver(r.found, r.bodies).resolve(in, handler)
		found = append(found, value.middleware...)

		if value.handler != "" {
			found = append(found, value.handler)
		}
	}

	return found
}

func isRouter(t types.Type) bool {
	return routerTypes[typeName(t)]
}

func isRouterMethod(fn *types.Func) bool {
	return fn != nil && fn.Signature().Recv() != nil && isRouter(fn.Signature().Recv().Type())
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
