package gosource

import (
	"cmp"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strings"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

const (
	serverURL   = "https://server"
	httpRequest = "*net/http.Request"
	maxTexts    = 64
	maxSteps    = 100_000
)

var (
	formatVerb = regexp.MustCompile(`%[^a-zA-Z%]*([a-zA-Z%]|$)`)
	urlHost    = regexp.MustCompile(`^[a-z]+://[^/?#]*`)
	urlQuery   = regexp.MustCompile(`[?#].*`)
)

// メソッドの引数の位置。次の引数が URL になる。
var requestMakers = map[string]int{
	"net/http.NewRequest":                     0,
	"net/http.NewRequestWithContext":          1,
	"net/http/httptest.NewRequest":            0,
	"net/http/httptest.NewRequestWithContext": 1,
}

var urlSenders = map[string]string{
	"net/http.Get":                http.MethodGet,
	"net/http.Head":               http.MethodHead,
	"net/http.Post":               http.MethodPost,
	"net/http.PostForm":           http.MethodPost,
	"(*net/http.Client).Get":      http.MethodGet,
	"(*net/http.Client).Head":     http.MethodHead,
	"(*net/http.Client).Post":     http.MethodPost,
	"(*net/http.Client).PostForm": http.MethodPost,
}

var requestSenders = map[string]bool{
	"(*net/http.Client).Do":             true,
	"(*net/http.Transport).RoundTrip":   true,
	"(net/http.RoundTripper).RoundTrip": true,
}

type request struct {
	method string
	path   string
}

type scope struct {
	body

	block *ast.BlockStmt
	given map[types.Object]value
	// outer は、ここまでに呼んだ関数の中身。自分を呼ぶ関数でも終わるように、同じものは 2 度たどらない。
	outer []*ast.BlockStmt
}

// expr が nil なら、書いていないフィールドの空の値。
type value struct {
	in   scope
	expr ast.Expr
}

type senders struct {
	bodies  map[string]body
	values  map[token.Pos]code
	isFound map[string]bool
	// handlers は、入口の受け付ける関数。ほかの ServeHTTP に渡すものは、ルーターとして使うこともあるので除く。
	handlers map[string]bool
	// left は、1 つのテストでたどれる残りの回数。分岐のたびに同じ関数や変数をたどり直すと、回数が段の数だけ倍になる。
	left *int
}

func (c *collector) addRequests() {
	s := senders{
		bodies: map[string]body{}, values: c.values,
		isFound: map[string]bool{}, handlers: map[string]bool{}, left: new(int),
	}

	for _, entry := range c.analysis.Entries {
		s.handlers[entry.Handler] = true
	}

	for _, b := range c.bodies {
		if s.handlers[b.caller] &&
			slices.ContainsFunc(b.mentions(), func(m mention) bool { return isServeHTTP(m.fn) }) {
			delete(s.handlers, b.caller)
		}

		if (domain.File{Path: b.src.file}).IsTest() {
			s.bodies[b.caller] = b
		}
	}

	callers := s.callers()
	s.findSenders(callers)

	for _, name := range slices.Sorted(maps.Keys(s.isFound)) {
		if len(callers[name]) > 0 {
			continue
		}

		b := s.bodies[name]
		*s.left = maxSteps

		sent := s.requests(scope{body: b, block: b.typed.Body}, b.root)
		if *s.left < 0 {
			sent = []request{{path: domain.UnknownPart}}
		}

		slices.SortFunc(sent, func(x, y request) int {
			return cmp.Or(cmp.Compare(x.path, y.path), cmp.Compare(x.method, y.method))
		})

		for _, r := range slices.Compact(sent) {
			c.analysis.Requests = append(
				c.analysis.Requests,
				domain.Request{Test: name, Method: r.method, Path: r.path},
			)
		}
	}
}

func (s senders) callers() map[string][]string {
	callers := map[string][]string{}

	for caller, b := range s.bodies {
		for _, m := range b.mentions() {
			callee := fullName(m.fn)
			if m.kind == domain.CallDirect && s.bodies[callee].decl != nil && callee != caller {
				callers[callee] = append(callers[callee], caller)
			}
		}
	}

	return callers
}

func (s senders) findSenders(callers map[string][]string) {
	var found []string

	for name, b := range s.bodies {
		if slices.ContainsFunc(b.mentions(), func(m mention) bool { return isSender(m.fn) }) {
			found = append(found, name)
		}
	}

	for ; len(found) > 0; found = found[1:] {
		if !s.isFound[found[0]] {
			s.isFound[found[0]] = true
			found = append(found, callers[found[0]]...)
		}
	}
}

func isSender(fn *types.Func) bool {
	name := fullName(fn)

	return urlSenders[name] != "" || requestSenders[name] || isServeHTTP(fn)
}

func (s senders) requests(in scope, region ast.Node) []request {
	var found []request

	ast.Inspect(region, func(node ast.Node) bool {
		if _, made := assignment(node); slices.ContainsFunc(made, isFuncLit) {
			// 変数に入れた関数リテラルは、引数がわかるように、呼ぶ所でたどる。
			return false
		}

		switch node := node.(type) {
		case *ast.RangeStmt:
			for _, row := range s.rows(in, node) {
				found = append(found, s.requests(row, node.Body)...)
			}

			return false

		case *ast.CallExpr:
			found = append(found, s.sent(in, node)...)
		}

		return true
	})

	return found
}

func isFuncLit(expr ast.Expr) bool {
	_, ok := ast.Unparen(expr).(*ast.FuncLit)

	return ok
}

func (s senders) sent(in scope, call *ast.CallExpr) []request {
	_, fn := in.function(call.Fun)
	if fn != nil && isSender(fn) {
		if method := urlSenders[fullName(fn)]; method != "" {
			return newRequests([]string{method}, s.texts(value{in, call.Args[0]}))
		}

		selector, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
		if !ok || s.isHandler(value{in, selector.X}) {
			return nil
		}

		return s.resolve(value{in, call.Args[len(call.Args)-1]})
	}

	if fn != nil && !s.isFound[fullName(fn)] {
		return nil
	}

	var found []request
	for _, callee := range s.callees(in, call) {
		found = append(found, s.requests(callee, callee.block)...)
	}

	return found
}

func (s senders) canFollow() bool {
	*s.left--

	return *s.left >= 0
}

func (s senders) isHandler(v value) bool {
	isDirect := func(v value) bool {
		t := v.in.typeOf(v.expr)
		if _, ok := t.Underlying().(*types.Signature); ok {
			return !slices.ContainsFunc(s.held(v), s.wrapsRouter)
		}

		fn := serveMethod(t)

		return fn != nil && s.handlers[fullName(fn)]
	}

	return isDirect(v) || !slices.ContainsFunc(s.held(v), func(held value) bool { return !isDirect(held) })
}

// wrapsRouter は、withAuth(router) のように、じかに呼ぶものではないハンドラーを包む呼び出しか。
func (s senders) wrapsRouter(v value) bool {
	call, ok := v.expr.(*ast.CallExpr)

	return ok && slices.ContainsFunc(call.Args, func(arg ast.Expr) bool {
		return serveMethod(v.in.typeOf(arg)) != nil && !s.isHandler(value{v.in, arg})
	})
}

func (s senders) callees(in scope, call *ast.CallExpr) []scope {
	if !s.canFollow() {
		return nil
	}

	var found []scope

	add := func(callee scope, to *ast.FuncType, block *ast.BlockStmt) {
		if slices.Contains(in.outer, block) {
			return
		}

		callee.block, callee.outer = block, append(slices.Clone(in.outer), in.block)

		var params []*ast.Ident
		for _, field := range to.Params.List {
			params = append(params, field.Names...)
		}

		for i, param := range params[:min(len(params), len(call.Args))] {
			callee = callee.with(param, value{in, call.Args[i]})
		}

		found = append(found, callee)
	}

	if _, fn := in.function(call.Fun); fn != nil {
		if b := s.bodies[fullName(fn)]; b.decl != nil {
			add(scope{body: b}, b.typed.Type, b.typed.Body)
		}

		return found
	}

	for _, held := range s.held(value{in, call.Fun}) {
		if literal, ok := held.expr.(*ast.FuncLit); ok {
			add(held.in, literal.Type, literal.Body)
		}
	}

	return found
}

func (in scope) with(name ast.Expr, to value) scope {
	if name, ok := name.(*ast.Ident); ok && in.info.ObjectOf(name) != nil {
		in.given = maps.Clone(in.given)
		if in.given == nil {
			in.given = map[types.Object]value{}
		}

		in.given[in.info.ObjectOf(name)] = to
	}

	return in
}

func (s senders) rows(in scope, loop *ast.RangeStmt) []scope {
	var found []scope

	for _, table := range s.held(value{in, loop.X}) {
		for _, element := range elements(table.expr) {
			row := in
			if pair, ok := element.(*ast.KeyValueExpr); ok {
				row = row.with(loop.Key, value{table.in, pair.Key})
				element = pair.Value
			}

			found = append(found, row.with(loop.Value, value{table.in, element}))
		}
	}

	if len(found) == 0 {
		return []scope{in}
	}

	return found
}

func (s senders) held(v value) []value {
	if !s.canFollow() {
		return nil
	}

	expr := v.in.unconverted(v.expr)
	if address, ok := expr.(*ast.UnaryExpr); ok && address.Op == token.AND {
		expr = ast.Unparen(address.X)
	}

	var found []value

	switch expr := expr.(type) {
	case *ast.Ident:
		for _, from := range s.assigned(v.in, expr) {
			found = append(found, s.held(from)...)
		}

	case *ast.SelectorExpr:
		found = s.fields(v.in, expr)
	}

	if len(found) == 0 {
		return []value{{v.in, expr}}
	}

	return found
}

func (s senders) fields(in scope, selected *ast.SelectorExpr) []value {
	if in.isShared(selected) {
		return nil
	}

	var found []value

	for _, holder := range s.held(value{in, selected.X}) {
		literal, ok := holder.expr.(*ast.CompositeLit)
		if !ok {
			continue
		}

		field := holder.in.field(literal, selected.Sel.Name)
		if field == nil && in.isPassed(selected.X) {
			found = append(found, value{in, selected})
		} else {
			found = append(found, s.held(value{holder.in, field})...)
		}
	}

	return found
}

func (s senders) assigned(in scope, name *ast.Ident) []value {
	object := in.info.ObjectOf(name)
	if object == nil || in.isShared(name) {
		return nil
	}

	if given, ok := in.given[object]; ok {
		return []value{given}
	}

	if held, ok := s.values[object.Pos()]; ok {
		if expr, ok := held.root.(ast.Expr); ok {
			return []value{{scope{code: held, block: in.block, outer: in.outer}, expr}}
		}
	}

	var found []value
	for _, expr := range in.reaching(name) {
		found = append(found, value{in, expr})
	}

	return found
}

// isShared は、expr を読む前に &expr があるか。その後の値は、渡した先で書き換えられるので決まらない。
func (c code) isShared(expr ast.Expr) bool {
	for node := range ast.Preorder(c.root) {
		address, ok := node.(*ast.UnaryExpr)
		if ok && address.Op == token.AND && address.End() <= expr.Pos() && c.isSame(address.X, expr) {
			return true
		}
	}

	return false
}

// isPassed は、expr を読む前に、ポインタの expr を関数に渡しているか。書いていないフィールドは、渡した先で埋まることがある。
func (c code) isPassed(expr ast.Expr) bool {
	if _, ok := c.typeOf(expr).Underlying().(*types.Pointer); !ok {
		return false
	}

	for node := range ast.Preorder(c.root) {
		call, ok := node.(*ast.CallExpr)
		if ok && call.End() <= expr.Pos() &&
			slices.ContainsFunc(call.Args, func(arg ast.Expr) bool { return c.isSame(arg, expr) }) {
			return true
		}
	}

	return false
}

func (c code) isSame(x, y ast.Expr) bool {
	switch x := ast.Unparen(x).(type) {
	case *ast.Ident:
		y, ok := ast.Unparen(y).(*ast.Ident)

		return ok && c.info.ObjectOf(x) == c.info.ObjectOf(y)

	case *ast.SelectorExpr:
		y, ok := ast.Unparen(y).(*ast.SelectorExpr)

		return ok && c.isSame(x.Sel, y.Sel) && c.isSame(x.X, y.X)

	default:
		return false
	}
}

func (c code) reaching(name *ast.Ident) []ast.Expr {
	var (
		found   []ast.Expr
		parents []ast.Node
		blocks  []ast.Node
	)

	ast.Inspect(c.root, func(node ast.Node) bool {
		if node == nil {
			parents = parents[:len(parents)-1]

			return true
		}

		if expr := c.assignedTo(c.info.ObjectOf(name), node); expr != nil && node.End() <= name.Pos() {
			found = append(found, expr)
			blocks = append(blocks, parents[len(parents)-1])
		}

		parents = append(parents, node)

		return true
	})

	slices.Reverse(found)
	slices.Reverse(blocks)

	// 同じブロックか、それを囲むブロックの代入より前のものは、必ず上書きされている。
	last := slices.IndexFunc(blocks, func(block ast.Node) bool {
		return block.Pos() <= name.Pos() && name.End() <= block.End()
	})

	return found[:cmp.Or(last+1, len(found))]
}

func (c code) assignedTo(variable types.Object, node ast.Node) ast.Expr {
	if _, ok := node.(*ast.RangeStmt); ok {
		return nil
	}

	left, right := assignment(node)
	if step, ok := node.(*ast.IncDecStmt); ok {
		left, right = []ast.Expr{step.X}, []ast.Expr{step.X}
	}

	for i, expr := range left {
		target, ok := ast.Unparen(expr).(*ast.Ident)
		if !ok || len(right) == 0 || c.info.ObjectOf(target) != variable {
			continue
		}

		if isUpdate(node) {
			return &ast.BinaryExpr{X: target, Op: token.ADD, Y: right[0]}
		}

		return right[min(i, len(right)-1)]
	}

	return nil
}

func isUpdate(node ast.Node) bool {
	switch node := node.(type) {
	case *ast.IncDecStmt:
		return true
	case *ast.AssignStmt:
		return node.Tok != token.ASSIGN && node.Tok != token.DEFINE
	default:
		return false
	}
}

func (c code) field(literal *ast.CompositeLit, name string) ast.Expr {
	for _, given := range c.assigned(literal) {
		if given.variable != nil && given.variable.Name() == name {
			return given.expr
		}
	}

	return nil
}

func (s senders) resolve(v value) []request {
	var found []request

	for _, held := range s.held(v) {
		made := s.resolveCall(held)
		if len(made) == 0 {
			made = []request{{path: domain.UnknownPart}}
		}

		found = append(found, made...)
	}

	return found
}

func (s senders) resolveCall(v value) []request {
	call, ok := v.expr.(*ast.CallExpr)
	if !ok {
		return nil
	}

	_, fn := v.in.function(call.Fun)
	name := fullName(fn)

	if i, ok := requestMakers[name]; ok {
		if len(call.Args) == 1 {
			// NewRequest(args()) のように 1 つの呼び出しで全部を渡すと、引数は 1 つになる。
			return nil
		}

		return newRequests(s.texts(value{v.in, call.Args[i]}), s.texts(value{v.in, call.Args[i+1]}))
	}

	if selector, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr); ok && strings.HasPrefix(name, "("+httpRequest+").") {
		// r.WithContext(ctx) と r.Clone(ctx) は、同じリクエストを返す。
		return s.resolve(value{v.in, selector.X})
	}

	var found []request
	for _, result := range s.results(v, func(t types.Type) bool { return typeName(t) == httpRequest }) {
		found = append(found, s.resolve(result)...)
	}

	return found
}

