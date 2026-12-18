package web

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"runtime/debug"
	"time"

	"github.com/yukihito-jokyu/atlas-tool/internal/usecase"
)

// VersionResponse は、GET /api/version の応答。
type VersionResponse struct {
	Version string `json:"version"`
}

// ProjectLister は、一覧に出すプロジェクトを返す。
type ProjectLister interface {
	List() ([]usecase.ProjectSummary, error)
}

// ProjectsResponse は、GET /api/projects の応答。
type ProjectsResponse struct {
	Projects []ProjectItem `json:"projects"`
}

// ProjectItem は、一覧の 1 つのプロジェクト。
type ProjectItem struct {
	Name     string `json:"name"`
	Location string `json:"location"`
	// State は、domain.ProjectState の値。
	State     string `json:"state"`
	GoVersion string `json:"goVersion"`
	Files     int    `json:"files"`
	// Finished は、最後に解析が終わった時刻を RFC 3339 で書いたもの。解析結果がなければ空にする。
	Finished string `json:"finished"`
}

func handleVersion(logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, r, logger, VersionResponse{Version: currentVersion()})
	}
}

func handleProjects(logger *slog.Logger, projects ProjectLister) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		summaries, err := projects.List()
		if err != nil {
			fail(w, r, logger, err)

			return
		}

		items := make([]ProjectItem, 0, len(summaries))

		for _, s := range summaries {
			item := ProjectItem{
				Name: s.Name, Location: s.Location, State: string(s.State), GoVersion: s.GoVersion, Files: s.Files,
			}
			if !s.Finished.IsZero() {
				item.Finished = s.Finished.Format(time.RFC3339)
			}

			items = append(items, item)
		}

		writeJSON(w, r, logger, ProjectsResponse{Projects: items})
	}
}

// 2 つ目の atlas が、記録したアドレスで動いているのが同じ保存先の atlas かを確かめるのに使う。画面は使わないので型を作らない。
func handleInstance(token string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		//nolint:errcheck // 書けないのは相手が切ったときで、もう返せる応答がない
		io.WriteString(w, token)
	}
}

func currentVersion() string {
	return displayVersion(debug.ReadBuildInfo())
}

func displayVersion(info *debug.BuildInfo, ok bool) string {
	if !ok || info.Main.Version == "" || info.Main.Version == "(devel)" {
		return "devel"
	}

	return info.Main.Version
}

func writeJSON(w http.ResponseWriter, r *http.Request, logger *slog.Logger, body any) {
	w.Header().Set("Content-Type", "application/json")

	if err := json.NewEncoder(w).Encode(body); err != nil {
		fail(w, r, logger, err)
	}
}

// 理由には保存先のパスなどが入るので、応答には入れず、記録にだけ出す。
func fail(w http.ResponseWriter, r *http.Request, logger *slog.Logger, err error) {
	logger.ErrorContext(r.Context(), "api failed", "method", r.Method, "path", r.URL.Path, "error", err)
	http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
}
