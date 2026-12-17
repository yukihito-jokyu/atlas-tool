package gosource

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

func TestLoadEntries(t *testing.T) {
	t.Parallel()

	assertCases(t, "entries", entriesOf, map[string]string{"go.mod": goMod}, []folderCase{
		{
			"net/http の登録だけを、関数の型で見分ける",
			map[string]string{
				"a.go": `package app

import "net/http"

type router struct{}

func (router) Handle(string, http.Handler)         {}
func (router) HandleFunc(string, http.HandlerFunc) {}

func Handle(string, http.Handler) {}

type server struct{ *http.ServeMux }

func get(http.ResponseWriter, *http.Request) {}

func register(mux *http.ServeMux, s server) {
	mux.Handle("/a", http.HandlerFunc(get))
	mux.HandleFunc("/b", get)
	http.Handle("/c", http.HandlerFunc(get))
	http.HandleFunc("/d", get)
	s.HandleFunc("/e", get)
	(*http.ServeMux).HandleFunc(mux, "/f", get)
	mux.
		HandleFunc("/g", get)

	router{}.Handle("/no", http.HandlerFunc(get))
	router{}.HandleFunc("/no", get)
	Handle("/no", http.HandlerFunc(get))
	http.ListenAndServe(":8080", mux)
	http.ListenAndServe(":8080", http.HandlerFunc(get))
}
`,
				"a_test.go": `package app

import "net/http"

func fake() { http.HandleFunc("/no", get) }
`,
				"b_test.go": `package app_test

import "net/http"

func fake() { http.HandleFunc("/no", func(http.ResponseWriter, *http.Request) {}) }
`,
				"z.go": `package app

import "net/http"

func last() { http.HandleFunc("/z", get) }
`,
				"api/api.go": `package api

import "net/http"

func Register() { http.HandleFunc("/api", func(http.ResponseWriter, *http.Request) {}) }
`,
			},
			[]string{
				"a.go:17 /a -> app.get",
				"a.go:18 /b -> app.get",
				"a.go:19 /c -> app.get",
				"a.go:20 /d -> app.get",
				"a.go:21 /e -> app.get",
				"a.go:22 /f -> app.get",
				"a.go:24 /g -> app.get",
				"api/api.go:5 /api -> api.Register",
				"z.go:5 /z -> app.get",
			},
		},
		{
			"パターンを、メソッドとパスに分ける。値が決まらなければ、登録だけを残す",
			map[string]string{"a.go": `package app

import (
	"fmt"
	"net/http"
)

const base = "/v1"

type route struct {
	path   string
	handle http.HandlerFunc
}

func get(http.ResponseWriter, *http.Request) {}

func pair() (string, http.Handler) { return "/x", nil }

func register(prefix string) {
	http.HandleFunc("/", get)
	http.HandleFunc("POST /orders/{id}", get)
	http.HandleFunc("GET  \t/{$}", get)
	http.HandleFunc("GET example.com/x/", get)
	http.HandleFunc("example.com/", get)
	http.HandleFunc(http.MethodPut+" "+base+"/x", get)
	http.HandleFunc(prefix+"/x", get)
	http.HandleFunc(fmt.Sprintf("GET %s", base), get)
	http.Handle(pair())
	for _, r := range []route{{"/a", get}, {"/b", get}} {
		http.HandleFunc(r.path, r.handle)
	}
}

func helper(path string, h http.HandlerFunc) { http.HandleFunc(path, h) }

func useHelper() { helper("/helped", get) }
`},
			[]string{
				"a.go:20 / -> app.get",
				"a.go:21 POST /orders/{id} -> app.get",
				"a.go:22 GET /{$} -> app.get",
				"a.go:23 GET example.com/x/ -> app.get",
				"a.go:24 example.com/ -> app.get",
				"a.go:25 PUT /v1/x -> app.get",
				"a.go:26 ? -> app.get",
				"a.go:27 ? -> app.get",
				"a.go:28 ? -> ?",
				"a.go:30 ? -> ?",
				"a.go:34 ? -> ?",
			},
		},
		{
			"Middleware で包んだ関数から、元の関数を見つける",
			map[string]string{"a.go": `package app

import (
	"context"
	"net/http"
	"time"
)

type app struct{ wrapped func(http.Handler) http.Handler }

func (app) get(http.ResponseWriter, *http.Request)                          {}
func (app) fail(http.ResponseWriter, *http.Request) error                   { return nil }
func (app) read(http.ResponseWriter, *http.Request, int) (any, error)       { return nil, nil }
func (app) later(context.Context, http.ResponseWriter, *http.Request) error { return nil }

func (app) auth(next http.Handler) http.Handler { return logging(next) }

func logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { next.ServeHTTP(w, r) })
}

func timeout(int) func(http.HandlerFunc) http.HandlerFunc {
	return func(next http.HandlerFunc) http.HandlerFunc { return next }
}

func adapt(func(http.ResponseWriter, *http.Request) error) http.HandlerFunc { return nil }

func typed[T any](func(http.ResponseWriter, *http.Request, T) (any, error), T) http.Handler { return nil }

func withContext(func(context.Context, http.ResponseWriter, *http.Request) error) http.Handler { return nil }

func withHook(next http.Handler, onError func(http.ResponseWriter, *http.Request, error)) http.Handler {
	return next
}

func either(first, second http.Handler) http.Handler {
	return http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
}

type failing func(http.ResponseWriter, *http.Request) error

func (f failing) ServeHTTP(w http.ResponseWriter, r *http.Request) { _ = f(w, r) }

func register(a app) {
	get := http.HandlerFunc(a.get)
	http.Handle("/one", logging(get))
	http.Handle("/many", logging(a.auth(get)))
	http.Handle("/args", timeout(5)(a.get))
	http.Handle("/std", http.StripPrefix("/std", logging(http.TimeoutHandler(get, time.Second, ""))))
	http.Handle("/adapt", adapt(a.fail))
	http.Handle("/typed", typed(a.read, 1))
	http.Handle("/context", withContext(a.later))
	http.Handle("/hook", withHook(get, nil))
	http.Handle("/convert", failing(a.fail))
	http.Handle("/field", a.wrapped(get))
	http.HandleFunc("/serve", logging(get).ServeHTTP)
	http.Handle("/either", logging(either(get, get)))

	wrap := timeout(1)
	guard := func(next http.HandlerFunc) http.Handler { return a.auth(next) }
	inline := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { next.ServeHTTP(w, r) })
	}
	http.Handle("/made", wrap(a.get))
	http.Handle("/guard", guard(a.get))
	http.Handle("/inline", inline(inline(get)))
}
`},
			[]string{
				"a.go:46 /one -> (app.app).get [app.logging]",
				"a.go:47 /many -> (app.app).get [app.logging (app.app).auth]",
				"a.go:48 /args -> (app.app).get [app.timeout]",
				"a.go:49 /std -> (app.app).get [app.logging]",
				"a.go:50 /adapt -> (app.app).fail [app.adapt]",
				"a.go:51 /typed -> (app.app).read [app.typed]",
				"a.go:52 /context -> (app.app).later [app.withContext]",
				"a.go:53 /hook -> (app.app).get [app.withHook]",
				"a.go:54 /convert -> (app.app).fail [(app.failing).ServeHTTP]",
				"a.go:55 /field -> (app.app).get",
				"a.go:56 /serve -> (app.app).get [app.logging]",
				"a.go:57 /either -> ? [app.logging]",
				"a.go:64 /made -> (app.app).get [app.timeout]",
				"a.go:65 /guard -> (app.app).get [(app.app).auth]",
				"a.go:66 /inline -> (app.app).get [app.register app.register]",
			},
		},
		{
			"設定用の関数は、受け付ける関数にしない",
			map[string]string{"a.go": `package app

import (
	"context"
	"net/http"
)

type app struct{}

type option func(*app)

func (app) get(http.ResponseWriter, *http.Request)                  {}
func (app) onError(http.ResponseWriter, *http.Request, error)       {}
func (app) run(context.Context, *http.Request) (any, error)         { return nil, nil }
func (app) serve(name string, run func(context.Context, *http.Request) (any, error)) http.HandlerFunc {
	return func(http.ResponseWriter, *http.Request) { run(nil, nil) }
}

func quiet(*app) {}

func build(opts ...option) http.Handler {
	return http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
}

func hooked(onError func(http.ResponseWriter, *http.Request, error)) http.Handler {
	return http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
}

func logging(next http.Handler, opts ...option) http.Handler { return next }

func register(a app) {
	http.Handle("/options", build(quiet))
	http.Handle("/hook", hooked(a.onError))
	http.Handle("/both", logging(http.HandlerFunc(a.get), quiet))
	http.Handle("/run", a.serve("run", a.run))
}
`},
			[]string{
				"a.go:32 /options -> app.build",
				"a.go:33 /hook -> app.hooked",
				"a.go:34 /both -> (app.app).get [app.logging]",
				"a.go:35 /run -> (app.app).serve",
			},
		},
		{
			"ServeHTTP を持つ値と、ハンドラーを返す関数から、受け付ける関数を見つける",
			map[string]string{
				"a.go": `package app

import (
	"errors"
	"net/http"

	"example.com/app/api"
)

type page struct{ title string }

func (*page) ServeHTTP(http.ResponseWriter, *http.Request) {}

type outer struct{ *page }

type logger struct{ next http.Handler }

func (l *logger) ServeHTTP(w http.ResponseWriter, r *http.Request) { l.next.ServeHTTP(w, r) }

type embedded struct{ http.Handler }

type box[T any] struct{ v T }

func (box[T]) ServeHTTP(http.ResponseWriter, *http.Request) {}

func get(http.ResponseWriter, *http.Request) {}

func newPage() *page { return &page{} }

func newHandler(ok bool) (http.Handler, error) {
	if !ok {
		return nil, errors.New("no")
	}
	return &page{}, nil
}

func newLogger(next http.Handler) *logger { return &logger{next: next} }

func choose(ok bool) http.Handler {
	if ok {
		return &page{}
	}
	return http.HandlerFunc(get)
}

func same(ok bool) http.HandlerFunc {
	if ok {
		return get
	}
	return http.HandlerFunc(get)
}

func both() (http.HandlerFunc, http.Handler) { return get, &page{} }

func again() http.Handler { return again() }

func register(p *page, any http.Handler) {
	http.Handle("/value", &page{})
	http.Handle("/outer", outer{p})
	http.Handle("/param", p)
	http.Handle("/new", newPage())
	http.Handle("/builtin", new(page))
	http.Handle("/generic", box[int]{})
	http.Handle("/method", http.HandlerFunc(p.ServeHTTP))
	http.Handle("/package", api.Handler("x"))
	http.Handle("/wrapped", api.Wrapped())
	http.Handle("/logger", newLogger(http.HandlerFunc(get)))
	if h, err := newHandler(true); err == nil {
		http.Handle("/error", h)
		http.HandleFunc("/serve", h.ServeHTTP)
	}

	http.Handle("/literal", &logger{next: p})
	http.Handle("/positional", &logger{p})
	http.Handle("/embedded", embedded{p})
	http.Handle("/choose", choose(true))
	http.Handle("/same", same(true))
	http.Handle("/again", again())
	_, second := both()
	http.Handle("/second", second)
	http.Handle("/unknown", any)
	http.Handle("/std", http.NotFoundHandler())
	http.Handle("/nil", nil)
}
`,
				"api/api.go": `package api

import "net/http"

func Handler(name string) http.HandlerFunc {
	handle := func(http.ResponseWriter, *http.Request) {
		_ = func() int { return 1 }
	}
	return handle
}

func Wrapped() http.Handler { return logging(http.HandlerFunc(get)) }

func logging(next http.Handler) http.Handler { return next }

func get(http.ResponseWriter, *http.Request) {}
`,
			},
			[]string{
				"a.go:58 /value -> (*app.page).ServeHTTP",
				"a.go:59 /outer -> (*app.page).ServeHTTP",
				"a.go:60 /param -> (*app.page).ServeHTTP",
				"a.go:61 /new -> (*app.page).ServeHTTP",
				"a.go:62 /builtin -> (*app.page).ServeHTTP",
				"a.go:63 /generic -> (app.box[T]).ServeHTTP",
				"a.go:64 /method -> (*app.page).ServeHTTP",
				"a.go:65 /package -> api.Handler",
				"a.go:66 /wrapped -> api.get [api.logging]",
				"a.go:67 /logger -> app.get [app.newLogger]",
				"a.go:69 /error -> (*app.page).ServeHTTP",
				"a.go:70 /serve -> (*app.page).ServeHTTP",
				"a.go:73 /literal -> ?",
				"a.go:74 /positional -> ?",
				"a.go:75 /embedded -> ?",
				"a.go:76 /choose -> ?",
				"a.go:77 /same -> app.get",
				"a.go:78 /again -> ?",
				"a.go:80 /second -> ?",
				"a.go:81 /unknown -> ?",
				"a.go:82 /std -> ?",
				"a.go:83 /nil -> ?",
			},
		},
		{
			"登録の所に書いた関数リテラルと、変数に入れた関数",
			map[string]string{"a.go": `package app

import "net/http"

type getter interface {
	get(http.ResponseWriter, *http.Request)
}

type one struct{}

func (one) get(http.ResponseWriter, *http.Request) {}

func get(http.ResponseWriter, *http.Request)  {}
func post(http.ResponseWriter, *http.Request) {}

func logging(next http.Handler) http.Handler { return next }

type repeat func(http.Handler) repeat

func (repeat) ServeHTTP(http.ResponseWriter, *http.Request) {}

var atStart = http.HandlerFunc(get)

func register(g getter, param http.Handler, ok bool) {
	http.HandleFunc("/literal", func(http.ResponseWriter, *http.Request) { post(nil, nil) })
	literal := func(http.ResponseWriter, *http.Request) {}
	http.HandleFunc("/variable", literal)
	func() { http.HandleFunc("/inside", literal) }()
	var later http.Handler
	later = http.HandlerFunc(get)
	http.Handle("/later", later)
	http.HandleFunc("/interface", g.get)

	changed := get
	if ok {
		changed = post
	}
	http.HandleFunc("/changed", changed)
	if ok {
		param = http.HandlerFunc(post)
	}
	http.Handle("/param", param)
	pointed := get
	p := &pointed
	*p = post
	http.HandleFunc("/pointed", pointed)
	self := http.Handler(http.HandlerFunc(get))
	self = logging(self)
	http.Handle("/self", self)
	var loop repeat
	loop = loop(nil)
	http.Handle("/loop", loop(http.HandlerFunc(get)))
	for _, each := range []http.HandlerFunc{get, post} {
		http.Handle("/each", each)
	}
	http.Handle("/package", atStart)
}

func main() { register(one{}, nil, true) }
`},
			[]string{
				"a.go:25 /literal -> app.register",
				"a.go:27 /variable -> app.register",
				"a.go:28 /inside -> app.register",
				"a.go:31 /later -> app.get",
				"a.go:32 /interface -> (app.one).get",
				"a.go:38 /changed -> ?",
				"a.go:42 /param -> ?",
				"a.go:46 /pointed -> ?",
				"a.go:49 /self -> ?",
				"a.go:52 /loop -> app.get",
				"a.go:54 /each -> ?",
				"a.go:56 /package -> ?",
			},
		},
		{
			"関数リテラルの入口には、そのリテラルの中から呼ぶ関数だけが届く",
			map[string]string{
				"a.go": `package app

import "net/http"

func changedCreate() {}
func changedFirst()  {}
func changedHeld()   {}
func changedWrap()   {}
func changedMade()   {}
func changedSetup()  {}

func create(http.ResponseWriter, *http.Request) { changedCreate() }

func made() http.HandlerFunc {
	changedMade()
	return func(http.ResponseWriter, *http.Request) {}
}

func register() {
	changedSetup()
	http.HandleFunc("/create", create)
	http.HandleFunc("/first", func(http.ResponseWriter, *http.Request) {
		changedFirst()
	})
	held := func(http.ResponseWriter, *http.Request) {
		changedHeld()
	}
	http.HandleFunc("/held", held)
	wrap := func(next http.HandlerFunc) http.HandlerFunc {
		return func(http.ResponseWriter, *http.Request) { changedWrap() }
	}
	http.HandleFunc("/wrapped", wrap(create))
	http.HandleFunc("/made", made())
}
`,
			},
			[]string{
				"a.go:21 /create -> app.create",
				"a.go:22 /first -> app.register",
				"a.go:28 /held -> app.register",
				"a.go:32 /wrapped -> app.create [app.register]",
				"a.go:33 /made -> app.made",
				"a.go:5 app.changedCreate reaches /create, /wrapped",
				"a.go:6 app.changedFirst reaches /first",
				"a.go:7 app.changedHeld reaches /held",
				"a.go:8 app.changedWrap reaches /wrapped",
				"a.go:9 app.changedMade reaches /made",
				"a.go:10 app.changedSetup reaches ",
			},
		},
		{
			"テストが ServeHTTP、Client、サーバーの URL に送るリクエストだけを取り出し、入口につなげる",
			map[string]string{
				"a.go": `package app

import "net/http"

func get(http.ResponseWriter, *http.Request) {}

func New() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /orders", get)
	mux.HandleFunc("POST /orders", get)
	mux.HandleFunc("GET /users/{id}", get)
	return mux
}
`,
				"a_test.go": `package app

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHandler(t *testing.T) {
	req := httptest.NewRequest("POST", "/orders", nil)
	get(httptest.NewRecorder(), req)
	http.HandlerFunc(get).ServeHTTP(httptest.NewRecorder(), req)
	New()
}

func TestServe(t *testing.T) {
	w := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/direct", nil)
	get(w, req)
	req, _ = http.NewRequest(http.MethodGet, "/orders?page=1", nil)
	New().ServeHTTP(w, req.WithContext(t.Context()))
	req = httptest.NewRequestWithContext(t.Context(), "", "https://example.com/users/1#top", nil)
	New().ServeHTTP(w, req)
}

func TestServer(t *testing.T) {
	srv := httptest.NewServer(New())
	base := srv.URL + "/api"
	http.Get(srv.URL)
	http.Post(base + "/post", "", nil)
	srv.Client().Head(base + "/head")
	http.PostForm(base + "/form", nil)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodDelete, base + "/x", nil)
	if err != nil {
		t.Fatal(err)
	}
	http.DefaultClient.Do(req)
	http.DefaultTransport.RoundTrip(req)
}
`,
			},
			[]string{
				"a.go:9 GET /orders -> app.get",
				"a.go:10 POST /orders -> app.get",
				"a.go:11 GET /users/{id} -> app.get",
				"a_test.go app.TestServe sends GET /orders",
				"a_test.go app.TestServe sends GET /users/1",
				"a_test.go app.TestServer sends GET /",
				"a_test.go app.TestServer sends POST /api/form",
				"a_test.go app.TestServer sends HEAD /api/head",
				"a_test.go app.TestServer sends POST /api/post",
				"a_test.go app.TestServer sends DELETE /api/x",
				"a.go:9 GET /orders is tested by [app.TestServe]",
				"a.go:11 GET /users/{id} is tested by [app.TestServe]",
			},
		},
		{
			"テストの表、補助の関数、変数に入れた関数リテラルを通して、メソッドとパスを読む",
			map[string]string{"a_test.go": `package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

var paths = []string{"/package"}

func newRequest(t *testing.T, method, path string) *http.Request {
	t.Helper()
	req, _ := http.NewRequest(method, path, nil)
	return req
}

func perform(h http.Handler, method, path string) {
	h.ServeHTTP(httptest.NewRecorder(), newRequest(nil, method, path))
}

type env struct{ base string }

func (e env) url(path string, page bool) string {
	u := e.base + path
	if page {
		u += "?page=1"
	}
	return u
}

func check(h http.Handler, again bool) {
	perform(h, "GET", "/check")
	if again {
		check(h, false)
	}
}

func TestTable(t *testing.T) {
	const root = "/table"
	tests := []struct{ name, method, path string }{
		{"get", "GET", root},
		{name: "post", method: http.MethodPost, path: root + "/new"},
		{path: "/none"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := newRequest(t, tc.method, tc.path)
			http.NotFoundHandler().ServeHTTP(httptest.NewRecorder(), req)
		})
	}
	for path, method := range map[string]string{"/map": "PUT"} {
		for _, id := range []int{1, 2} {
			perform(nil, method, fmt.Sprintf("%s/%d/100%%", path, id))
		}
	}
	for _, path := range paths {
		perform(nil, "GET", path)
	}
}

func TestHelper(t *testing.T) {
	get := func(path string) { perform(nil, "GET", path) }
	get("/literal")
	get("/second")
	check(nil, true)
	http.Get(env{"https://example.com"}.url("/url", true))
}

type order struct {
	ID    string
	Owner struct{ ID string }
}

func TestAddress(t *testing.T) {
	made := order{}
	http.Get("/before/" + made.ID)
	json.Unmarshal(nil, &made)
	http.Get("/made/" + made.ID)
	var declared order
	json.NewDecoder(nil).Decode(&declared)
	http.Get("/declared/" + declared.ID)
	pointer := &order{}
	json.Unmarshal(nil, pointer)
	http.Get("/pointer/" + pointer.ID)
	text := "a"
	fmt.Sscan("", &text)
	http.Get("/text/" + text)
	part := order{ID: "1"}
	json.Unmarshal(nil, &part.Owner)
	http.Get("/part/" + part.ID + "/" + part.Owner.ID)
	for _, row := range []order{{}} {
		json.Unmarshal(nil, &row)
		http.Get("/row/" + row.ID)
	}
	e := &env{base: "https://example.com/env"}
	fmt.Println(e)
	http.Get(e.base + "/x")
}

func TestUnknown(t *testing.T) {
	id, e := t.Name(), &env{}
	e.base = id
	perform(nil, "GET", "/users/"+id+"/posts")
	perform(nil, id, fmt.Sprintf("/fmt/%s", id))
	http.Get(id + "/after")
	http.DefaultClient.Do(nil)
	path := "/first"
	if id == "" {
		path = "/branch"
	}
	perform(nil, "GET", path)
	path = "/last"
	perform(nil, "PUT", path)
}
`},
			[]string{
				"a_test.go app.TestAddress sends GET /before/",
				"a_test.go app.TestAddress sends GET /declared/…",
				"a_test.go app.TestAddress sends GET /env/x",
				"a_test.go app.TestAddress sends GET /made/…",
				"a_test.go app.TestAddress sends GET /part/1/…",
				"a_test.go app.TestAddress sends GET /pointer/…",
				"a_test.go app.TestAddress sends GET /row/…",
				"a_test.go app.TestAddress sends GET /text/…",
				"a_test.go app.TestHelper sends GET /check",
				"a_test.go app.TestHelper sends GET /literal",
				"a_test.go app.TestHelper sends GET /second",
				"a_test.go app.TestHelper sends GET …/url",
				"a_test.go app.TestTable sends PUT /map/1/100%",
				"a_test.go app.TestTable sends PUT /map/2/100%",
				"a_test.go app.TestTable sends GET /none",
				"a_test.go app.TestTable sends GET /package",
				"a_test.go app.TestTable sends GET /table",
				"a_test.go app.TestTable sends POST /table/new",
				"a_test.go app.TestUnknown sends GET /branch",
				"a_test.go app.TestUnknown sends GET /first",
				"a_test.go app.TestUnknown sends  /fmt/…",
				"a_test.go app.TestUnknown sends PUT /last",
				"a_test.go app.TestUnknown sends GET /users/…/posts",
				"a_test.go app.TestUnknown sends  …",
				"a_test.go app.TestUnknown sends GET …/after",
			},
		},
		{
			"複数の戻り値をまとめて渡すか受け取ると、2 つ以上の文字列は、どれがどれかを決めない",
			map[string]string{"a_test.go": `package app

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func args() (string, string, io.Reader)   { return "GET", "/items", nil }
func target() (string, string, io.Reader) { return "/items", "/type", nil }
func pair() (string, string)              { return "/items", "/second" }

func served() (http.ResponseWriter, *http.Request) {
	return nil, httptest.NewRequest("GET", "/served", nil)
}

func send(path, _ string) { http.Get(path) }

func TestNewRequest(t *testing.T) {
	http.NotFoundHandler().ServeHTTP(nil, httptest.NewRequest(args()))
}

func TestServe(t *testing.T) { http.NotFoundHandler().ServeHTTP(served()) }
func TestPost(t *testing.T)  { http.Post(target()) }
func TestSend(t *testing.T)  { send(pair()) }

func TestAssign(t *testing.T) {
	_, second := pair()
	http.Get(second)
}

func TestFormat(t *testing.T) { http.Get(fmt.Sprintf(pair())) }
`},
			[]string{
				"a_test.go app.TestAssign sends GET …",
				"a_test.go app.TestFormat sends GET …",
				"a_test.go app.TestNewRequest sends  …",
				"a_test.go app.TestPost sends POST …",
				"a_test.go app.TestSend sends GET …",
				"a_test.go app.TestServe sends GET /served",
			},
		},
		{
			"fmt.Sprintf の値は、書いたとおりに出る書式と型だけを差し込む",
			map[string]string{"a_test.go": `package app

import (
	"fmt"
	"net/http"
	"testing"
)

type id int

func (id) String() string { return "id" }

type kind string

func TestPlain(t *testing.T) {
	http.Get(fmt.Sprintf("/%s/%d/%v/%v", kind("a"), 1, "b", uint8(2)))
}

func TestOther(t *testing.T) {
	http.Get(fmt.Sprintf("/zero/%02d/%s", 7, "a"))
	http.Get(fmt.Sprintf("/quote/%q", "a"))
	http.Get(fmt.Sprintf("/hex/%x", 10))
	http.Get(fmt.Sprintf("/float/%v", 0.5))
	http.Get(fmt.Sprintf("/method/%v", id(1)))
	http.Get(fmt.Sprintf("/type/%d", "a"))
	http.Get(fmt.Sprintf("/index/%[2]s/%s", "a", "b", "c"))
	http.Get(fmt.Sprintf("/width/%*d/%d", 3, 1, 2))
	http.Get(fmt.Sprintf("/end/%", 1))
}

func order() (int, string)   { return 42, "admin" }
func pair() (int, int)       { return 1, 2 }
func failed() (int, error)   { return 7, nil }
func named() (string, error) { return "name", nil }

func TestResults(t *testing.T) {
	id, role := order()
	http.Get(fmt.Sprintf("/int/%d/%s", id, role))
	first, _ := pair()
	http.Get(fmt.Sprintf("/pair/%d", first))
	only, _ := failed()
	http.Get(fmt.Sprintf("/only/%v", only))
	name, _ := named()
	http.Get(fmt.Sprintf("/named/%v", name))
	for _, unset := range []struct{ id int }{{}} {
		http.Get(fmt.Sprintf("/unset/%d", unset.id))
	}
	size := len(name)
	http.Get(fmt.Sprintf("/size/%d", size))
}

func TestSum(t *testing.T) {
	id, name := 1, "a"
	http.Get(fmt.Sprintf("/sum/%d", id+1))
	http.Get(fmt.Sprintf("/text/%s", name+"b"))
	added, taken, next := 1, 1, 1
	added += 1
	taken -= 1
	next++
	name += "c"
	http.Get(fmt.Sprintf("/added/%d", added))
	http.Get(fmt.Sprintf("/taken/%d", taken))
	http.Get(fmt.Sprintf("/next/%d", next))
	http.Get(fmt.Sprintf("/text/%s", name))
}
`},
			[]string{
				"a_test.go app.TestOther sends GET /end/…",
				"a_test.go app.TestOther sends GET /float/…",
				"a_test.go app.TestOther sends GET /hex/…",
				"a_test.go app.TestOther sends GET /index/…/…",
				"a_test.go app.TestOther sends GET /method/…",
				"a_test.go app.TestOther sends GET /quote/…",
				"a_test.go app.TestOther sends GET /type/…",
				"a_test.go app.TestOther sends GET /width/…/…",
				"a_test.go app.TestOther sends GET /zero/…/a",
				"a_test.go app.TestPlain sends GET /a/1/b/2",
				"a_test.go app.TestResults sends GET /int/42/admin",
				"a_test.go app.TestResults sends GET /named/name",
				"a_test.go app.TestResults sends GET /only/7",
				"a_test.go app.TestResults sends GET /pair/…",
				"a_test.go app.TestResults sends GET /size/…",
				"a_test.go app.TestResults sends GET /unset/0",
				"a_test.go app.TestSum sends GET /added/…",
				"a_test.go app.TestSum sends GET /next/…",
				"a_test.go app.TestSum sends GET /sum/…",
				"a_test.go app.TestSum sends GET /taken/…",
				"a_test.go app.TestSum sends GET /text/ab",
				"a_test.go app.TestSum sends GET /text/ac",
			},
		},
		{
			"候補が 2 つ以上あるものどうしは、組み合わせが決まらないとする",
			map[string]string{
				"a.go": `package app

import "net/http"

func get(http.ResponseWriter, *http.Request) {}

func New() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /a", get)
	mux.HandleFunc("GET /b", get)
	mux.HandleFunc("POST /a", get)
	mux.HandleFunc("POST /b", get)
	return mux
}
`,
				"a_test.go": `package app

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestMethodAndPath(t *testing.T) {
	method, path := "GET", "/a"
	if testing.Short() {
		method, path = "POST", "/b"
	}
	New().ServeHTTP(nil, httptest.NewRequest(method, path, nil))
}

func TestPath(t *testing.T) {
	method, path := "GET", "/a"
	if testing.Short() {
		method, path = "GET", "/b"
	}
	New().ServeHTTP(nil, httptest.NewRequest(method, path, nil))
}

func TestParts(t *testing.T) {
	base, id, format := "/x", "/1", "/f/%s"
	if testing.Short() {
		base, id, format = "/y", "/2", "/g/%s"
	}
	http.Get(base + id)
	http.Get(fmt.Sprintf("/s%s%s", base, id))
	http.Get(fmt.Sprintf(format, id))
}
`,
			},
			[]string{
				"a.go:9 GET /a -> app.get",
				"a.go:10 GET /b -> app.get",
				"a.go:11 POST /a -> app.get",
				"a.go:12 POST /b -> app.get",
				"a_test.go app.TestMethodAndPath sends  /a",
				"a_test.go app.TestMethodAndPath sends  /b",
				"a_test.go app.TestParts sends GET /f/…",
				"a_test.go app.TestParts sends GET /g/…",
				"a_test.go app.TestParts sends GET /s/x…",
				"a_test.go app.TestParts sends GET /s/y…",
				"a_test.go app.TestParts sends GET /x…",
				"a_test.go app.TestParts sends GET /y…",
				"a_test.go app.TestPath sends GET /a",
				"a_test.go app.TestPath sends GET /b",
				"a.go:9 GET /a is tested by [app.TestPath]",
				"a.go:9 GET /a may be tested by [app.TestMethodAndPath]",
				"a.go:10 GET /b is tested by [app.TestPath]",
				"a.go:10 GET /b may be tested by [app.TestMethodAndPath]",
				"a.go:11 POST /a may be tested by [app.TestMethodAndPath]",
				"a.go:12 POST /b may be tested by [app.TestMethodAndPath]",
			},
		},
		{
			"入口の受け付ける関数の ServeHTTP をじかに呼ぶリクエストは、数えない",
			map[string]string{
				"a.go": `package app

import "net/http"

type Handler struct{}

func (Handler) ServeHTTP(http.ResponseWriter, *http.Request) {}

type Server struct{ mux *http.ServeMux }

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.mux.ServeHTTP(w, r) }

func New() *Server {
	s := &Server{http.NewServeMux()}
	s.mux.Handle("GET /items", Handler{})
	return s
}

func register() { http.Handle("/", New()) }

func withAuth(next http.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next.ServeHTTP(w, r) }
}
`,
				"a_test.go": `package app

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func get(http.ResponseWriter, *http.Request) {}

func serve(h http.Handler) {
	h.ServeHTTP(nil, httptest.NewRequest("GET", "/items", nil))
}

func made(name string) http.HandlerFunc { return get }

func TestWrapped(t *testing.T) {
	mux := New()
	h := withAuth(mux)
	h.ServeHTTP(nil, httptest.NewRequest("GET", "/items", nil))
}

func TestWrappedTwice(t *testing.T) { serve(withAuth(withAuth(New()))) }

func TestWrappedHandler(t *testing.T) {
	New()
	serve(withAuth(Handler{}))
	serve(withAuth(withAuth(http.HandlerFunc(get))))
	withAuth(made("a")).ServeHTTP(nil, httptest.NewRequest("GET", "/items", nil))
}

func TestMade(t *testing.T) {
	New()
	made("a").ServeHTTP(nil, httptest.NewRequest("GET", "/items", nil))
	http.HandlerFunc(get).ServeHTTP(nil, httptest.NewRequest("GET", "/items", nil))
}

func TestDirect(t *testing.T) {
	New()
	Handler{}.ServeHTTP(nil, httptest.NewRequest("GET", "/items", nil))
}

func TestPassed(t *testing.T) {
	New()
	serve(Handler{})
	serve(&Handler{})
	serve(http.HandlerFunc(get))
}

func TestServer(t *testing.T) { New().ServeHTTP(nil, httptest.NewRequest("GET", "/items", nil)) }
func TestRouter(t *testing.T) { serve(New()) }
`,
			},
			[]string{
				"a.go:15 GET /items -> (app.Handler).ServeHTTP",
				"a.go:19 / -> (*app.Server).ServeHTTP",
				"a_test.go app.TestRouter sends GET /items",
				"a_test.go app.TestServer sends GET /items",
				"a_test.go app.TestWrapped sends GET /items",
				"a_test.go app.TestWrappedTwice sends GET /items",
				"a.go:15 GET /items is tested by [app.TestRouter app.TestServer app.TestWrapped app.TestWrappedTwice]",
			},
		},
		{
			"別の ServeMux を渡す登録は、受け付ける関数を空にし、つなげない",
			map[string]string{"a.go": `package app

import "net/http"

func get(http.ResponseWriter, *http.Request) {}

func logging(next http.Handler) http.Handler { return next }

func routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /users", get)
	return logging(mux)
}

func withHealth(health http.HandlerFunc) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", health)
	return mux
}

func withMux(mux *http.ServeMux) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { mux.ServeHTTP(w, r) })
}

func register(root *http.ServeMux) {
	sub := http.NewServeMux()
	sub.HandleFunc("GET /users", get)
	root.Handle("/api/", http.StripPrefix("/api", sub))
	root.Handle("/auth/", logging(sub))
	root.Handle("/func/", http.HandlerFunc(sub.ServeHTTP))
	root.Handle("/routes/", routes())
	root.Handle("/health/", withHealth(get))
	root.Handle("/mux/", withMux(sub))
	health := withHealth
	root.Handle("/named/", health(get))
}
`},
			[]string{
				"a.go:11 GET /users -> app.get",
				"a.go:17 /health -> ?",
				"a.go:27 GET /users -> app.get",
				"a.go:28 /api/ -> ?",
				"a.go:29 /auth/ -> ? [app.logging]",
				"a.go:30 /func/ -> ?",
				"a.go:31 /routes/ -> ? [app.logging]",
				"a.go:32 /health/ -> ?",
				"a.go:33 /mux/ -> ? [app.withMux]",
				"a.go:35 /named/ -> ?",
			},
		},
		{
			"値をたどれなくても、型が ServeHTTP を持てばつなげる",
			map[string]string{"a.go": `package app

import "net/http"

type page struct{}

func (*page) ServeHTTP(http.ResponseWriter, *http.Request) {}

type server struct{ mux *http.ServeMux }

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.mux.ServeHTTP(w, r) }

func newPage() (*page, error) { return &page{}, nil }

func newServer() *server { return &server{mux: http.NewServeMux()} }

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func register(pages map[string]*page, handlers map[string]http.Handler) {
	http.Handle("/must", must(newPage()))
	http.Handle("/server", newServer())
	p, ok := pages["x"]
	http.Handle("/found", p)
	h, ok := handlers["x"]
	http.Handle("/unknown", h)
	_ = ok
}
`},
			[]string{
				"a.go:25 /must -> (*app.page).ServeHTTP",
				"a.go:26 /server -> (*app.server).ServeHTTP",
				"a.go:28 /found -> (*app.page).ServeHTTP",
				"a.go:30 /unknown -> ?",
			},
		},
		{
			"range で代入した変数は、受け付ける関数を空にする",
			map[string]string{"a.go": `package app

import "net/http"

type pages []http.HandlerFunc

func (pages) ServeHTTP(http.ResponseWriter, *http.Request) {}

func get(http.ResponseWriter, *http.Request) {}

func register(all pages, byHandler map[http.Handler]int) {
	h := get
	for _, h = range all {
	}
	http.HandleFunc("/value", h)
	var key http.Handler = http.HandlerFunc(get)
	for key = range byHandler {
	}
	http.Handle("/key", key)
	for _, each := range all {
		http.HandleFunc("/each", each)
	}
}
`},
			[]string{
				"a.go:15 /value -> ?",
				"a.go:19 /key -> ?",
				"a.go:21 /each -> ?",
			},
		},
		{
			"http.Handler と形の違う ServeHTTP を持つ型を、ハンドラーにしない",
			map[string]string{"a.go": `package app

import "net/http"

type (
	writer  = http.ResponseWriter
	request = http.Request
)

type config interface{ ServeHTTP() }

type swapped interface {
	ServeHTTP(*http.Request, http.ResponseWriter)
}

type failing interface {
	ServeHTTP(http.ResponseWriter, *http.Request) error
}

type settings struct{}

func (settings) ServeHTTP() {}

type page struct{}

func (page) ServeHTTP(http.ResponseWriter, *http.Request) error { return nil }

type renamed struct{}

func (*renamed) ServeHTTP(writer, *request) {}

func get(http.ResponseWriter, *http.Request) {}

func build(config) http.Handler         { return http.HandlerFunc(get) }
func buildSwapped(swapped) http.Handler { return http.HandlerFunc(get) }
func buildFailing(failing) http.Handler { return http.HandlerFunc(get) }

func adapt(func(http.ResponseWriter, *http.Request) error) http.Handler { return nil }

func register(s swapped) {
	http.Handle("/empty", build(settings{}))
	http.Handle("/swapped", buildSwapped(s))
	http.Handle("/failing", buildFailing(page{}))
	var f failing = page{}
	http.Handle("/adapt", adapt(f.ServeHTTP))
	http.Handle("/renamed", &renamed{})
}
`},
			[]string{
				"a.go:41 /empty -> app.get",
				"a.go:42 /swapped -> app.get",
				"a.go:43 /failing -> app.get",
				"a.go:45 /adapt -> (app.page).ServeHTTP [app.adapt]",
				"a.go:46 /renamed -> (*app.renamed).ServeHTTP",
			},
		},
		{
			"変数に入れた関数で包んでも、通る Middleware に入れる",
			map[string]string{"a.go": `package app

import "net/http"

type guard interface{ check(http.Handler) http.Handler }

type app struct{}

func (app) check(next http.Handler) http.Handler { return next }

func get(http.ResponseWriter, *http.Request) {}

func logging(next http.Handler) http.Handler { return next }

func typed[T any](next http.Handler) http.Handler { return next }

func register(a app, g guard, ok bool) {
	byName, byMethod, byInterface, byType := logging, a.check, g.check, typed[int]
	http.Handle("/name", byName(http.HandlerFunc(get)))
	http.Handle("/method", byMethod(http.HandlerFunc(get)))
	http.Handle("/interface", byInterface(http.HandlerFunc(get)))
	http.Handle("/type", byType(http.HandlerFunc(get)))
	changed := logging
	if ok {
		changed = a.check
	}
	http.Handle("/changed", changed(http.HandlerFunc(get)))
}

func main() { register(app{}, app{}, true) }
`},
			[]string{
				"a.go:19 /name -> app.get [app.logging]",
				"a.go:20 /method -> app.get [(app.app).check]",
				"a.go:21 /interface -> app.get [(app.app).check]",
				"a.go:22 /type -> app.get [app.typed]",
				"a.go:27 /changed -> app.get",
			},
		},
		{
			"ポインタの先に型の別名を使っても、元の型と同じに扱う",
			map[string]string{"a.go": `package app

import "net/http"

type (
	request = http.Request
	router  = http.ServeMux
)

func fail(http.ResponseWriter, *request) error { return nil }

func adapt(func(http.ResponseWriter, *request) error) http.Handler {
	return http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
}

func get(http.ResponseWriter, *http.Request) {}

func withMux(*router) http.Handler {
	return http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
}

func withRouter(health http.HandlerFunc, mux *router) http.Handler { return mux }

func register(mux *router) {
	http.Handle("/adapt", adapt(fail))
	http.Handle("/mux", withMux(mux))
	http.Handle("/router", withRouter(get, mux))
}
`},
			[]string{
				"a.go:25 /adapt -> app.fail [app.adapt]",
				"a.go:26 /mux -> ? [app.withMux]",
				"a.go:27 /router -> ?",
			},
		},
		{
			"ServeHTTP を値にして渡しても、レシーバーを渡したときと同じ関数につなげる",
			map[string]string{
				"a.go": `package app

import (
	"net/http"

	"example.com/app/api"
)

type logger struct{ next http.Handler }

func (l *logger) ServeHTTP(w http.ResponseWriter, r *http.Request) { l.next.ServeHTTP(w, r) }

func newLogger(next http.Handler) *logger { return &logger{next} }

type failing func(http.ResponseWriter, *http.Request) error

func (f failing) ServeHTTP(w http.ResponseWriter, r *http.Request) { _ = f(w, r) }

func get(http.ResponseWriter, *http.Request)        {}
func fail(http.ResponseWriter, *http.Request) error { return nil }

func register(l *logger) {
	http.Handle("/value", newLogger(http.HandlerFunc(get)))
	http.HandleFunc("/method", newLogger(http.HandlerFunc(get)).ServeHTTP)
	http.HandleFunc("/convert", failing(fail).ServeHTTP)
	http.HandleFunc("/literal", (&logger{http.HandlerFunc(get)}).ServeHTTP)
	http.HandleFunc("/param", l.ServeHTTP)
	http.HandleFunc("/package", api.ServeHTTP)
}
`,
				"api/api.go": `package api

import "net/http"

func ServeHTTP(http.ResponseWriter, *http.Request) {}
`,
			},
			[]string{
				"a.go:23 /value -> app.get [app.newLogger]",
				"a.go:24 /method -> app.get [app.newLogger]",
				"a.go:25 /convert -> app.fail [(app.failing).ServeHTTP]",
				"a.go:26 /literal -> ?",
				"a.go:27 /param -> (*app.logger).ServeHTTP",
				"a.go:28 /package -> api.ServeHTTP",
			},
		},
		{
			"中で ServeMux に登録する関数で包むと、受け付ける関数を空にする",
			map[string]string{"a.go": `package app

import "net/http"

type app struct{ mux *http.ServeMux }

func get(http.ResponseWriter, *http.Request) {}

func logging(next http.Handler) http.Handler { return next }

func withHealth(health http.HandlerFunc) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", health)
	return logging(mux)
}

func (a app) named(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, pattern := a.mux.Handler(r)
		w.Header().Set("Pattern", pattern)
		next.ServeHTTP(w, r)
	})
}

func register(a app) {
	http.Handle("/health", withHealth(get))
	http.Handle("/named", a.named(http.HandlerFunc(get)))
	http.Handle("/default", withMetrics(http.HandlerFunc(get)))
}

func withMetrics(next http.Handler) http.Handler {
	http.Handle("/metrics", http.NotFoundHandler())
	return next
}
`},
			[]string{
				"a.go:13 /health -> ?",
				"a.go:26 /health -> ?",
				"a.go:27 /named -> app.get [(app.app).named]",
				"a.go:28 /default -> app.get [app.withMetrics]",
				"a.go:32 /metrics -> ?",
			},
		},
		{
			"channel から受け取ったハンドラーを、channel を作る所の関数につなげない",
			map[string]string{"a.go": `package app

import "net/http"

type pipe chan http.Handler

func (pipe) ServeHTTP(http.ResponseWriter, *http.Request) {}

type page struct{}

func (*page) ServeHTTP(http.ResponseWriter, *http.Request) {}

func get(http.ResponseWriter, *http.Request) {}

func queue(http.Handler) chan http.Handler { return nil }

func register(p pipe, pages chan *page) {
	http.Handle("/pipe", <-p)
	http.Handle("/queue", <-queue(http.HandlerFunc(get)))
	http.Handle("/page", <-pages)
	h, ok := <-p
	http.Handle("/ok", h)
	_ = ok
}
`},
			[]string{
				"a.go:18 /pipe -> ?",
				"a.go:19 /queue -> ?",
				"a.go:20 /page -> (*app.page).ServeHTTP",
				"a.go:22 /ok -> ?",
			},
		},
		{
			"可変長の引数に渡したハンドラーも数える",
			map[string]string{"a.go": `package app

import "net/http"

func get(http.ResponseWriter, *http.Request)  {}
func post(http.ResponseWriter, *http.Request) {}

func either(first http.Handler, rest ...http.Handler) http.Handler {
	return http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
}

func all(handlers ...http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
}

func register(handlers []http.HandlerFunc, rest []http.Handler) {
	http.Handle("/first", either(http.HandlerFunc(get)))
	http.Handle("/both", either(http.HandlerFunc(get), http.HandlerFunc(post)))
	http.Handle("/rest", either(http.HandlerFunc(get), rest...))
	http.Handle("/none", all())
	http.Handle("/one", all(get))
	http.Handle("/two", all(get, post))
	http.Handle("/slice", all(handlers...))
}
`},
			[]string{
				"a.go:17 /first -> app.get [app.either]",
				"a.go:18 /both -> ?",
				"a.go:19 /rest -> ?",
				"a.go:20 /none -> app.all",
				"a.go:21 /one -> app.get [app.all]",
				"a.go:22 /two -> ?",
				"a.go:23 /slice -> ?",
			},
		},
		{
			"型変換した関数で包んでも、通る Middleware に入れる",
			map[string]string{"a.go": `package app

import "net/http"

type middleware func(http.Handler) http.Handler

func get(http.ResponseWriter, *http.Request) {}

func logging(next http.Handler) http.Handler { return next }

func withHealth(health http.Handler) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/health", health)
	return mux
}

func register() {
	http.Handle("/convert", middleware(logging)(http.HandlerFunc(get)))
	byName := logging
	http.Handle("/name", middleware(byName)(http.HandlerFunc(get)))
	converted := middleware(logging)
	http.Handle("/variable", converted(http.HandlerFunc(get)))
	http.Handle("/mux", middleware(withHealth)(http.HandlerFunc(get)))
	var loop middleware
	loop = middleware(loop)
	http.Handle("/loop", loop(http.HandlerFunc(get)))
}
`},
			[]string{
				"a.go:13 /health -> ?",
				"a.go:18 /convert -> app.get [app.logging]",
				"a.go:20 /name -> app.get [app.logging]",
				"a.go:22 /variable -> app.get [app.logging]",
				"a.go:23 /mux -> ?",
				"a.go:26 /loop -> app.get",
			},
		},
	})
}

