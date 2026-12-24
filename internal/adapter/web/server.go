package web

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/yukihito-jokyu/atlas-tool/internal/usecase"
)

const readHeaderTimeout = 5 * time.Second

//go:embed dist
var dist embed.FS

// Serve は、ctx が切れるまで ln で画面と API を配る。ctx が切れて止まったときは nil を返す。
// token は、GET /api/instance で返す、この起動の印。
func Serve(ctx context.Context, logger *slog.Logger, ln net.Listener, token string, api API) error {
	site, err := fs.Sub(dist, "dist")
	if err != nil {
		return fmt.Errorf("open embedded site: %w", err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/version", handleVersion(logger))
	mux.HandleFunc("GET /api/instance", handleInstance(token))
	mux.HandleFunc("GET /api/projects", handleProjects(logger, api.Projects))
	mux.HandleFunc("POST /api/projects", handleAddProject(logger, api.Projects))
	mux.HandleFunc("DELETE /api/projects/{id}", handleRemoveProject(logger, api.Projects))
	mux.HandleFunc("GET /api/projects/{id}/settings", handleSettings(logger, api.Settings))
	mux.HandleFunc("PUT /api/projects/{id}/settings", handleSaveSettings(logger, api.Settings))
	mux.HandleFunc("GET /api/projects/{id}/git", handleGit(logger, api.Projects))
	mux.HandleFunc("GET /api/projects/{id}/packages", handlePackages(logger, api.Projects))
	mux.HandleFunc("GET /api/projects/{id}/files", handleFiles(logger, api.Projects))
	mux.HandleFunc("GET /api/projects/{id}/names", handleNames(logger, api.Names))
	mux.HandleFunc("GET /api/projects/{id}/search", handleSearch(logger, api.CodeSearcher))
	mux.HandleFunc("GET /api/projects/{id}/overview", handleOverview(logger, api.Projects))
	mux.HandleFunc("GET /api/projects/{id}/code", handleCode(logger, api.Projects))
	mux.HandleFunc("GET /api/projects/{id}/file-map", handleFileMap(logger, api.Projects))
	mux.HandleFunc("GET /api/projects/{id}/function-map", handleFunctionMap(logger, api.Projects))
	mux.HandleFunc("GET /api/projects/{id}/entry", handleEntry(logger, api.Entries))
	mux.HandleFunc("GET /api/projects/{id}/hotspots", handleHotspots(logger, api.Hotspots))
	mux.HandleFunc("GET /api/projects/{id}/tour", handleTour(logger, api.Tours))
	mux.HandleFunc("PUT /api/projects/{id}/tour/order", handleArrangeTour(logger, api.Tours))
	mux.HandleFunc("GET /api/projects/{id}/tour/read", handleReadFiles(logger, api.Tours))
	mux.HandleFunc("PUT /api/projects/{id}/tour/read", handleMarkRead(logger, api.Tours))
	mux.HandleFunc("GET /api/projects/{id}/rules", handleRules(logger, api.Rules))
	mux.HandleFunc("GET /api/projects/{id}/changes", handleChanges(logger, http.StatusOK, api.Changes.Read, api.GoWork))
	// GET で始めると、ほかのサイトのページから、重い解析を始められる（NFR-05）
	mux.HandleFunc("POST /api/projects/{id}/changes", handleChanges(logger, http.StatusAccepted,
		func(ctx context.Context, id string, selected usecase.Selection, _ int) (usecase.Comparison, error) {
			return api.Changes.Start(ctx, id, selected)
		}, api.GoWork))
	mux.HandleFunc("GET /api/projects/{id}/changes/worktree", handleWorktreeFiles(logger, api.Changes))
	mux.HandleFunc("GET /api/projects/{id}/changes/files", handleChangedFiles(logger, api.Changes))
	mux.HandleFunc("GET /api/projects/{id}/changes/diff", handleFileDiff(logger, api.Changes))
	mux.HandleFunc("GET /api/projects/{id}/branches", handleBranches(logger, api.Changes))
	mux.HandleFunc("GET /api/projects/{id}/marks", handleMarked(logger, api.Marks))
	mux.HandleFunc("PUT /api/projects/{id}/marks", handleMark(logger, api.Marks))
	// ANA-12。解析は要求の ctx でなく atlas が動いている間進むので、画面を離れても続く
	mux.HandleFunc("POST /api/projects/{id}/analysis", handleAnalysis(logger, http.StatusAccepted, api.Analyses.Start))
	mux.HandleFunc("GET /api/projects/{id}/analysis", handleAnalysis(logger, http.StatusOK, api.Analyses.Progress))
	// DELETE にしないのは、保存した解析結果を消すと読めるため
	mux.HandleFunc(
		"POST /api/projects/{id}/analysis/cancel", handleAnalysis(logger, http.StatusOK, api.Analyses.Cancel),
	)
	mux.Handle("/api/", http.NotFoundHandler())
	mux.Handle("/", http.FileServerFS(site))

	_, port, err := net.SplitHostPort(ln.Addr().String())
	if err != nil {
		return fmt.Errorf("read server port: %w", err)
	}

	// 取得している git は端末から切り離して動かすので、Ctrl-C が届かない。止めるときは、要求の ctx を切って
	// git を止めさせ、作りかけのフォルダを消し終えるまで待つ
	var handling sync.WaitGroup

	handler := onlyHosts(
		http.NewCrossOriginProtection().Handler(mux),
		ln.Addr().String(),
		net.JoinHostPort("localhost", port),
	)
	srv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			handling.Add(1)
			defer handling.Done()

			handler.ServeHTTP(w, r)
		}),
		ReadHeaderTimeout: readHeaderTimeout,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}

	// Shutdown は、ブラウザが先に張っただけの接続も待つので、Ctrl-C ですぐに終わらない
	stop := context.AfterFunc(ctx, func() { srv.Close() })
	defer stop()

	logger.InfoContext(ctx, "atlas started", "version", currentVersion(), "address", ln.Addr())

	err = srv.Serve(ln)

	handling.Wait()

	if !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve site: %w", err)
	}

	logger.InfoContext(ctx, "atlas stopped")

	return nil
}

// 外のサイトが自分の名前を 127.0.0.1 に向け直すと（DNS rebinding）、そのページから API を読めてしまうため。
func onlyHosts(next http.Handler, hosts ...string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !slices.Contains(hosts, r.Host) {
			http.Error(w, http.StatusText(http.StatusForbidden), http.StatusForbidden)

			return
		}

		next.ServeHTTP(w, r)
	})
}
