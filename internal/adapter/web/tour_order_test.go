package web

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
	"github.com/yukihito-jokyu/atlas-tool/internal/usecase"
)

// TUR-05、TUR-06。並べ替えて外した順番を返し、次に読む順番を開いたときもその順にする。ほかのサイトからは変えられない
func TestArrangeTourAPI(t *testing.T) {
	t.Parallel()

	base := startServerWith(t, slog.New(slog.DiscardHandler), orderedProjects()) + "/api/projects/app/tour"
	want := `{"files":[{"path":"c.go","reason":"C"},{"path":"a.go","reason":"A"}],` +
		`"original":[{"path":"a.go","reason":"A"},{"path":"b.go","reason":"B"},{"path":"c.go","reason":"C"}]}` + "\n"

	if status, _ := putOrder(t, base+"/order", `{"files":["b.go"]}`, "cross-site"); status != http.StatusForbidden {
		t.Errorf("PUT from another site = %d, want 403", status)
	}

	status, body := putOrder(t, base+"/order", `{"files":["c.go","a.go"],"removed":["b.go"]}`, "same-origin")
	if status != http.StatusOK || body != want {
		t.Errorf("PUT order = %d %s, want 200 %s", status, body, want)
	}

	if _, _, body := get(t, base); body != want {
		t.Errorf("GET tour after arranging = %s, want %s", body, want)
	}
}

// 残すファイルがないか、読む順番にないファイルか、同じファイルを 2 度含めば 400 を返し、順番を変えない
func TestArrangeTourAPIRejectsBadOrders(t *testing.T) {
	t.Parallel()

	projects := orderedProjects()
	base := startServerWith(t, slog.New(slog.DiscardHandler), projects) + "/api/projects/"

	for _, tt := range []struct {
		id, body string
		want     int
	}{
		{"app", `{"files":[]}`, http.StatusBadRequest},
		{"app", `{}`, http.StatusBadRequest},
		{"app", `{"files":["a.go","missing.go"]}`, http.StatusBadRequest},
		{"app", `{"files":["a.go","a.go"]}`, http.StatusBadRequest},
		{"app", `{"files":["b/../a.go"]}`, http.StatusBadRequest},
		{"app", `{"files":["a.go"],"removed":["a.go"]}`, http.StatusBadRequest},
		{"app", `{"files":`, http.StatusBadRequest},
		{"missing", `{"files":["a.go"]}`, http.StatusNotFound},
	} {
		if status, _ := putOrder(t, base+tt.id+"/tour/order", tt.body, "same-origin"); status != tt.want {
			t.Errorf("PUT %s %s = %d, want %d", tt.id, tt.body, status, tt.want)
		}
	}

	if projects.orders != nil {
		t.Errorf("orders = %v, want none", projects.orders)
	}
}

// 解析していなければ GET tour と同じく 409 を、保存できなければ 500 を返し、理由は記録にだけ出す
func TestArrangeTourAPIFailure(t *testing.T) {
	t.Parallel()

	notAnalyzed := startServerWith(t, slog.New(slog.DiscardHandler), &projectList{
		tourErr: usecase.ErrNotAnalyzed,
	})

	status, body := putOrder(t, notAnalyzed+"/api/projects/app/tour/order", `{"files":["a.go"]}`, "same-origin")
	if status != http.StatusConflict || body != `{"problem":"notAnalyzed"}`+"\n" {
		t.Errorf("PUT without analysis = %d %q, want 409", status, body)
	}

	var record strings.Builder

	projects := orderedProjects()
	projects.orderErr = errors.New("write /store/order/x.gob: no space left on device")
	failing := startServerWith(t, slog.New(slog.NewTextHandler(&record, nil)), projects)

	status, body = putOrder(t, failing+"/api/projects/app/tour/order", `{"files":["a.go"]}`, "same-origin")
	if status != http.StatusInternalServerError || strings.Contains(body, "space") {
		t.Errorf("PUT = %d %q, want 500 without the reason", status, body)
	}

	if want := "no space left"; !strings.Contains(record.String(), want) {
		t.Errorf("record = %q, want %q", record.String(), want)
	}
}

func orderedProjects() *projectList {
	return &projectList{tours: map[string][]domain.TourFile{"app": {
		{Path: "a.go", Reason: "A"}, {Path: "b.go", Reason: "B"}, {Path: "c.go", Reason: "C"},
	}}}
}

func putOrder(t *testing.T, url, body, site string) (int, string) {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodPut, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Sec-Fetch-Site", site)

	status, _, got := do(t, req)

	return status, got
}
