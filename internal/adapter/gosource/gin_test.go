package gosource

import "testing"

const ginStub = `package gin

import "net/http"

type Context struct{ Request *http.Request }

func (c *Context) Next() {}

type HandlerFunc func(*Context)

type HandlersChain []HandlerFunc

type IRoutes interface {
	Use(...HandlerFunc) IRoutes
	Handle(string, string, ...HandlerFunc) IRoutes
	Any(string, ...HandlerFunc) IRoutes
	GET(string, ...HandlerFunc) IRoutes
	POST(string, ...HandlerFunc) IRoutes
	Match([]string, string, ...HandlerFunc) IRoutes
}

type IRouter interface {
	IRoutes
	Group(string, ...HandlerFunc) *RouterGroup
}

type RouterGroup struct{ Handlers HandlersChain }

func (g *RouterGroup) Use(...HandlerFunc) IRoutes                          { return g }
func (g *RouterGroup) Group(string, ...HandlerFunc) *RouterGroup           { return &RouterGroup{} }
func (g *RouterGroup) Handle(string, string, ...HandlerFunc) IRoutes       { return g }
func (g *RouterGroup) Any(string, ...HandlerFunc) IRoutes                  { return g }
func (g *RouterGroup) GET(string, ...HandlerFunc) IRoutes                  { return g }
func (g *RouterGroup) POST(string, ...HandlerFunc) IRoutes                 { return g }
func (g *RouterGroup) PUT(string, ...HandlerFunc) IRoutes                  { return g }
func (g *RouterGroup) PATCH(string, ...HandlerFunc) IRoutes                { return g }
func (g *RouterGroup) DELETE(string, ...HandlerFunc) IRoutes               { return g }
func (g *RouterGroup) HEAD(string, ...HandlerFunc) IRoutes                 { return g }
func (g *RouterGroup) OPTIONS(string, ...HandlerFunc) IRoutes              { return g }
func (g *RouterGroup) Match([]string, string, ...HandlerFunc) IRoutes      { return g }
func (g *RouterGroup) Static(string, string) IRoutes                       { return g }
func (g *RouterGroup) StaticFS(string, http.FileSystem) IRoutes            { return g }
func (g *RouterGroup) StaticFile(string, string) IRoutes                   { return g }

type Engine struct {
	RouterGroup
}

func New() *Engine     { return &Engine{} }
func Default() *Engine { return New() }

func (e *Engine) Use(...HandlerFunc) IRoutes                     { return e }
func (e *Engine) NoRoute(...HandlerFunc)                         {}
func (e *Engine) NoMethod(...HandlerFunc)                        {}
func (e *Engine) ServeHTTP(http.ResponseWriter, *http.Request)   {}

func Logger() HandlerFunc { return func(*Context) {} }

func WrapF(f http.HandlerFunc) HandlerFunc { return func(*Context) { f(nil, nil) } }
func WrapH(h http.Handler) HandlerFunc     { return func(*Context) { h.ServeHTTP(nil, nil) } }
`

const ginHandlers = `package app

import "github.com/gin-gonic/gin"

func get(*gin.Context)    {}
func create(*gin.Context) {}
func logging(*gin.Context) {}
func auth(*gin.Context)   {}
func audit(*gin.Context)  {}
`

