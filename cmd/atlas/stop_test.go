package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/yukihito-jokyu/atlas-tool/internal/adapter/web"
	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// PRJ-16。解析の途中で止めると、同じ保存先で次に起動したときに失敗と出て、もう一度解析すると解析済みになる。
func TestRunShowsAStoppedAnalysisAsFailedAndAnalyzesItAgain(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	repo := filepath.Join(t.TempDir(), "app")
	writeModule(t, repo)

	// 小さいリポジトリは止める前に解析し終えることがあるので、止めるまで終わらない解析で止める
	loading := make(chan struct{})
	block := sync.OnceFunc(func() { close(loading) })
	stuck := func(ctx context.Context, _ string, _ []string, _ func(domain.Progress)) (*domain.Analysis, error) {
		block()
		<-ctx.Done()

		return nil, fmt.Errorf("load: %w", ctx.Err())
	}

	site, _, stop := startRunWith(t, dir, freeAddress(t), nil, stuck)

	if got := postJSON(t, site+"/api/projects", `{"location":`+strconv.Quote(repo)+`}`); got != http.StatusCreated {
		t.Fatalf("POST /api/projects = %d, want %d", got, http.StatusCreated)
	}

	if got := postJSON(t, site+"/api/projects/app/analysis", ""); got != http.StatusAccepted {
		t.Fatalf("POST analysis = %d, want %d", got, http.StatusAccepted)
	}

	<-loading
	stop()

	site, _ = startRunIn(t, dir, freeAddress(t), nil)

	if got := listProjects(t, site); len(got) != 1 || got[0].State != string(domain.ProjectFailed) {
		t.Errorf("GET /api/projects on the next start = %+v, want failed", got)
	}

	if got := readAnalysis(t, site, "app"); got != (web.AnalysisResponse{State: string(domain.ProjectFailed)}) {
		t.Errorf("GET analysis on the next start = %+v, want failed", got)
	}

	if got := postJSON(t, site+"/api/projects/app/analysis", ""); got != http.StatusAccepted {
		t.Fatalf("POST analysis again = %d, want %d", got, http.StatusAccepted)
	}

	waitAnalyzed(t, site, "app")

	if got := listProjects(t, site); len(got) != 1 || got[0].State != string(domain.ProjectAnalyzed) {
		t.Errorf("GET /api/projects after analyzing again = %+v, want analyzed", got)
	}
}

func writeModule(t *testing.T, dir string) {
	t.Helper()

	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}

	write(t, dir, "go.mod", "module example.com/app\n\ngo 1.23\n")
	write(t, dir, "main.go", "package main\n\nfunc main() {}\n")
}

func readAnalysis(t *testing.T, site, id string) web.AnalysisResponse {
	t.Helper()

	req, err := http.NewRequestWithContext(
		t.Context(), http.MethodGet, site+"/api/projects/"+id+"/analysis", http.NoBody,
	)
	if err != nil {
		t.Fatal(err)
	}

	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()

	var got web.AnalysisResponse
	if err := json.NewDecoder(res.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}

	return got
}

func waitAnalyzed(t *testing.T, site, id string) {
	t.Helper()

	deadline := time.Now().Add(time.Minute)
	for time.Now().Before(deadline) {
		switch got := readAnalysis(t, site, id); got.State {
		case string(domain.ProjectAnalyzed):
			return
		case string(domain.ProjectAnalyzing):
			time.Sleep(50 * time.Millisecond)
		default:
			t.Fatalf("GET analysis = %+v, want it analyzed", got)
		}
	}

	t.Fatal("analysis did not finish in a minute")
}