func (s senders) results(v value, isWanted func(types.Type) bool) []value {
	call, ok := v.expr.(*ast.CallExpr)
	if !ok {
		return nil
	}

	var found []value

	for _, callee := range s.callees(v.in, call) {
		for _, values := range returns(callee.block) {
			wanted := slices.DeleteFunc(slices.Clone(values), func(expr ast.Expr) bool {
				return !isWanted(callee.typeOf(expr))
			})
			if len(wanted) > 1 {
				return nil
			}

			for _, expr := range wanted {
				found = append(found, value{callee, expr})
			}
		}
	}

	return found
}

func newRequests(methods, urls []string) []request {
	if len(methods) > 1 && len(urls) > 1 {
		// どのメソッドとどのパスを一緒に送るかは、わからない。
		methods = []string{domain.UnknownPart}
	}

	var found []request

	for _, method := range methods {
		if strings.Contains(method, domain.UnknownPart) {
			method = ""
		} else {
			method = cmp.Or(method, http.MethodGet)
		}

		for _, url := range urls {
			path := urlQuery.ReplaceAllString(urlHost.ReplaceAllString(url, ""), "")
			found = append(found, request{method, cmp.Or(path, "/")})
		}
	}

	return found
}

func (s senders) texts(v value) []string {
	var found []string

	wanted, unset := types.IsString, ""
	if isBasic(v.in.typeOf(v.expr), types.IsInteger) {
		wanted, unset = types.IsInteger, "0"
	}

	for _, held := range s.held(v) {
		if held.expr == nil {
			found = append(found, unset)

			continue
		}

		texts := s.textsOf(held, wanted)
		if len(texts) == 0 || len(texts)+len(found) > maxTexts {
			texts = []string{domain.UnknownPart}
		}

		found = append(found, texts...)
	}

	slices.Sort(found)

	return slices.Compact(found)
}

