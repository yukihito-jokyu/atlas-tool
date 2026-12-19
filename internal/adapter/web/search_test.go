package web

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/yukihito-jokyu/atlas-tool/internal/usecase"
)

// SCH-01。検索欄の言葉を含む行を返す
func TestSearchAPI(t *testing.T) {
	t.Parallel()

	projects := &projectList{searches: map[string]usecase.CodeSearch{
		"app": {
			Hits: []usecase.CodeHit{
				{File: "a/a.go", Line: 3, Text: `x := "<b>"`},
				{File: "a/a_test.go", Line: 12, Text: "x", Test: true},
			},
			Count: 7, Unread: 2,
		},
		"empty": {},
	}}
	base := startServerWith(t, slog.New(slog.DiscardHandler), projects)

	status, contentType, body := get(t, base+"/api/projects/app/search?text=+x%E3%81%8C+&text=x%E3%81%8B%E3%82%99")
	want := `{"hits":[{"file":"a/a.go","line":3,"text":"x := \"\u003cb\u003e\"","test":false},` +
		`{"file":"a/a_test.go","line":12,"text":"x","test":true}],"count":7,"unread":2}` + "\n"

	if status != http.StatusOK || contentType != "application/json" || body != want {
		t.Errorf("GET search = %d %s %s, want 200 application/json %s", status, contentType, body, want)
	}

	if want := []string{"xが", "xか\u3099"}; !reflect.DeepEqual(projects.searched, want) {
		t.Errorf("searched %q, want %q", projects.searched, want)
	}

	_, _, body = get(t, base+"/api/projects/empty/search?text=x")
	if want := `{"hits":[],"count":0,"unread":0}` + "\n"; body != want {
		t.Errorf("GET search without hits = %s, want %s", body, want)
	}
}

// 空の言葉は、すべての行に当たるので断る。長い言葉も断る
func TestSearchAPIRefusesEmptyAndLongWords(t *testing.T) {
	t.Parallel()

	projects := &projectList{searches: map[string]usecase.CodeSearch{"app": {}}}
	base := startServerWith(t, slog.New(slog.DiscardHandler), projects)

	for _, query := range []string{
		"", "?text=", "?text=+%E3%80%80", "?text=a&text=", "?text=" + strings.Repeat("a", maxSearchText+1),
	} {
		if status, _, _ := get(t, base+"/api/projects/app/search"+query); status != http.StatusBadRequest {
			t.Errorf("GET search%.40s = %d, want 400", query, status)
		}
	}

	if projects.searched != nil {
		t.Errorf("searched %q, want nothing", projects.searched)
	}
}

// 言葉は、記録にも応答にも出さない
func TestSearchAPIProblems(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer

	logger := slog.New(slog.NewTextHandler(&logs, nil))

	tests := []struct {
		err    error
		status int
	}{
		{fmt.Errorf("search code of app: %w", usecase.ErrNotAnalyzed), http.StatusConflict},
		{fmt.Errorf("search code of app: %w", usecase.ErrProjectNotFound), http.StatusNotFound},
		{errors.New("search code of app: disk"), http.StatusInternalServerError},
	}
	for _, tt := range tests {
		projects := &projectList{searchErr: tt.err}
		base := startServerWith(t, logger, projects)

		status, _, body := get(t, base+"/api/projects/app/search?text="+url.QueryEscape("secretwords"))
		if status != tt.status || strings.Contains(body, "secretwords") {
			t.Errorf("GET search = %d %s, want %d without the words", status, body, tt.status)
		}
	}

	if got := logs.String(); !strings.Contains(got, "disk") || strings.Contains(got, "secretwords") {
		t.Errorf("logs = %s, want the reason without the words", got)
	}
}

// 画面が次の文字を探し始めて要求をやめると、探すのを止める。失敗ではないので、記録に出さない
func TestSearchAPIStopsWhenTheRequestIsCanceled(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer

	// 後に決めたものが先に動くので、サーバーが要求を終えてから、記録を読む
	t.Cleanup(func() {
		if got := logs.String(); strings.Contains(got, "api failed") {
			t.Errorf("logs = %s, want no failure", got)
		}
	})

	projects := &projectList{searching: make(chan struct{}), searchStopped: make(chan struct{})}
	base := startServerWith(t, slog.New(slog.NewTextHandler(&logs, nil)), projects)

	ctx, cancel := context.WithCancel(t.Context())

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/api/projects/app/search?text=a", http.NoBody)
	if err != nil {
		t.Fatal(err)
	}

	go func() {
		<-projects.searching
		cancel()
	}()

	res, err := http.DefaultClient.Do(req)
	if err == nil {
		res.Body.Close()
	}

	if !errors.Is(err, context.Canceled) {
		t.Errorf("Do() error = %v, want %v", err, context.Canceled)
	}

	select {
	case <-projects.searchStopped:
	case <-time.After(10 * time.Second):
		t.Fatal("the search did not stop")
	}
}

func (p *projectList) SearchCode(ctx context.Context, id string, texts []string) (usecase.CodeSearch, error) {
	if p.searching != nil {
		close(p.searching)
		<-ctx.Done()
		close(p.searchStopped)

		return usecase.CodeSearch{}, fmt.Errorf("search code of %s: %w", id, ctx.Err())
	}

	p.searched = append(p.searched, texts...)

	return p.searches[id], p.searchErr
}
