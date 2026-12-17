package gosource

import (
	"fmt"
	"os/exec"
	"strings"
	"testing"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

func TestLoadCalls(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		files map[string]string
		want  []string
	}{
		{
			"interface 越しの呼び出しは、その場所に届く実装にだけつながる",
			map[string]string{
				"store/store.go": `package store

type Store interface{ Save() }

type Service struct{ One, Two Store }

func (s Service) Run() {
	s.One.Save()
	s.Two.Save()
}
`,
				"a.go": `package app

import "example.com/app/store"

type (
	a      struct{}
	b      struct{}
	unused struct{}
)

func (a) Save()       {}
func (*b) Save()      {}
func (unused) Save()  {}
func spare() store.Store { return unused{} }

func run(two bool) {
	s := store.Service{One: a{}, Two: a{}}
	if two {
		s.Two = &b{}
	}
	s.Run()
}
`,
				"maker.go": `package app

import "example.com/app/store"

type maker interface{ make() store.Store }

type (
	first  struct{}
	second struct{}
)

func (first) make() store.Store  { return a{} }
func (second) make() store.Store { return unused{} }

var other maker = second{}

func made() {
	var m maker = first{}
	m.make().Save()
}
`,
			},
			[]string{
				"a.go:21 1 direct app.run -> (store.Service).Run",
				"maker.go:19 1 interface app.made -> (app.first).make via (app.maker).make",
				"maker.go:19 2 interface app.made -> (app.a).Save via (store.Store).Save",
				"store/store.go:8 1 interface (store.Service).Run -> (app.a).Save via (store.Store).Save",
				"store/store.go:9 2 interface (store.Service).Run -> (*app.b).Save via (store.Store).Save",
				"store/store.go:9 2 interface (store.Service).Run -> (app.a).Save via (store.Store).Save",
			},
		},
		{
			"テストと、テストの中だけの実装への呼び出しも、1 回ずつ入れる",
			map[string]string{
				"a.go": `package app

type Store interface{ Save() }

type db struct{}

func (db) Save() {}

func Run(s Store) { s.Save() }

func main() { Run(db{}) }
`,
				"a_test.go": `package app

type inside struct{}

func (inside) Save() {}

func in() { Run(inside{}) }
`,
				"b_test.go": `package app_test

import "example.com/app"

type outside struct{}

func (outside) Save() {}

func out() { app.Run(outside{}) }
`,
			},
			[]string{
				"a.go:9 1 interface app.Run -> (app.db).Save via (app.Store).Save",
				"a.go:9 1 interface app.Run -> (app.inside).Save via (app.Store).Save",
				"a.go:9 1 interface app.Run -> (app_test.outside).Save via (app.Store).Save",
				"a.go:11 1 direct app.main -> app.Run",
				"a_test.go:7 1 direct app.in -> app.Run",
				"b_test.go:9 1 direct app_test.out -> app.Run",
			},
		},
		{
			"関数リテラルの中の呼び出しは、それを囲む名前付きの関数のものにする",
			map[string]string{"a.go": `package app

func f() {}
func g() {}

var atStart = func() int { f(); return 0 }()

func init() { f() }

func literals() {
	func() {
		f()
		v := func() { g() }
		v()
	}()
	go func() { f() }()
	defer g()
}

func ping(n int) { pong(n); ping(n - 1) }
func pong(n int) { ping(n) }
`},
			[]string{
				"a.go:8 1 direct app.init -> app.f",
				"a.go:12 1 direct app.literals -> app.f",
				"a.go:13 2 direct app.literals -> app.g",
				"a.go:16 3 direct app.literals -> app.f",
				"a.go:17 4 direct app.literals -> app.g",
				"a.go:20 1 direct app.ping -> app.pong",
				"a.go:20 2 direct app.ping -> app.ping",
				"a.go:21 1 direct app.pong -> app.ping",
			},
		},
		{
			"go と defer で後から動く処理も、その場で呼ぶときと同じ関数につながる",
			map[string]string{"a.go": `package app

type Store interface{ Save() }

type db struct{}

func (db) Save()    {}
func work()         {}
func stop()         {}
func start() func() { return stop }

func save(s Store) {
	go s.Save()
	defer s.Save()
}

func call(f func()) {
	go f()
	defer f()
}

func main() {
	go save(db{})
	defer call(work)
	defer start()()
}
`},
			[]string{
				"a.go:10 1 passed app.start -> app.stop",
				"a.go:13 1 interface app.save -> (app.db).Save via (app.Store).Save",
				"a.go:14 2 interface app.save -> (app.db).Save via (app.Store).Save",
				"a.go:18 1 funcValue app.call -> app.work",
				"a.go:19 2 funcValue app.call -> app.work",
				"a.go:23 1 direct app.main -> app.save",
				"a.go:24 2 direct app.main -> app.call",
				"a.go:24 3 passed app.main -> app.work",
				"a.go:25 4 direct app.main -> app.start",
				"a.go:25 5 funcValue app.main -> app.stop",
			},
		},
		{
			"パッケージの変数の初めの値に書いた関数は、変数の名前を書いた所につながる",
			map[string]string{
				"cmd/cmd.go": `package cmd

type Store interface{ Save() }

type db struct{}

func (db) Save() {}

type Command struct {
	Run  func()
	Subs []*Command
}

var Root = &Command{Run: run, Subs: []*Command{sub}}

var (
	sub         = &Command{Run: func() { serve() }}
	first, next = pair()
	store Store = db{}

	saves, plain = []func(){store.Save, store.Save}, 1
	_           = alone
)

func run()              {}
func serve()            {}
func pair() (int, int)  { return plain, 0 }
func alone()            {}

func local(sub int) int { return sub }

func use() (int, any) {
	Root.Subs = append(Root.Subs, sub)
	return next, saves
}

var hook, idle = choose(), nothing()

func choose() func()  { return work }
func nothing() func() { return nil }
func work()           {}

func hooks() {
	hook()
	idle()
	hook()
}
`,
				"main.go": `package main

import "example.com/app/cmd"

func main() { print(cmd.Root) }
`,
				"main_test.go": `package main

import "example.com/app/cmd"

func check() *cmd.Command { return cmd.Root }
`,
			},
			[]string{
				"cmd/cmd.go:33 1 passed cmd.use -> cmd.run",
				"cmd/cmd.go:33 1 passed cmd.use -> cmd.serve",
				"cmd/cmd.go:33 2 passed cmd.use -> cmd.run",
				"cmd/cmd.go:33 2 passed cmd.use -> cmd.serve",
				"cmd/cmd.go:33 3 passed cmd.use -> cmd.serve",
				"cmd/cmd.go:34 4 passed cmd.use -> cmd.pair",
				"cmd/cmd.go:34 5 passed cmd.use -> (cmd.db).Save",
				"cmd/cmd.go:39 1 passed cmd.choose -> cmd.work",
				"cmd/cmd.go:44 1 funcValue cmd.hooks -> cmd.work",
				"cmd/cmd.go:44 1 passed cmd.hooks -> cmd.choose",
				"cmd/cmd.go:45 2 passed cmd.hooks -> cmd.nothing",
				"cmd/cmd.go:46 3 funcValue cmd.hooks -> cmd.work",
				"cmd/cmd.go:46 3 passed cmd.hooks -> cmd.choose",
				"main.go:5 1 passed app.main -> cmd.run",
				"main.go:5 1 passed app.main -> cmd.serve",
				"main_test.go:5 1 passed app.check -> cmd.run",
				"main_test.go:5 1 passed app.check -> cmd.serve",
			},
		},
		{
			"値にして渡した interface のメソッドは、その場所に届く実装にだけつながる",
			map[string]string{"a.go": `package app

type Store interface{ Save() }

type (
	a struct{}
	b struct{}
)

func (a) Save() {}
func (b) Save() {}

func take(func())         {}
func withA(f func(Store)) { f(a{}) }
func withB(f func(Store)) { f(b{}) }

func values() {
	var one, two Store = a{}, b{}
	take(one.Save)
	take(two.Save)
	func() { take(one.Save) }()
}

func exprs() {
	withA(Store.Save)
	withB(Store.Save)
}

func generic[T any](_ T, s Store) { take(s.Save) }

func main() {
	generic(1, a{})
	generic("", b{})
}
`},
			[]string{
				"a.go:14 1 funcValue app.withA -> (app.a).Save",
				"a.go:15 1 funcValue app.withB -> (app.b).Save",
				"a.go:19 1 direct app.values -> app.take",
				"a.go:19 2 passed app.values -> (app.a).Save via (app.Store).Save",
				"a.go:20 3 direct app.values -> app.take",
				"a.go:20 4 passed app.values -> (app.b).Save via (app.Store).Save",
				"a.go:21 5 direct app.values -> app.take",
				"a.go:21 6 passed app.values -> (app.a).Save via (app.Store).Save",
				"a.go:25 1 direct app.exprs -> app.withA",
				"a.go:25 2 passed app.exprs -> (app.a).Save via (app.Store).Save",
				"a.go:26 3 direct app.exprs -> app.withB",
				"a.go:26 4 passed app.exprs -> (app.b).Save via (app.Store).Save",
				"a.go:29 1 direct app.generic -> app.take",
				"a.go:29 2 passed app.generic -> (app.a).Save via (app.Store).Save",
				"a.go:29 2 passed app.generic -> (app.b).Save via (app.Store).Save",
				"a.go:32 1 direct app.main -> app.generic",
				"a.go:33 2 direct app.main -> app.generic",
			},
		},
		{
			"range に渡した関数の呼び出しは、その場所に届く関数にだけつながる",
			map[string]string{"a.go": `package app

type iter interface {
	all(yield func(int) bool)
	make() func(func(int) bool)
}

type (
	a     struct{}
	b     struct{}
	spare struct{}
)

func (a) all(func(int) bool)           {}
func (b) all(func(int) bool)           {}
func (spare) all(func(int) bool)       {}
func (a) make() func(func(int) bool)     { return walk }
func (b) make() func(func(int) bool)     { return nil }
func (spare) make() func(func(int) bool) { return skip }

func walk(func(int) bool) {}
func skip(func(int) bool) {}

var other iter = spare{}

func methods() {
	var one, two iter = a{}, b{}
	for range one.all {
		for range two.all {
		}
	}
	for range one.make() {
	}
}

func values(n int, list []int, set map[int]int) {
	f, g := walk, skip
	for range f {
	}
	for range (g) {
	}
	for range n {
	}
	for range list {
	}
	for range set {
	}
}

func main() {
	other.all(nil)
	other.make()
	values(1, nil, nil)
}
`},
			[]string{
				"a.go:17 1 passed (app.a).make -> app.walk",
				"a.go:19 1 passed (app.spare).make -> app.skip",
				"a.go:28 1 interface app.methods -> (app.a).all via (app.iter).all",
				"a.go:29 2 interface app.methods -> (app.b).all via (app.iter).all",
				"a.go:32 3 interface app.methods -> (app.a).make via (app.iter).make",
				"a.go:32 4 funcValue app.methods -> app.walk",
				"a.go:37 1 passed app.values -> app.walk",
				"a.go:37 2 passed app.values -> app.skip",
				"a.go:38 3 funcValue app.values -> app.walk",
				"a.go:40 4 funcValue app.values -> app.skip",
				"a.go:51 1 interface app.main -> (app.spare).all via (app.iter).all",
				"a.go:52 2 interface app.main -> (app.spare).make via (app.iter).make",
				"a.go:53 3 direct app.main -> app.values",
			},
		},
		{
			"channel から受け取った値の呼び出しは、受け取り方によらず、同じ型の channel に送った実装につながる",
			map[string]string{"a.go": `package app

type (
	job    interface{ run() }
	task   interface{ run() }
	mail   struct{}
	report struct{}
	other  struct{}
	unused struct{}
)

func (mail) run()   {}
func (report) run() {}
func (other) run()  {}
func (unused) run() {}
func spare() job    { return unused{} }

func plain(jobs chan job) {
	j := <-jobs
	j.run()
}

func loop(jobs <-chan job) {
	for j := range jobs {
		j.run()
	}
}

func commaOk(jobs chan job) {
	if j, ok := <-jobs; ok {
		start(j)
	}
}

func start(j job) { j.run() }

func each[T job](jobs chan T) {
	for j := range jobs {
		j.run()
	}
}

func funcs(c chan func()) {
	for f := range c {
		f()
	}
}

func hello() {}

func send(jobs chan job, tasks chan task, c chan func()) {
	jobs <- mail{}
	select {
	case jobs <- report{}:
	case tasks <- other{}:
	case c <- hello:
	case j := <-jobs:
		j.run()
	}
}

func one(tasks chan task) {
	select {
	case j, ok := <-tasks:
		_ = ok
		j.run()
	}
}

func generic(jobs chan job) { each(jobs) }
`},
			[]string{
				"a.go:20 1 interface app.plain -> (app.mail).run via (app.job).run",
				"a.go:20 1 interface app.plain -> (app.report).run via (app.job).run",
				"a.go:25 1 interface app.loop -> (app.mail).run via (app.job).run",
				"a.go:25 1 interface app.loop -> (app.report).run via (app.job).run",
				"a.go:31 1 direct app.commaOk -> app.start",
				"a.go:35 1 interface app.start -> (app.mail).run via (app.job).run",
				"a.go:35 1 interface app.start -> (app.report).run via (app.job).run",
				"a.go:39 1 interface app.each -> (app.mail).run via (app.job).run",
				"a.go:39 1 interface app.each -> (app.report).run via (app.job).run",
				"a.go:45 1 funcValue app.funcs -> app.hello",
				"a.go:56 1 passed app.send -> app.hello",
				"a.go:58 2 interface app.send -> (app.mail).run via (app.job).run",
				"a.go:58 2 interface app.send -> (app.report).run via (app.job).run",
				"a.go:66 1 interface app.one -> (app.other).run via (app.task).run",
				"a.go:70 1 direct app.generic -> app.each",
			},
		},
		{
			"昇格したメソッドとジェネリクスは、書かれた関数につながる",
			map[string]string{"a.go": `package app

type Saver interface{ Save() }

type base struct{}

func (*base) Save() {}

type (
	outer struct{ *base }
	wrap  struct{ Saver }
	box[T any] struct{ v T }
)

func (b *box[T]) get() T { return b.v }

func saveAll[T Saver](all ...T) {
	for _, s := range all {
		s.Save()
	}
}

func run() {
	outer{}.Save()
	var s Saver = wrap{outer{}}
	s.Save()
	(&box[int]{}).get()
	(&box[string]{}).get()
	saveAll(&base{})
}
`},
			[]string{
				"a.go:19 1 interface app.saveAll -> (*app.base).Save via (app.Saver).Save",
				"a.go:24 1 direct app.run -> (*app.base).Save",
				"a.go:26 2 interface app.run -> (*app.base).Save via (app.Saver).Save",
				"a.go:27 3 direct app.run -> (*app.box[T]).get",
				"a.go:28 4 direct app.run -> (*app.box[T]).get",
				"a.go:29 5 direct app.run -> app.saveAll",
			},
		},
		{
			"壊れたパッケージの値を受け取る関数で作った実装にも、つながる",
			map[string]string{
				"b/b.go": "package b\n\nfunc B() (missing, error) { return 0, nil }\n",
				"uses/uses.go": `package uses

import "example.com/app/b"

type runner interface{ Run() }

func start(r runner) { r.Run() }

type own struct{}

func (own) Run() {}

func Use() error {
	_, err := b.B()
	start(own{})

	return err
}
`,
			},
			[]string{
				"uses/uses.go:7 1 interface uses.start -> (uses.own).Run via (uses.runner).Run",
				"uses/uses.go:15 1 direct uses.Use -> uses.start",
			},
		},
		{
			"壊れたパッケージを使うパッケージがあっても、残りの呼び出しを入れる",
			map[string]string{
				"b/b.go": `package b

type W struct{}

func (W) Run() {}

type Lost = missing

type Getter interface{ Get() missing }

func B() missing { return 0 }
`,
				"uses/uses.go": `package uses

import "example.com/app/b"

type runner interface{ Run() }

func start(r runner) { r.Run() }

type own struct{}

func (own) Run() {}

func Use() {
	start(b.W{})
	start(own{})
}
`,
				"lost/lost.go": `package lost

import "example.com/app/b"

func lost() {
	x := b.B()
	x.Run()
	next()
}

func next() {}
`,
				"alias/alias.go": `package alias

import "example.com/app/b"

func alias(v any) {
	_ = v.(b.Lost)
	next()
}

func next() {}
`,
				"value/value.go": `package value

import "example.com/app/b"

func value(g b.Getter) { take(g.Get) }

func take(any) {}
`,
			},
			[]string{
				"alias/alias.go:7 1 direct alias.alias -> alias.next",
				"lost/lost.go:8 1 direct lost.lost -> lost.next",
				"uses/uses.go:7 1 interface uses.start -> (uses.own).Run via (uses.runner).Run",
				"uses/uses.go:14 1 direct uses.Use -> uses.start",
				"uses/uses.go:15 2 direct uses.Use -> uses.start",
				"value/value.go:5 1 direct value.value -> value.take",
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			tc.files["go.mod"] = goMod

			assertSame(t, "calls", callsOf(t, writeModule(t, tc.files)), tc.want)
		})
	}
}