func (s senders) textsOf(v value, wanted types.BasicInfo) []string {
	if found := v.in.info.Types[v.expr].Value; found != nil {
		if found.Kind() == constant.String {
			return []string{constant.StringVal(found)}
		}

		return []string{found.ExactString()}
	}

	switch expr := v.expr.(type) {
	case *ast.BinaryExpr:
		// += のために作った式には型がないので、左の型で見る。数の計算はしない。
		if isBasic(v.in.typeOf(expr.X), types.IsString) {
			return concat(s.texts(value{v.in, expr.X}), s.texts(value{v.in, expr.Y}))
		}

	case *ast.SelectorExpr:
		if typeName(v.in.typeOf(expr.X)) == "*net/http/httptest.Server" && expr.Sel.Name == "URL" {
			return []string{serverURL}
		}

	case *ast.CallExpr:
		if _, fn := v.in.function(expr.Fun); fullName(fn) == "fmt.Sprintf" && !expr.Ellipsis.IsValid() {
			return s.formatted(v.in, expr.Args)
		}

		var found []string
		for _, result := range s.results(v, func(t types.Type) bool { return isBasic(t, wanted) }) {
			found = append(found, s.texts(result)...)
		}

		return found
	}

	return nil
}

func isBasic(t types.Type, info types.BasicInfo) bool {
	basic, ok := t.Underlying().(*types.Basic)

	return ok && basic.Info()&info != 0
}