func TestLoadEntriesWithBrokenPackage(t *testing.T) {
	t.Parallel()

	got, err := Load(t.Context(), writeModule(t, map[string]string{
		"go.mod": goMod,
		"b/b.go": `package b

type Lost = missing

var Value missing

func Make() missing { return 0 }

func Wrap(missing) missing { return 0 }
`,
		"a.go": `package app

import (
	"net/http"

	"example.com/app/b"
)

func get(http.ResponseWriter, *http.Request) {}

func register() {
	http.Handle("/value", b.Value)
	http.Handle("/made", b.Make())
	http.Handle("/method", b.Make().Handler())
	http.Handle("/wrapped", b.Wrap(http.HandlerFunc(get)))
	http.Handle("/converted", b.Lost(get))
	http.Handle("/literal", &b.Lost{get})
	made := b.Make()
	http.HandleFunc("/variable", made.ServeHTTP)
	http.HandleFunc("/get", get)
}
`,
	}), nil)
	if err != nil {
		t.Fatal(err)
	}

	assertSame(t, "entries", entryLines(got.Entries), []string{
		"a.go:12 /value -> ?",
		"a.go:13 /made -> ?",
		"a.go:14 /method -> ?",
		"a.go:15 /wrapped -> ?",
		"a.go:16 /converted -> app.get",
		"a.go:17 /literal -> ?",
		"a.go:19 /variable -> ?",
		"a.go:20 /get -> app.get",
	})
}

