package web

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"testing"
)

// DIF-10。付けた印は、同じブランチと作業中の変更かどうかの組でだけ読める。ほかのサイトからは付けられない
// 付けてある印を付け直しても、並びは変わらない。付けるか外すかのない要求は、印を変えない
func TestMarksAPI(t *testing.T) {
	t.Parallel()

	projects := &projectList{registered: []string{"shop api"}}
	base := startServerWith(t, slog.New(slog.DiscardHandler), projects) + "/api/projects/shop%20api/marks"
	branch := base + "?branch=feature%2Fa"
	missing := strings.Replace(branch, "shop%20api", "missing", 1)

	for _, tt := range []struct {
		url, body, site string
		want            int
	}{
		{branch, `{"function":"m.A","checked":true}`, "same-origin", http.StatusNoContent},
		{branch, `{"function":"m.A","checked":true}`, "same-origin", http.StatusNoContent},
		{branch, `{"function":"m.B","checked":true}`, "same-origin", http.StatusNoContent},
		{branch, `{"function":"m.A","checked":true}`, "same-origin", http.StatusNoContent},
		{branch, `{"function":"m.E","checked":true}`, "same-origin", http.StatusNoContent},
		{branch, `{"function":"m.E","checked":false}`, "same-origin", http.StatusNoContent},
		{branch, `{"function":"m.B"}`, "same-origin", http.StatusBadRequest},
		{branch, `{"function":"m.B","checked":null}`, "same-origin", http.StatusBadRequest},
		{branch + "&worktree=1", `{"function":"m.C","checked":true}`, "same-origin", http.StatusNoContent},
		{branch, `{"function":"m.D","checked":true}`, "cross-site", http.StatusForbidden},
		{branch, `{"function":"","checked":true}`, "same-origin", http.StatusBadRequest},
		{branch, `{"function":`, "same-origin", http.StatusBadRequest},
		{missing, `{"function":"m.A","checked":true}`, "same-origin", http.StatusNotFound},
	} {
		if got := putMark(t, tt.url, tt.body, tt.site); got != tt.want {
			t.Errorf("PUT %s %s from %s = %d, want %d", tt.url, tt.body, tt.site, got, tt.want)
		}
	}

	for url, want := range map[string]string{
		branch:                 `{"functions":["m.A","m.B"]}`,
		branch + "&worktree=1": `{"functions":["m.C"]}`,
		base + "?branch=main":  `{"functions":[]}`,
		missing:                "404 page not found",
	} {
		if _, _, body := get(t, url); body != want+"\n" && body != want {
			t.Errorf("GET %s = %q, want %q", url, body, want)
		}
	}
}

// 保存できなければ、500 を返し、理由は記録にだけ出す
func TestMarksAPIFailure(t *testing.T) {
	t.Parallel()

	var record strings.Builder

	base := startServerWith(t, slog.New(slog.NewTextHandler(&record, nil)), &projectList{
		registered: []string{"shop-api"},
		markErr:    errors.New("write /store/marks/x.gob: no space left on device"),
	})

	url := base + "/api/projects/shop-api/marks?branch=main"

	got := putMark(t, url, `{"function":"m.A","checked":true}`, "same-origin")
	if got != http.StatusInternalServerError {
		t.Errorf("PUT = %d, want 500", got)
	}

	if status, _, body := get(t, url); status != http.StatusInternalServerError || strings.Contains(body, "space") {
		t.Errorf("GET = %d %q, want 500 without the reason", status, body)
	}

	if want := "no space left"; !strings.Contains(record.String(), want) {
		t.Errorf("record = %q, want %q", record.String(), want)
	}
}

func putMark(t *testing.T, url, body, site string) int {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodPut, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Sec-Fetch-Site", site)

	status, _, _ := do(t, req)

	return status
}