func (s senders) formatted(in scope, args []ast.Expr) []string {
	var found []string

	formats := s.texts(value{in, args[0]})
	for _, format := range formats {
		texts, rest, end := []string{""}, args[1:], 0

		for _, at := range formatVerb.FindAllStringIndex(format, -1) {
			var part []string

			part, rest = s.printed(in, format[at[0]:at[1]], rest)

			if len(formats) > 1 && len(part) > 1 {
				part = []string{domain.UnknownPart}
			}

			texts = concat(concat(texts, []string{format[end:at[0]]}), part)
			end = at[1]
		}

		found = append(found, concat(texts, []string{format[end:]})...)
	}

	return found
}

// printed は、書式に差し込む文字列の候補と、まだ使っていない引数を返す。
func (s senders) printed(in scope, verb string, args []ast.Expr) ([]string, []ast.Expr) {
	unknown := []string{domain.UnknownPart}

	switch {
	case verb == "%%":
		return []string{"%"}, args
	case len(args) == 0, strings.ContainsAny(verb, "[*"):
		// %[2]s と %*d の後は、使う引数がずれる。
		return unknown, nil
	case isPrintedAsIs(verb, in.typeOf(args[0])):
		return s.texts(value{in, args[0]}), args[1:]
	default:
		return unknown, args[1:]
	}
}

func isPrintedAsIs(verb string, t types.Type) bool {
	// String や Error のメソッドがある型は、その結果が出る。
	if types.NewMethodSet(t).Len() > 0 {
		return false
	}

	switch verb {
	case "%s":
		return isBasic(t, types.IsString)
	case "%d":
		return isBasic(t, types.IsInteger)
	case "%v":
		return isBasic(t, types.IsString|types.IsInteger)
	default:
		return false
	}
}

func concat(lefts, rights []string) []string {
	if len(lefts) > 1 && len(rights) > 1 {
		rights = []string{domain.UnknownPart}
	}

	var found []string

	for _, left := range lefts {
		for _, right := range rights {
			found = append(found, left+right)
		}
	}

	return found
}