func TestLoadEntriesWithManyBranches(t *testing.T) {
	t.Parallel()

	const depth = 64

	var funcs, wraps, tests, loops, assigns strings.Builder
	for i := range depth {
		fmt.Fprintf(&tests, `func path%d(ok bool) string {
	if ok { return path%[2]d(ok) }
	return path%[2]d(ok)
}
func send%[1]d(ok bool) {
	if ok { send%[2]d(ok) } else { send%[2]d(ok) }
}
`, i, i+1)
		fmt.Fprintf(&loops, "for range []int{1, 2} {\n")
		fmt.Fprintf(&assigns, "p%d := p%d\nif ok { p%[1]d = p%[2]d }\n", i+1, i)
		fmt.Fprintf(&funcs, `func h%d(ok bool) http.Handler {
	if ok { return h%[2]d(ok) }
	return h%[2]d(ok)
}
`, i, i+1)
		// defer がないと、Go のコンパイラーが関数リテラルを次々に展開し、サンプルのコンパイルが終わらない。
		fmt.Fprintf(&wraps, `w%d := func(h http.Handler) http.Handler {
	defer print()
	if ok { return w%[2]d(h) }
	return w%[2]d(h)
}
`, i+1, i)
	}

	got, err := Load(t.Context(), writeModule(t, map[string]string{
		"go.mod": goMod,
		"a.go": fmt.Sprintf(`package app

import "net/http"

func register(ok bool) {
	http.Handle("/func", h0(ok))
	http.Handle("/shared", shared(ok))
	w0 := func(h http.Handler) http.Handler { return logging(h) }
	%s
	http.Handle("/wrap", w%d(http.HandlerFunc(get)))
}

func get(http.ResponseWriter, *http.Request) {}

func logging(h http.Handler) http.Handler { return h }
func auth(h http.Handler) http.Handler    { return h }

func shared(ok bool) http.Handler {
	h := logging(logging(logging(http.HandlerFunc(get))))
	if ok {
		return auth(h)
	}
	return logging(h)
}

%s
func h%d(bool) http.Handler { return http.HandlerFunc(get) }
`, wraps.String(), depth, funcs.String(), depth),
		"a_test.go": fmt.Sprintf(`package app

import (
	"net/http"
	"testing"
)

%s
func path%d(bool) string { return "/get" }
func send%[2]d(bool)     { http.Get("/get") }

func TestAssign(t *testing.T) {
	ok, p0 := testing.Short(), "/get"
	%[3]s
	http.Get(p%[2]d)
}

func TestLoop(t *testing.T) {
	%[4]s http.Get("/get") %[5]s
}

func TestPath(t *testing.T)  { http.Get(path0(testing.Short())) }
func TestSend(t *testing.T)  { send0(testing.Short()) }
func TestShort(t *testing.T) { http.Get("/get") }
`, tests.String(), depth, assigns.String(), loops.String(), strings.Repeat("}", depth)),
	}), nil)
	if err != nil {
		t.Fatal(err)
	}

	assertSame(t, "entries", entryLines(got.Entries), []string{
		"a.go:6 /func -> app.get",
		"a.go:7 /shared -> ?",
		fmt.Sprintf("a.go:%d /wrap -> app.get [app.logging]", 5*depth+10),
	})
	assertSame(t, "requests", requestLines(got), []string{
		"a_test.go app.TestAssign sends  …",
		"a_test.go app.TestLoop sends  …",
		"a_test.go app.TestPath sends  …",
		"a_test.go app.TestSend sends  …",
		"a_test.go app.TestShort sends GET /get",
	})
}