func TestLoadCallsWithNetHTTP(t *testing.T) {
	t.Parallel()

	assertCases(t, "calls", callsOf, map[string]string{"go.mod": goMod}, []folderCase{
		{
			"関数を値にして渡す",
			map[string]string{"a.go": `package app

import "net/http"

type Store interface{ Save() }

type db struct{}

func (*db) Save() {}

func take(f func()) { f() }
func walk(yield func(int) bool) { yield(1) }
func serve(http.ResponseWriter, *http.Request) {}

func pass(s Store, mux *http.ServeMux) {
	take(s.Save)
	take((&db{}).Save)
	(*db).Save(nil)
	mux.Handle("/", http.HandlerFunc(serve))
	f := walk
	for range walk {
		f(nil)
	}
}

func main() { pass(&db{}, nil) }
`},
			[]string{
				"a.go:11 1 funcValue app.take -> (*app.db).Save",
				"a.go:16 1 direct app.pass -> app.take",
				"a.go:16 2 passed app.pass -> (*app.db).Save via (app.Store).Save",
				"a.go:17 3 direct app.pass -> app.take",
				"a.go:17 4 passed app.pass -> (*app.db).Save",
				"a.go:18 5 direct app.pass -> (*app.db).Save",
				"a.go:19 6 passed app.pass -> app.serve",
				"a.go:20 7 passed app.pass -> app.walk",
				"a.go:21 8 direct app.pass -> app.walk",
				"a.go:22 9 funcValue app.pass -> app.walk",
				"a.go:26 1 direct app.main -> app.pass",
			},
		},
		{
			"関数を値として書いた所は、呼ぶのがライブラリだけでも、つながる",
			map[string]string{"a.go": `package app

import (
	"net/http"
	"sync"
)

type Store interface{ Save() }

type db struct{}

func (db) Save() {}

type command struct {
	Run  func()
	Subs []func()
}

func a()       {}
func b()       {}
func c[T any]() {}
func serve(http.ResponseWriter, *http.Request) {}

func literals(s Store) (any, any) {
	_ = http.Server{Handler: http.HandlerFunc(serve)}
	_ = sync.Pool{New: func() any { return a }}
	return &command{Run: a, Subs: []func(){b, s.Save, c[int]}}, map[string]func(){"a": (a)}
}

func assigns(cmd *command, queue chan func()) func() {
	var f = a
	cmd.Run, cmd.Subs[0] = b, db{}.Save
	queue <- a
	if cmd.Run == nil {
		(b)()
	}
	_, _ = f, b
	return a
}

func main() { literals(db{}) }
`},
			[]string{
				"a.go:25 1 passed app.literals -> app.serve",
				"a.go:26 2 passed app.literals -> app.a",
				"a.go:27 3 passed app.literals -> app.a",
				"a.go:27 4 passed app.literals -> app.b",
				"a.go:27 5 passed app.literals -> (app.db).Save via (app.Store).Save",
				"a.go:27 6 passed app.literals -> app.c",
				"a.go:27 7 passed app.literals -> app.a",
				"a.go:31 1 passed app.assigns -> app.a",
				"a.go:32 2 passed app.assigns -> app.b",
				"a.go:32 3 passed app.assigns -> (app.db).Save",
				"a.go:33 4 passed app.assigns -> app.a",
				"a.go:35 5 direct app.assigns -> app.b",
				"a.go:37 6 passed app.assigns -> app.b",
				"a.go:38 7 passed app.assigns -> app.a",
				"a.go:41 1 direct app.main -> app.literals",
			},
		},
		{
			"Middleware を重ねても、包んだ関数につながる",
			map[string]string{"a.go": `package app

import "net/http"

type middleware func(http.Handler) http.Handler

type router struct{ use []middleware }

func (r *router) handle(h http.Handler) http.Handler {
	for _, m := range r.use {
		h = m(h)
	}
	return h
}

func chain(h http.HandlerFunc, all ...func(http.HandlerFunc) http.HandlerFunc) http.HandlerFunc {
	for _, m := range all {
		h = m(h)
	}
	return h
}

func inner(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r) }
}

func outer(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r) }
}

func auth(next http.Handler) http.Handler { return next }

func serve(http.ResponseWriter, *http.Request) {}

func routes(mux *http.ServeMux) {
	mux.Handle("/nested", outer(inner(serve)))
	mux.Handle("/chain", chain(serve, inner, outer))
	r := &router{use: []middleware{auth}}
	mux.Handle("/router", r.handle(http.HandlerFunc(serve)))
}
`},
			[]string{
				"a.go:11 1 funcValue (*app.router).handle -> app.auth",
				"a.go:18 1 funcValue app.chain -> app.inner",
				"a.go:18 1 funcValue app.chain -> app.outer",
				"a.go:24 1 funcValue app.inner -> app.serve",
				"a.go:28 1 funcValue app.outer -> app.serve",
				"a.go:36 1 direct app.routes -> app.outer",
				"a.go:36 2 direct app.routes -> app.inner",
				"a.go:36 3 passed app.routes -> app.serve",
				"a.go:37 4 direct app.routes -> app.chain",
				"a.go:37 5 passed app.routes -> app.serve",
				"a.go:37 6 passed app.routes -> app.inner",
				"a.go:37 7 passed app.routes -> app.outer",
				"a.go:38 8 passed app.routes -> app.auth",
				"a.go:39 9 direct app.routes -> (*app.router).handle",
				"a.go:39 10 passed app.routes -> app.serve",
			},
		},
		{
			"標準ライブラリを通った値への呼び出しも、実装につながる",
			map[string]string{"a.go": `package app

import "net/http"

type rec struct{ http.ResponseWriter }

func (*rec) WriteHeader(int) {}

func wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(&rec{w}, r)
	})
}

func serve(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }

func routes() http.Handler { return wrap(http.HandlerFunc(serve)) }
`},
			[]string{
				"a.go:15 1 interface app.serve -> (*app.rec).WriteHeader via (net/http.ResponseWriter).WriteHeader",
				"a.go:17 1 direct app.routes -> app.wrap",
				"a.go:17 2 passed app.routes -> app.serve",
			},
		},
	})
}

