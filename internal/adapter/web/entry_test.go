package web

import (
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"testing"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
	"github.com/yukihito-jokyu/atlas-tool/internal/usecase"
)

// ENT-01〜ENT-06。メニューの入口と、選んだ入口から呼ばれる関数を、関数のコメントと呼んでいる行とともに返す
func TestEntryAPI(t *testing.T) {
	t.Parallel()

	create := domain.Function{
		FullName: "(*m/api.OrderHandler).Create", Name: "Create", Receiver: "*OrderHandler",
		File: "api/order.go", StartLine: 13, Comment: "Create は POST /orders を受け付ける。\n2 行目は出さない。",
	}
	view := usecase.EntryView{
		Entries: []usecase.MenuEntry{
			{
				Method: "POST", Path: "/orders", Handler: create.FullName, File: "main.go", Line: 18,
				Middleware:      []string{"m/api.Auth"},
				HandlerFunction: create,
			},
			{Path: "/x", Handler: "x.Outside", File: "main.go", Line: 19},
			{File: "main.go", Line: 20},
		},
		Steps: []usecase.EntryStepView{
			{
				EntryStep: domain.EntryStep{Number: 1, Function: create.FullName, File: "main.go", Line: 18},
				Function:  create,
			},
			{
				EntryStep: domain.EntryStep{
					Number: 2, Depth: 1, Function: "m/api.gone", File: "api/order.go", Line: 15, First: 1,
				},
			},
		},
		Tests: []domain.Function{
			{FullName: "m/api.TestCreate", Name: "TestCreate", File: "api/order_test.go", StartLine: 5},
		},
	}
	projects := &projectList{entries: map[string]usecase.EntryView{"app": view, "empty": {Selected: -1}}}
	base := startServerWith(t, slog.New(slog.DiscardHandler), projects)

	status, contentType, body := get(t, base+"/api/projects/app/entry?method=POST&path=%2Forders&file=main.go&line=18")
	want := `{"entries":[` +
		`{"method":"POST","path":"/orders","file":"main.go","line":18,` +
		`"handler":{"fullName":"(*m/api.OrderHandler).Create","name":"OrderHandler.Create","file":"api/order.go",` +
		`"line":13},"middleware":1},` +
		`{"method":"","path":"/x","file":"main.go","line":19,` +
		`"handler":{"fullName":"x.Outside","name":"x.Outside","file":"","line":0},"middleware":0},` +
		`{"method":"","path":"","file":"main.go","line":20,` +
		`"handler":{"fullName":"","name":"","file":"","line":0},"middleware":0}],"selected":0,"steps":[` +
		`{"number":1,"depth":0,"first":0,` +
		`"fn":{"fullName":"(*m/api.OrderHandler).Create","name":"OrderHandler.Create",` +
		`"file":"api/order.go","line":13},"comment":"POST /orders を受け付ける。","callFile":"main.go","callLine":18},` +
		`{"number":2,"depth":1,"first":1,"fn":{"fullName":"m/api.gone","name":"m/api.gone","file":"","line":0},` +
		`"comment":"","callFile":"api/order.go","callLine":15}],` +
		`"tests":[{"fullName":"m/api.TestCreate","name":"TestCreate","file":"api/order_test.go","line":5}],` +
		`"unsure":[]}` + "\n"

	if status != http.StatusOK || contentType != "application/json" || body != want {
		t.Errorf("GET entry = %d %s\n%s\nwant 200 application/json\n%s", status, contentType, body, want)
	}

	empty := `{"entries":[],"selected":-1,"steps":[],"tests":[],"unsure":[]}` + "\n"
	if _, _, body := get(t, base+"/api/projects/empty/entry?line=x"); body != empty {
		t.Errorf("GET entry without entries = %q, want %q", body, empty)
	}

	asked := []usecase.EntryChoice{{Method: "POST", Path: "/orders", File: "main.go", Line: 18}, {}}
	if !slices.Equal(projects.entryChoices, asked) {
		t.Errorf("asked = %v, want %v", projects.entryChoices, asked)
	}

	if status, _, _ := get(t, base+"/api/projects/unknown/entry"); status != http.StatusNotFound {
		t.Errorf("GET /api/projects/unknown/entry = %d, want 404", status)
	}
}

func TestEntryAPIWithoutAnalysis(t *testing.T) {
	t.Parallel()

	base := startServerWith(t, slog.New(slog.DiscardHandler), &projectList{
		entryErr: fmt.Errorf("read entry of app: %w", usecase.ErrNotAnalyzed),
	})

	status, _, body := get(t, base+"/api/projects/app/entry")
	if want := `{"problem":"notAnalyzed"}` + "\n"; status != http.StatusConflict || body != want {
		t.Errorf("GET entry = %d %q, want 409 %q", status, body, want)
	}
}

func TestSummaryOf(t *testing.T) {
	t.Parallel()

	for comment, want := range map[string]string{
		"Create は POST /orders を受け付ける。": "POST /orders を受け付ける。",
		"Createは受け付ける。\n続き":             "受け付ける。",
		"Create handles POST /orders.":  "Create handles POST /orders.",
		"CreateOrder は注文を作る。":           "CreateOrder は注文を作る。",
		"注文を作る。":                        "注文を作る。",
		"":                              "",
	} {
		if got := summaryOf(domain.Function{Name: "Create", Comment: comment}); got != want {
			t.Errorf("summaryOf(%q) = %q, want %q", comment, got, want)
		}
	}
}

func (p *projectList) Entry(id string, choice usecase.EntryChoice) (usecase.EntryView, error) {
	p.entryChoices = append(p.entryChoices, choice)

	if p.entryErr != nil {
		return usecase.EntryView{}, p.entryErr
	}

	view, ok := p.entries[id]
	if !ok {
		return usecase.EntryView{}, fmt.Errorf("read entry of %s: %w", id, usecase.ErrProjectNotFound)
	}

	return view, nil
}