func TestLoadGinEntries(t *testing.T) {
	t.Parallel()

	tests := []folderCase{
		{
			"Gin の登録だけを、レシーバの型で見分ける",
			map[string]string{
				"a.go": `package app

import "github.com/gin-gonic/gin"

type client struct{}

func (client) Get(string) client                       { return client{} }
func (client) GET(string, ...gin.HandlerFunc) client   { return client{} }
func (client) Group(string) client                     { return client{} }

func GET(string, ...gin.HandlerFunc) {}

func register(r *gin.Engine, i gin.IRouter) {
	r.GET("/get", get)
	r.POST("/post", get)
	r.PUT("/put", get)
	r.PATCH("/patch", get)
	r.DELETE("/delete", get)
	r.HEAD("/head", get)
	r.OPTIONS("/options", get)
	r.
		GET("/line", get)

	client{}.Group("/no").GET("/no", get)
	client{}.Get("/no")
	GET("/no", get)
}

func register2() {
	var i gin.IRouter = gin.Default()
	i.GET("/i", get).POST("/i", create)
	var s gin.IRoutes = gin.New()
	s.GET("/s", get)
}

func register3(r *gin.Engine) { r.GET("/users/:id", get).POST("/users/:id", create) }
`,
				"a_test.go": `package app

import (
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"
)

func fake() { gin.New().GET("/no", get) }

func TestServe(t *testing.T) {
	r := gin.New()
	register3(r)
	req, _ := http.NewRequest("GET", "/users/1", nil)
	r.ServeHTTP(nil, req)
}

func TestHandler(t *testing.T) {
	register3(gin.New())
	c := &gin.Context{}
	c.Request, _ = http.NewRequest("POST", "/users/1", nil)
	create(c)
}
`,
			},
			[]string{
				"a.go:14 GET /get -> app.get",
				"a.go:15 POST /post -> app.get",
				"a.go:16 PUT /put -> app.get",
				"a.go:17 PATCH /patch -> app.get",
				"a.go:18 DELETE /delete -> app.get",
				"a.go:19 HEAD /head -> app.get",
				"a.go:20 OPTIONS /options -> app.get",
				"a.go:22 GET /line -> app.get",
				"a.go:31 POST /i -> app.create",
				"a.go:31 GET /i -> app.get",
				"a.go:33 GET /s -> app.get",
				"a.go:36 POST /users/:id -> app.create",
				"a.go:36 GET /users/:id -> app.get",
				"a_test.go app.TestServe sends GET /users/1",
				"a.go:36 GET /users/:id is tested by [app.TestServe]",
			},
		},
		{
			"メソッドとパスが 1 つに決まらない登録",
			map[string]string{"a.go": `package app

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

const path = "/const"

var methods = []string{http.MethodGet, http.MethodHead}

func register(r *gin.Engine, p string) {
	r.Any("/any", get)
	r.Handle("PROPFIND", "/handle", get)
	r.Match([]string{"GET", "POST"}, "/match", get)
	r.Match(methods, "/variable", get)
	r.Static("/assets", "./assets")
	r.StaticFS("/fs/", http.Dir("."))
	r.StaticFile("/favicon.ico", "./favicon.ico")
	r.NoRoute(get)
	r.NoMethod(auth, get)
	r.GET(path+"/x", get)
	r.OPTIONS("/*any")

	for _, m := range methods {
		r.Handle(m, "/loop", get)
	}
	r.Match([]string{"GET", p}, "/some", get)
	r.GET(p, get)
	r.GET("/v1"+p, get)
	r.Static(p, ".")
	r.GET(pair())
}

func pair() (string, gin.HandlerFunc) { return "/pair", get }
`},
			[]string{
				"a.go:14 /any -> app.get",
				"a.go:15 PROPFIND /handle -> app.get",
				"a.go:16 GET /match -> app.get",
				"a.go:16 POST /match -> app.get",
				"a.go:17 GET /variable -> app.get",
				"a.go:17 HEAD /variable -> app.get",
				"a.go:18 GET /assets/*filepath -> ?",
				"a.go:18 HEAD /assets/*filepath -> ?",
				"a.go:19 GET /fs/*filepath -> ?",
				"a.go:19 HEAD /fs/*filepath -> ?",
				"a.go:20 GET /favicon.ico -> ?",
				"a.go:20 HEAD /favicon.ico -> ?",
				"a.go:21 ? -> app.get",
				"a.go:22 ? -> app.get [app.auth]",
				"a.go:23 GET /const/x -> app.get",
				"a.go:24 OPTIONS /*any -> ?",
				"a.go:27 ? -> app.get",
				"a.go:29 ? -> app.get",
				"a.go:30 ? -> app.get",
				"a.go:31 ? -> app.get",
				"a.go:32 ? -> ?",
				"a.go:33 ? -> ?",
			},
		},
		{
			"パスを、Gin と同じ決まりでつなげる",
			map[string]string{"a.go": `package app

import "github.com/gin-gonic/gin"

func register(r *gin.Engine) {
	r.GET("version", get)
	r.GET("", get)
	r.GET("/", get)
	v1 := r.Group("/v1")
	{
		v1.POST("/orders", create)
		v1.GET("", get)
		v1.GET("/", get)
		v1.GET("users/", get)
	}
	r.Group("/a").Group("b/").Group("").GET("//c", get)
	r.Group("/plugin/").GET("/:id/*any", get)
	(v1).Group("/admin").Use(auth).GET("/x", get)
}
`},
			[]string{
				"a.go:6 GET /version -> app.get",
				"a.go:7 GET / -> app.get",
				"a.go:8 GET / -> app.get",
				"a.go:11 POST /v1/orders -> app.create",
				"a.go:12 GET /v1 -> app.get",
				"a.go:13 GET /v1/ -> app.get",
				"a.go:14 GET /v1/users/ -> app.get",
				"a.go:16 GET /a/b/c -> app.get",
				"a.go:17 GET /plugin/:id/*any -> app.get",
				"a.go:18 GET /v1/admin/x -> app.get [app.auth]",
			},
		},
		{
			"関数の引数に渡したルーターは、渡した所ごとの入口にする",
			map[string]string{"a.go": `package app

import "github.com/gin-gonic/gin"

type routes interface{ Init(int, *gin.RouterGroup) }

type orders struct{}

func (orders) Init(_ int, rg *gin.RouterGroup) { rg.Group("orders").GET("/:id", get) }

type users struct{}

func (*users) Init(_ int, rg *gin.RouterGroup) { rg.GET("/users", get) }

func Register() *gin.Engine {
	r := gin.New()
	ping(r.Group("/v1"), r)
	ping(r.Group("/v2"), r)
	for _, each := range []routes{orders{}, &users{}} {
		each.Init(1, r.Group("/api"))
	}
	(*users).Init(nil, 1, r.Group("/admin"))
	return r
}

func ping(rg *gin.RouterGroup, root gin.IRouter) {
	nested(rg.Group("/nested"))
	root.GET("/ping", get)
}

func nested(rg gin.IRoutes) { rg.GET("/x", get) }

func embedded(r *gin.Engine) {
	r.Use(auth)
	whole(&r.RouterGroup)
	r.RouterGroup.GET("/direct", get)
}

func whole(rg *gin.RouterGroup) { rg.GET("/whole", get) }

func expression(r *gin.Engine) { (*users).Both(nil, r.Group("/1"), r.Group("/2")) }

func (*users) Both(one, two *gin.RouterGroup) {
	one.GET("/one", get)
	two.GET("/two", get)
}
`, "a_test.go": `package app

import "github.com/gin-gonic/gin"

func fake(r *gin.Engine) { ping(r.Group("/no"), r) }
`},
			[]string{
				"a.go:9 GET /api/orders/:id -> app.get",
				"a.go:13 GET …/users -> app.get",
				"a.go:28 GET /ping -> app.get",
				"a.go:31 GET /v1/nested/x -> app.get",
				"a.go:31 GET /v2/nested/x -> app.get",
				"a.go:36 GET /direct -> app.get [app.auth]",
				"a.go:39 GET /whole -> app.get [app.auth]",
				"a.go:44 GET /1/one -> app.get",
				"a.go:45 GET /2/two -> app.get",
			},
		},
		{
			"フィールドとパッケージの変数に入れたルーターをたどる",
			map[string]string{"a.go": `package app

import "github.com/gin-gonic/gin"

var V1, V2 *gin.RouterGroup

var V3 = gin.New().Group("/v3")

type server struct {
	engine *gin.Engine
	api    *gin.RouterGroup
	other  *gin.RouterGroup
}

func newServer() *server {
	r := gin.New()
	V1 = r.Group("/v1")
	V2 = r.Group("/v2")
	return &server{engine: r, api: r.Group("/api")}
}

func (s *server) routes() {
	s.engine.GET("/engine", get)
	s.api.GET("/x", get)
	s.other.GET("/x", get)
	V1.GET("/x", get)
	V2.GET("/x", get)
	V3.GET("/x", get)
}

func change(r *gin.Engine) { V2 = r.Group("/changed") }
`},
			[]string{
				"a.go:23 GET /engine -> app.get",
				"a.go:24 GET /api/x -> app.get",
				"a.go:25 GET …/x -> app.get",
				"a.go:26 GET /v1/x -> app.get",
				"a.go:27 GET …/x -> app.get",
				"a.go:28 GET /v3/x -> app.get",
			},
		},
		{
			"接頭辞が決まらなければ、決まらない部分を … にする",
			map[string]string{"a.go": `package app

import "github.com/gin-gonic/gin"

type plugin interface{ Init(*gin.RouterGroup) }

type public struct{}

func (public) Init(rg *gin.RouterGroup) { rg.GET("/public", get) }

type private struct{}

func (private) Init(rg *gin.RouterGroup) { rg.GET("/private", get) }

func register(r *gin.Engine, prefix string, ok bool, groups ...*gin.RouterGroup) {
	r.Group(prefix).Group("/a").GET("/b", get)
	groups[0].GET("/c", get)

	v := r.Group("/v1")
	if ok {
		v = r.Group("/v2")
	}
	v.GET("/d", get)

	each := func(rg *gin.RouterGroup) { rg.GET("/e", get) }
	each(v)

	for _, rg := range groups {
		rg.GET("/f", get)
	}
	made().GET("/g", get)

	p := r.Group("/p")
	change(&p)
	p.GET("/h", get)
}

func change(p **gin.RouterGroup) { *p = gin.New().Group("/q") }

func made() *gin.RouterGroup { return gin.New().Group("/made") }

func unused(rg *gin.RouterGroup) { rg.GET("/i", get) }

func again(rg *gin.RouterGroup, n int) {
	rg.GET("/j", get)
	if n > 0 {
		again(rg.Group("/again"), n-1)
	}
}

func start(r *gin.Engine) {
	again(r.Group("/start"), 3)
	for _, p := range []plugin{public{}} {
		p.Init(r.Group("/public"))
	}
	for _, p := range []plugin{private{}} {
		p.Init(r.Group("/private"))
	}
	replaced(r.Group("/x"))
}

func replaced(rg *gin.RouterGroup) {
	rg = rg.Group("/y")
	rg.GET("/k", get)
}
`},
			[]string{
				"a.go:9 GET …/public -> app.get",
				"a.go:13 GET …/private -> app.get",
				"a.go:16 GET …/a/b -> app.get",
				"a.go:17 GET …/c -> app.get",
				"a.go:23 GET …/d -> app.get",
				"a.go:25 GET …/e -> app.get",
				"a.go:29 GET …/f -> app.get",
				"a.go:31 GET …/g -> app.get",
				"a.go:35 GET …/h -> app.get",
				"a.go:42 GET …/i -> app.get",
				"a.go:45 GET …/again/j -> app.get",
				"a.go:45 GET /start/j -> app.get",
				"a.go:64 GET …/k -> app.get",
			},
		},
		{
			"受け付ける関数を、書き方ごとに見つける",
			map[string]string{"a.go": `package app

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

type api struct{ fn gin.HandlerFunc }

func (*api) Show(*gin.Context) {}

func (*api) Make() gin.HandlerFunc { return func(*gin.Context) {} }

func (*api) Named() func(*gin.Context) { return get }

func wrap(h func(*gin.Context) error) gin.HandlerFunc { return func(c *gin.Context) { _ = h(c) } }

func fail(*gin.Context) error { return nil }

func plain(http.ResponseWriter, *http.Request) {}

type page struct{}

func (page) ServeHTTP(http.ResponseWriter, *http.Request) {}

func register(r *gin.Engine, a *api, given ...gin.HandlerFunc) {
	r.GET("/func", get)
	r.GET("/method", a.Show)
	r.GET("/make", a.Make())
	r.GET("/named", a.Named())
	r.GET("/literal", func(*gin.Context) {})
	r.GET("/wrap", wrap(fail))
	r.GET("/wrapf", gin.WrapF(plain))
	r.GET("/wraph", gin.WrapH(page{}))
	r.GET("/convert", gin.HandlerFunc(get))
	show := func(c *gin.Context) { get(c) }
	r.GET("/variable", show)
	list := []gin.HandlerFunc{auth, get}
	r.GET("/list", list...)

	r.GET("/unknown", a.fn)
	r.GET("/given", given...)
	r.GET("/engine", gin.WrapH(r))
	r.GET("/outside", gin.Logger())
	r.GET("/changed", changed...)
}

var changed = []gin.HandlerFunc{auth}

func init() { changed = append(changed, get) }
`},
			[]string{
				"a.go:28 GET /func -> app.get",
				"a.go:29 GET /method -> (*app.api).Show",
				"a.go:30 GET /make -> (*app.api).Make",
				"a.go:31 GET /named -> app.get",
				"a.go:32 GET /literal -> app.register",
				"a.go:33 GET /wrap -> app.fail [app.wrap]",
				"a.go:34 GET /wrapf -> app.plain",
				"a.go:35 GET /wraph -> (app.page).ServeHTTP",
				"a.go:36 GET /convert -> app.get",
				"a.go:38 GET /variable -> app.register",
				"a.go:40 GET /list -> app.get [app.auth]",
				"a.go:42 GET /unknown -> ?",
				"a.go:43 GET /given -> ?",
				"a.go:44 GET /engine -> ?",
				"a.go:45 GET /outside -> ?",
				"a.go:46 GET /changed -> ?",
			},
		},
		{
			"Middleware を、外側から順に並べる。Use は、後の登録と Group にだけ効く",
			map[string]string{"a.go": `package app

import "github.com/gin-gonic/gin"

func role(string) gin.HandlerFunc { return func(*gin.Context) {} }

func register() {
	r := gin.Default()
	r.GET("/before", get)
	r.Use(gin.Logger(), logging)
	early := r.Group("/early")
	r.Use(audit)
	late := r.Group("/late", auth)
	late.Use(role("a")).Use(audit)
	early.GET("/x", get)
	late.GET("/x", role("b"), get)
	r.GET("/x", get)
	r.Group("/chain").Use(auth).GET("/x", audit, get)

	setup(late)
	late.GET("/y", get)
	users(r.Group("/users"))
	r.GET("/z", get)
	r.Use([]gin.HandlerFunc{auth}...)
	users(r.Group("/people"))
}

type server struct{ rg *gin.RouterGroup }

func two(a, b server, groups []*gin.RouterGroup) {
	a.rg.Use(auth)
	b.rg.GET("/b", get)
	groups[0].Use(auth)
	groups[1].GET("/c", get)
}

func setup(rg *gin.RouterGroup) {
	setup(rg)
	rg.Use(logging)
	rg.Group("/other").Use(auth)
}

func users(rg *gin.RouterGroup) {
	rg.Use(role("c"))
	rg.GET("", get)
}
`},
			[]string{
				"a.go:9 GET /before -> app.get",
				"a.go:15 GET /early/x -> app.get [app.logging]",
				"a.go:16 GET /late/x -> app.get [app.logging app.audit app.auth app.role app.audit app.role]",
				"a.go:17 GET /x -> app.get [app.logging app.audit]",
				"a.go:18 GET /chain/x -> app.get [app.logging app.audit app.auth app.audit]",
				"a.go:21 GET /late/y -> app.get [app.logging app.audit app.auth app.role app.audit app.logging]",
				"a.go:23 GET /z -> app.get [app.logging app.audit]",
				"a.go:32 GET …/b -> app.get",
				"a.go:34 GET …/c -> app.get",
				"a.go:45 GET /users -> app.get [app.logging app.audit app.role]",
				"a.go:45 GET /people -> app.get [app.logging app.audit app.auth app.role]",
			},
		},
		{
			"パッケージの変数の初めの値の中で渡したルーターも、たどる",
			map[string]string{"a.go": `package app

import "github.com/gin-gonic/gin"

type server struct{ group *gin.RouterGroup }

type admin struct{ group *gin.RouterGroup }

var app = server{group: gin.New().Group("/api")}

var root = &admin{group: gin.New().Group("/admin")}

var start = func(r *gin.Engine) { mount(r.Group("/start")) }

func register() {
	app.group.GET("/orders", get)
	root.group.GET("/users", get)
}

func diagnostics(r *gin.Engine) server { return server{group: r.Group("/diagnostics")} }

func mount(rg *gin.RouterGroup) { rg.GET("/x", get) }
`, "a_test.go": `package app

import "github.com/gin-gonic/gin"

var fake = admin{group: gin.New().Group("/no")}
`},
			[]string{
				"a.go:16 GET …/orders -> app.get",
				"a.go:17 GET /admin/users -> app.get",
				"a.go:22 GET /start/x -> app.get",
			},
		},
		{
			"Gin と net/http のハンドラーを両方受け取る関数では、返すものと同じ種類のほうにつなげる",
			map[string]string{"a.go": `package app

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

type page struct{ audit gin.HandlerFunc }

func (*page) ServeHTTP(http.ResponseWriter, *http.Request) {}

func serve(http.ResponseWriter, *http.Request) {}

func bridge(audit func(*gin.Context), next http.HandlerFunc) http.Handler { return next }

func toGin(log http.HandlerFunc, next gin.HandlerFunc) gin.HandlerFunc { return next }

func each(next http.HandlerFunc, audits ...gin.HandlerFunc) http.Handler { return next }

func hooked(audit func(*gin.Context)) http.Handler {
	return http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
}

func pair() (http.Handler, gin.HandlerFunc) { return http.HandlerFunc(serve), get }

func register(mux *http.ServeMux, r *gin.Engine) {
	mux.Handle("GET /orders", bridge(audit, serve))
	mux.Handle("/each", each(serve, audit, auth))
	mux.Handle("/hooked", hooked(audit))
	mux.Handle("/literal", &page{audit: audit})
	h, _ := pair()
	mux.Handle("/pair", h)

	r.GET("/gin", toGin(serve, get))
	r.GET("/wrapped", gin.WrapH(bridge(audit, serve)))
	_, g := pair()
	r.GET("/pair", g)
}
`},
			[]string{
				"a.go:28 GET /orders -> app.serve [app.bridge]",
				"a.go:29 /each -> app.serve [app.each]",
				"a.go:30 /hooked -> app.hooked",
				"a.go:31 /literal -> (*app.page).ServeHTTP",
				"a.go:33 /pair -> app.serve",
				"a.go:35 GET /gin -> app.get [app.toGin]",
				"a.go:36 GET /wrapped -> app.serve [app.bridge]",
				"a.go:38 GET /pair -> ?",
			},
		},
		{
			"中で別の Engine に登録する関数で包むと、受け付ける関数を空にする",
			map[string]string{"a.go": `package app

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func serve(http.ResponseWriter, *http.Request) {}

func newRouter(health http.HandlerFunc) http.Handler {
	r := gin.New()
	r.GET("/health", gin.WrapF(health))
	return r
}

func grouped(next http.HandlerFunc) http.Handler {
	gin.New().Group("/internal").Use(auth)
	return next
}

func register(mux *http.ServeMux, r *gin.Engine) {
	mux.Handle("/grouped", grouped(serve))
	mux.Handle("/", newRouter(serve))
	r.GET("/outer", gin.WrapH(newRouter(serve)))
}
`},
			[]string{
				"a.go:13 GET /health -> ?",
				"a.go:23 /grouped -> app.serve [app.grouped]",
				"a.go:24 / -> ?",
				"a.go:25 GET /outer -> ?",
			},
		},
		{
			"補助の関数を通って、どの接頭辞が届くかわからなくなれば、決まらない部分を … にする",
			map[string]string{"a.go": `package app

import "github.com/gin-gonic/gin"

type module interface{ register(*gin.RouterGroup) }

type login struct{}

func (login) register(rg *gin.RouterGroup) { rg.POST("/login", create) }

type users struct{}

func (users) register(rg *gin.RouterGroup) { rg.GET("/users", get) }

func mount(rg *gin.RouterGroup, modules ...module) {
	for _, m := range modules {
		m.register(rg)
	}
}

type base struct{ rg *gin.RouterGroup }

func newBase(rg *gin.RouterGroup) base { return base{rg: rg} }

type orders struct{ base }

type items struct{ base }

func (o *orders) routes() { o.rg.GET("/orders", get) }

func (i *items) routes() {
	sub := i.rg.Group("/sub")
	sub.GET("/items", get)
}

func local(rg *gin.RouterGroup) {
	sub := rg.Group("/sub")
	sub.GET("/local", get)
}

func run(r *gin.Engine) {
	mount(r.Group("/public"), login{})
	mount(r.Group("/private", auth), users{})
	(&orders{newBase(r.Group("/a"))}).routes()
	(&items{newBase(r.Group("/b"))}).routes()
	local(r.Group("/a"))
	local(r.Group("/b"))
}
`},
			[]string{
				"a.go:9 POST …/login -> app.create",
				"a.go:13 GET …/users -> app.get",
				"a.go:29 GET …/orders -> app.get",
				"a.go:33 GET …/sub/items -> app.get",
				"a.go:38 GET /a/sub/local -> app.get",
				"a.go:38 GET /b/sub/local -> app.get",
			},
		},
		{
			"1 つの変数に 2 回以上入れたルーターの登録は、1 つの入口にし、決まらない Middleware を並べない",
			map[string]string{"a.go": `package app

import "github.com/gin-gonic/gin"

func register(r *gin.Engine, ok bool) {
	g := r.Group("/api", auth)
	g.GET("/first", get)
	g = r.Group("/api", audit)
	g.GET("/second", get)

	r.Use(logging)
	common := r.Group("/common", auth, role())
	if ok {
		common = r.Group("/common", audit, role())
	}
	common.GET("/x", get)

	users(r.Group("/users", auth))
	users(r.Group("/users", audit))
}

func role() gin.HandlerFunc { return func(*gin.Context) {} }

func users(rg *gin.RouterGroup) { rg.GET("", get) }
`},
			[]string{
				"a.go:7 GET /api/first -> app.get",
				"a.go:9 GET /api/second -> app.get",
				"a.go:16 GET /common/x -> app.get [app.logging app.role]",
				"a.go:24 GET /users -> app.get [app.logging app.auth]",
				"a.go:24 GET /users -> app.get [app.logging app.audit]",
			},
		},
		{
			"Use に書いた関数リテラルからは、その中で呼ぶ関数だけが届く",
			map[string]string{"a.go": `package app

import "github.com/gin-gonic/gin"

func changedCheck()           {}
func changedVersion()         {}
func changedGet(*gin.Context) {}

func New() {
	r := gin.New()
	r.Use(func(*gin.Context) { changedCheck() })
	r.GET("/get", changedGet)
	r.GET("/version", func(*gin.Context) { changedVersion() })
	register(r.Group("/api"))
}

func register(rg *gin.RouterGroup) { rg.GET("/x", get) }
`},
			[]string{
				"a.go:12 GET /get -> app.changedGet [app.New]",
				"a.go:13 GET /version -> app.New [app.New]",
				"a.go:17 GET /api/x -> app.get [app.New]",
				"a.go:5 app.changedCheck reaches GET /get, GET /version, GET /api/x",
				"a.go:6 app.changedVersion reaches GET /version",
				"a.go:7 app.changedGet reaches GET /get",
			},
		},
		{
			"関数リテラルの位置だけが違う登録は 1 件にし、どのリテラルの中から呼ぶ関数も届く",
			map[string]string{"a.go": `package app

import "github.com/gin-gonic/gin"

func changedA() {}
func changedB() {}

type server struct{ group *gin.RouterGroup }

func New(ok bool) {
	r, s := gin.New(), &server{}
	if ok {
		mount(r.Group("/api", func(*gin.Context) { changedA() }))
		s.group = r.Group("/field", func(*gin.Context) { changedA() })
	} else {
		mount(r.Group("/api", func(*gin.Context) { changedB() }))
		s.group = r.Group("/field", func(*gin.Context) { changedB() })
	}
	s.routes()
}

func mount(g *gin.RouterGroup) { g.GET("/items", get) }

func (s *server) routes() { s.group.GET("/x", get) }
`},
			[]string{
				"a.go:22 GET /api/items -> app.get [app.New]",
				"a.go:24 GET /field/x -> app.get [app.New]",
				"a.go:5 app.changedA reaches GET /api/items, GET /field/x",
				"a.go:6 app.changedB reaches GET /api/items, GET /field/x",
			},
		},
		{
			"マップのキーに書いたルーターを、代入とみなさない",
			map[string]string{"a.go": `package app

import "github.com/gin-gonic/gin"

type server struct{ group *gin.RouterGroup }

func register(r *gin.Engine) {
	g := r.Group("/api")
	_ = map[*gin.RouterGroup]string{g: "api"}
	g.GET("/orders", get)

	servers := []*server{{group: r.Group("/pointer")}}
	servers[0].group.GET("/x", get)
}
`},
			[]string{
				"a.go:10 GET /api/orders -> app.get",
				"a.go:13 GET /pointer/x -> app.get",
			},
		},
	}

	for _, tc := range tests {
		tc.files["handlers.go"] = ginHandlers
	}

	assertCases(t, "entries", entriesOf, ginModule(), tests)
}

