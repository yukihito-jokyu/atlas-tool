package web

import (
	"fmt"
	"log/slog"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
	"github.com/yukihito-jokyu/atlas-tool/internal/usecase"
)

// SET-03。選んでいない深さと期間は、画面案の初めの値で答える
func TestSettingsAPI(t *testing.T) {
	t.Parallel()

	projects := &projectList{settings: map[string]usecase.ProjectSettings{
		"shop-api":   {Branch: "feature/pay", Skip: []string{"vendor/"}},
		"market-api": {SkipTests: true, Depth: "all", Period: domain.Churn1Year},
	}}
	base := startServerWith(t, slog.New(slog.DiscardHandler), projects)

	tests := []struct {
		id   string
		want int
		body string
	}{
		{
			"shop-api",
			http.StatusOK,
			`{"branch":"feature/pay","skip":["vendor/"],"tests":true,"depth":"3","period":"90d"}`,
		},
		{"market-api", http.StatusOK, `{"branch":"","skip":[],"tests":false,"depth":"all","period":"1y"}`},
		{"missing", http.StatusNotFound, "404 page not found"},
	}
	for _, tt := range tests {
		status, _, body := get(t, base+"/api/projects/"+tt.id+"/settings")
		if status != tt.want || strings.TrimSpace(body) != tt.body {
			t.Errorf("GET settings of %s = %d %q, want %d %q", tt.id, status, body, tt.want, tt.body)
		}
	}
}

func TestSaveSettingsAPI(t *testing.T) {
	t.Parallel()

	projects := &projectList{settings: map[string]usecase.ProjectSettings{"shop-api": {}}}
	base := startServerWith(t, slog.New(slog.DiscardHandler), projects)
	url := base + "/api/projects/shop-api/settings"

	tests := []struct {
		name, url, body, site string
		want                  int
	}{
		{
			"別のサイトからは書けない",
			url,
			`{"branch":"","skip":[],"tests":true,"depth":"3","period":"90d"}`,
			"cross-site",
			http.StatusForbidden,
		},
		{"tests がない", url, `{"branch":"","skip":[],"depth":"3","period":"90d"}`, "same-origin", http.StatusBadRequest},
		{
			"branch がない",
			url,
			`{"skip":[],"tests":true,"depth":"3","period":"90d"}`,
			"same-origin",
			http.StatusBadRequest,
		},
		{
			"知らない深さ", url, `{"branch":"","skip":[],"tests":true,"depth":"2","period":"90d"}`,
			"same-origin", http.StatusBadRequest,
		},
		{
			"知らない期間", url, `{"branch":"","skip":[],"tests":true,"depth":"3","period":"7d"}`,
			"same-origin", http.StatusBadRequest,
		},
		{"壊れた JSON", url, `{`, "same-origin", http.StatusBadRequest},
		{
			"登録していない", base + "/api/projects/missing/settings",
			`{"branch":"","skip":[],"tests":true,"depth":"3","period":"90d"}`, "same-origin", http.StatusNotFound,
		},
		{
			"保存する", url, `{"branch":"dev","skip":["internal/db/"],"tests":false,"depth":"all","period":"30d"}`,
			"same-origin", http.StatusNoContent,
		},
	}
	for _, tt := range tests {
		if status := putSettings(t, tt.url, tt.body, tt.site); status != tt.want {
			t.Errorf("%s: PUT = %d, want %d", tt.name, status, tt.want)
		}
	}

	want := usecase.ProjectSettings{
		Branch: "dev", Skip: []string{"internal/db/"}, SkipTests: true, Depth: "all", Period: domain.Churn30Days,
	}
	if got := projects.settings["shop-api"]; !reflect.DeepEqual(got, want) {
		t.Errorf("saved %+v, want %+v", got, want)
	}
}

// ブランチの名前として使えない名前は、要求の誤りとする
func TestSaveSettingsAPIRefusesABadBranchName(t *testing.T) {
	t.Parallel()

	projects := &projectList{
		settings:    map[string]usecase.ProjectSettings{"shop-api": {}},
		settingsErr: fmt.Errorf("save settings of shop-api: %w", usecase.ErrBadBranchName),
	}
	base := startServerWith(t, slog.New(slog.DiscardHandler), projects)

	body := `{"branch":"release\nnext","skip":[],"tests":true,"depth":"3","period":"90d"}`
	if got := putSettings(
		t,
		base+"/api/projects/shop-api/settings",
		body,
		"same-origin",
	); got != http.StatusBadRequest {
		t.Errorf("status %d, want %d", got, http.StatusBadRequest)
	}
}

func putSettings(t *testing.T, url, body, site string) int {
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