type folderCase struct {
	name  string
	files map[string]string
	want  []string
}

// net/http の解析に時間がかかるので、例ごとにフォルダを分け、まとめて 1 回で読む。
func assertCases(
	t *testing.T, name string, linesOf func(*testing.T, string) []string, files map[string]string, tests []folderCase,
) {
	t.Helper()

	folder := func(i int) string { return fmt.Sprintf("case%d", i) }

	for i, tc := range tests {
		for file, content := range tc.files {
			files[folder(i)+"/"+file] = strings.ReplaceAll(content, "example.com/app", "example.com/app/"+folder(i))
		}
	}

	lines := linesOf(t, writeModule(t, files))

	for i, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			short := strings.NewReplacer(folder(i)+"/", "", folder(i)+".", "app.")

			var own []string

			for _, line := range lines {
				if strings.HasPrefix(line, folder(i)+"/") {
					own = append(own, short.Replace(line))
				}
			}

			assertSame(t, name, own, tc.want)
		})
	}
}

func entriesOf(t *testing.T, dir string) []string {
	t.Helper()

	got, err := Load(t.Context(), dir, nil)
	if err != nil {
		t.Fatal(err)
	}

	assertSame(t, "unreadable", got.Unreadable, nil)

	return slices.Concat(entryLines(got.Entries), reachLines(got), requestLines(got), testLines(got))
}