func TestLoadGinEntriesWithBrokenPackage(t *testing.T) {
	t.Parallel()

	files := ginModule()
	files["handlers.go"] = ginHandlers
	files["a.go"] = `package app

import "github.com/gin-gonic/gin"

func Register(rg *gin.RouterGroup) { rg.GET("/x", get) }
`
	files["bad/bad.go"] = `package bad

import (
	"example.com/app"
	"github.com/gin-gonic/gin"
)

func Run(r *gin.Engine) {
	app.Register(r.Group("/v1"))
	r.GET(1, missing)
	r.Handle()
	r.Group().GET("/x")
}
`
	files["uses/uses.go"] = `package uses

import (
	"example.com/app/bad"
	"github.com/gin-gonic/gin"
)

func Run(r *gin.Engine) {
	r.GET("/uses", bad.Missing)
	bad.Missing.GET("/x")
}
`

	got, err := Load(t.Context(), writeModule(t, files), nil)
	if err != nil {
		t.Fatal(err)
	}

	assertSame(t, "entries", entryLines(got.Entries), []string{"a.go:5 GET …/x -> app.get"})
}

func ginModule() map[string]string {
	return map[string]string{
		"go.mod": goMod + "\nrequire github.com/gin-gonic/gin v1.10.0\n\n" +
			"replace github.com/gin-gonic/gin => ./testdata/gin\n",
		"testdata/gin/go.mod": "module github.com/gin-gonic/gin\n\ngo 1.27.0\n",
		"testdata/gin/gin.go": ginStub,
	}
}
