package gosource

import (
	"testing"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

func TestEntryMiddlewareLiteralInInitOfAnotherFile(t *testing.T) {
	t.Parallel()

	files := ginModule()
	files["a.go"] = `package app

// init は無関係な初期化。
func init() {
	_ = "unrelated init in a.go"
}
`
	files["z.go"] = `package app

import "github.com/gin-gonic/gin"

// init は認証 Middleware を登録する。
func init() {
	r := gin.New()
	r.Use(func(c *gin.Context) {
		check()
		c.Next()
	})
	register(r)
}

func check() {}
`
	files["routes.go"] = `package app

import "github.com/gin-gonic/gin"

func register(r *gin.Engine) {
	r.GET("/orders", get)
}

func get(c *gin.Context) {}
`

	a, err := Load(t.Context(), writeModule(t, files), nil)
	if err != nil {
		t.Fatal(err)
	}

	e := a.Entries[0]
	steps := domain.EntrySteps(a, e)

	fns := domain.FunctionsOfSteps(a, e.Literals, steps)
	if fns[0].File != "z.go" {
		t.Fatalf("step 1 (%s) resolved to %s:%d (comment=%q), want z.go:6 (comment=%q)",
			steps[0].Function, fns[0].File, fns[0].StartLine, fns[0].Comment, "init は認証 Middleware を登録する。")
	}
}
