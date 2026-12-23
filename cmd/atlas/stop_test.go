package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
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
	stuck := func(ctx context.Context, _ string, _ domain.Scope, _ func(domain.Progress)) (*domain.Analysis, error) {
		block()
		<-ctx.Done()

		return nil, fmt.Errorf("load: %w", ctx.Err())
	}

	site, _, stop := startRunWith(t, dir, anyLoopbackPort, nil, stuck)

	if got := postJSON(t, site+"/api/projects", `{"location":`+strconv.Quote(repo)+`}`); got != http.StatusCreated {
		t.Fatalf("POST /api/projects = %d, want %d", got, http.StatusCreated)
	}

	if got := postJSON(t, site+"/api/projects/app/analysis", ""); got != http.StatusAccepted {
		t.Fatalf("POST analysis = %d, want %d", got, http.StatusAccepted)
	}

	<-loading
	stop()

	site, _ = startRunIn(t, dir, anyLoopbackPort, nil)

	if got := listProjects(t, site); len(got) != 1 || got[0].State != string(domain.ProjectFailed) {
		t.Errorf("GET /api/projects on the next start = %+v, want failed", got)
	}

	stopped := web.AnalysisResponse{State: string(domain.ProjectFailed), Reason: "stopped"}
	if got := readAnalysis(t, site, "app"); got != stopped {
		t.Errorf("GET analysis on the next start = %+v, want failed because it was stopped", got)
	}

	if got := postJSON(t, site+"/api/projects/app/analysis", ""); got != http.StatusAccepted {
		t.Fatalf("POST analysis again = %d, want %d", got, http.StatusAccepted)
	}

	waitAnalyzed(t, site, "app")

	if got := listProjects(t, site); len(got) != 1 || got[0].State != string(domain.ProjectAnalyzed) {
		t.Errorf("GET /api/projects after analyzing again = %+v, want analyzed", got)
	}
}

// PRJ-16。強制終了した atlas の、解析を始めた印と一時のフォルダが残っていれば、起動したときに失敗とし、一時のフォルダを消す。
func TestRunAfterAKillShowsFailedAndRemovesTemporaryFolders(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	saved := openStore(t, dir)

	err := saved.SaveProjects([]domain.Project{{ID: "app", Dir: "/src/app"}, {ID: "other", Dir: "/src/other"}})
	if err != nil {
		t.Fatal(err)
	}

	if err := saved.MarkUnfinished("app"); err != nil {
		t.Fatal(err)
	}

	for _, leftover := range []string{"export-1/app", "clone-1", "app"} {
		if err := os.MkdirAll(filepath.Join(saved.TempDir(), leftover), 0o700); err != nil {
			t.Fatal(err)
		}
	}

	site, _ := startRunIn(t, dir, anyLoopbackPort, nil)

	states := []string{}
	for _, p := range listProjects(t, site) {
		states = append(states, p.State)
	}

	if want := []string{"failed", "notAnalyzed"}; !slices.Equal(states, want) {
		t.Errorf("GET /api/projects states = %v, want %v", states, want)
	}

	for _, leftover := range []string{"export-1", "clone-1"} {
		if _, err := os.Stat(filepath.Join(saved.TempDir(), leftover)); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s after starting = %v, want removed", leftover, err)
		}
	}

	// tmp の下に置いた利用者のフォルダは、登録したプロジェクトかもしれないので残す。
	if _, err := os.Stat(filepath.Join(saved.TempDir(), "app")); err != nil {
		t.Errorf("user folder after starting = %v, want kept", err)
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