func TestLoadCgoCalls(t *testing.T) {
	t.Parallel()

	if _, err := exec.LookPath("cc"); err != nil {
		t.Skip("C のコンパイラがないと、go は cgo のファイルを対象から外す")
	}

	dir := writeModule(t, map[string]string{
		"go.mod": goMod,
		"c.go": `//line grammar.y:100
package app

// static int sum(void *a, int b) { return b; }
// static int size(void) { return 1; }
import "C"

import "unsafe"

//line grammar.y:200

func Sum(a *int) C.int {
	size()
	n := C.sum(
		unsafe.Pointer(a),

		C.int(size()),
	)
	n += C.size()
	size()

	return n
}

func size() int { return 1 }

type Store interface{ Save() }

func Run(s Store) { s.Save() }
`,
		"c_test.go": `package app

type inside struct{}

func (inside) Save() {}

func in() { Run(inside{}) }
`,
	})

	assertSame(t, "calls", callsOf(t, dir), []string{
		"c.go:13 1 direct app.Sum -> app.size",
		"c.go:17 2 direct app.Sum -> app.size",
		"c.go:20 3 direct app.Sum -> app.size",
		"c.go:29 1 interface app.Run -> (app.inside).Save via (app.Store).Save",
		"c_test.go:7 1 direct app.in -> app.Run",
	})
}

func callsOf(t *testing.T, dir string) []string {
	t.Helper()

	got, err := Load(t.Context(), dir, nil)
	if err != nil {
		t.Fatal(err)
	}

	short := strings.NewReplacer("example.com/app/", "", "example.com/app", "app")

	var found []string

	for _, c := range got.Calls {
		text := fmt.Sprintf("%s:%d %d %s %s -> %s", c.File, c.Line, c.Order, c.Kind, c.Caller, c.Callee)
		if (c.Kind == domain.CallInterface) != (c.Via != "") && c.Kind != domain.CallPassed {
			t.Errorf("%s has via %q", text, c.Via)
		}

		if c.Via != "" {
			text += " via " + c.Via
		}

		found = append(found, short.Replace(text))
	}

	return found
}
