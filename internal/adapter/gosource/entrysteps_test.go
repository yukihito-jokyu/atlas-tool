package gosource

import (
	"fmt"
	"strings"
	"testing"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

func TestEntryStepsSkipOutsideFunctions(t *testing.T) {
	t.Parallel()

	files := ginModule()
	files["a.go"] = `package app

import (
	"strings"

	"github.com/gin-gonic/gin"
)

func register(r *gin.Engine) {
	r.Use(auth)
	r.GET("/items", get)
}

func auth(c *gin.Context) {
	check()
	c.Next()
	audit()
}

func get(c *gin.Context) {
	load(strings.ToUpper("x"))
	gin.Logger()
	load("")
}

func check()       {}
func audit()       {}
func load(string) {}
`

	got, err := Load(t.Context(), writeModule(t, files), nil)
	if err != nil {
		t.Fatal(err)
	}

	assertSame(t, "entries", entryLines(got.Entries), []string{"a.go:11 GET /items -> app.get [app.auth]"})

	var steps []string
	for _, step := range domain.EntrySteps(got, got.Entries[0]) {
		steps = append(steps, fmt.Sprintf("%d %s%s %s:%d %d",
			step.Number, strings.Repeat("  ", step.Depth), shorten(step.Function), step.File, step.Line, step.First))
	}

	assertSame(t, "steps", steps, []string{
		"1 app.auth a.go:11 0",
		"2   app.check a.go:15 0",
		"3   app.audit a.go:17 0",
		"4   app.get a.go:11 0",
		"5     app.load a.go:21 0",
		"6     app.load a.go:23 5",
	})
}