func requestLines(a *domain.Analysis) []string {
	var lines []string

	for _, r := range a.Requests {
		i := slices.IndexFunc(a.Functions, func(fn domain.Function) bool { return fn.FullName == r.Test })
		lines = append(lines, shorten(fmt.Sprintf("%s %s sends %s %s", a.Functions[i].File, r.Test, r.Method, r.Path)))
	}

	return lines
}

func testLines(a *domain.Analysis) []string {
	var lines []string

	for _, found := range domain.TestsOfEntries(a) {
		entry := fmt.Sprintf("%s:%d %s %s", found.Entry.File, found.Entry.Line, found.Entry.Method, found.Entry.Path)
		if len(found.Tests) > 0 {
			lines = append(lines, shorten(fmt.Sprintf("%s is tested by %s", entry, found.Tests)))
		}

		if len(found.Unsure) > 0 {
			lines = append(lines, shorten(fmt.Sprintf("%s may be tested by %s", entry, found.Unsure)))
		}
	}

	return lines
}

func reachLines(a *domain.Analysis) []string {
	var lines []string

	for _, fn := range a.Functions {
		if strings.HasPrefix(fn.Name, "changed") {
			lines = append(lines, shorten(fmt.Sprintf(
				"%s:%d %s reaches %s", fn.File, fn.StartLine, fn.FullName, strings.Join(reachedFrom(a, fn), ", "),
			)))
		}
	}

	return lines
}

func reachedFrom(a *domain.Analysis, fn domain.Function) []string {
	var patterns []string
	for _, e := range domain.ReachedEntries(a, []domain.Function{fn}) {
		patterns = append(patterns, strings.TrimSpace(e.Method+" "+e.Path))
	}

	return patterns
}

func shorten(line string) string {
	return strings.NewReplacer("example.com/app/", "", "example.com/app", "app").Replace(line)
}

func entryLines(entries []domain.Entry) []string {
	var lines []string

	for _, e := range entries {
		pattern := strings.TrimSpace(e.Method + " " + e.Path)
		if e.Path == "" {
			pattern += "?"
		}

		handler := e.Handler
		if handler == "" {
			handler = "?"
		}

		line := fmt.Sprintf("%s:%d %s -> %s", e.File, e.Line, pattern, handler)
		if len(e.Middleware) > 0 {
			line += fmt.Sprintf(" %v", e.Middleware)
		}

		lines = append(lines, shorten(line))
	}

	return lines
}
