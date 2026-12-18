package web

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"runtime/debug"
	"time"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
	"github.com/yukihito-jokyu/atlas-tool/internal/usecase"
)

// 場所、ブランチと、解析しないフォルダの数行には十分で、間違えて送った大きなものを読み切らない大きさ
const maxAddRequest = 64 << 10

// VersionResponse は、GET /api/version の応答。
type VersionResponse struct {
	Version string `json:"version"`
}

// Projects は、一覧に出すプロジェクトを返し、プロジェクトを登録する。
type Projects interface {
	List() ([]usecase.ProjectSummary, error)
	// Add は、登録したプロジェクトの名前を返す。
	Add(ctx context.Context, location, branch string, skip []string) (string, error)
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

// AddProjectRequest は、POST /api/projects の要求。
type AddProjectRequest struct {
	// Location は、GitHub の URL か、この端末のフォルダ。フォルダは、絶対パスか、~ から書く。
	Location string `json:"location"`
	// Branch は、URL から取得して解析するブランチ。空なら既定のブランチにする。フォルダのときは使わない。
	Branch string   `json:"branch"`
	Skip   []string `json:"skip"`
}

// AddProjectResponse は、POST /api/projects で登録できたときの応答。
type AddProjectResponse struct {
	Name string `json:"name"`
}

// AddProjectProblem は、POST /api/projects で登録できなかったときの、422 の応答。
type AddProjectProblem struct {
	// Problem は、addProblems の名前のどれか。
	Problem string `json:"problem"`
}

var addProblems = []struct {
	err     error
	problem string
}{
	{usecase.ErrFolderNotFound, "notFound"},
	{domain.ErrNoGoMod, "noGoMod"},
	{usecase.ErrRegistered, "registered"},
	{domain.ErrNotGitHubURL, "badUrl"},
	{domain.ErrCredentialsInURL, "credentials"},
	{usecase.ErrRepoRegistered, "repoRegistered"},
	{usecase.ErrRepoNoGoMod, "repoNoGoMod"},
	{domain.ErrRepoUnreachable, "unreachable"},
	{domain.ErrBranchNotFound, "noBranch"},
	{domain.ErrOffline, "offline"},
	{domain.ErrNoGit, "noGit"},
	{usecase.ErrFetchTimeout, "timeout"},
	{domain.ErrFetchFailed, "fetchFailed"},
}

func handleVersion(logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, r, logger, http.StatusOK, VersionResponse{Version: currentVersion()})
	}
}

func handleProjects(logger *slog.Logger, projects Projects) http.HandlerFunc {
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

		writeJSON(w, r, logger, http.StatusOK, ProjectsResponse{Projects: items})
	}
}

func handleAddProject(logger *slog.Logger, projects Projects) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req AddProjectRequest

		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxAddRequest))
		if err == nil {
			err = json.Unmarshal(body, &req)
		}

		if err != nil {
			http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)

			return
		}

		// 画面を閉じたか「やめる」を押したら、取得も止める
		name, err := projects.Add(r.Context(), req.Location, req.Branch, req.Skip)
		for _, p := range addProblems {
			if errors.Is(err, p.err) {
				writeJSON(w, r, logger, http.StatusUnprocessableEntity, AddProjectProblem{Problem: p.problem})

				return
			}
		}

		// 画面を離れたか、atlas を止めたので、答える相手がいない
		if err != nil && r.Context().Err() != nil {
			return
		}

		if err != nil {
			fail(w, r, logger, err)

			return
		}

		writeJSON(w, r, logger, http.StatusCreated, AddProjectResponse{Name: name})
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

// 書き始めると状態の番号を変えられないので、先に JSON にしてから書く
func writeJSON(w http.ResponseWriter, r *http.Request, logger *slog.Logger, status int, body any) {
	out, err := json.Marshal(body)
	if err != nil {
		fail(w, r, logger, err)

		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	//nolint:errcheck // 書けないのは相手が切ったときで、もう返せる応答がない
	w.Write(append(out, '\n'))
}

func fail(w http.ResponseWriter, r *http.Request, logger *slog.Logger, err error) {
	logger.ErrorContext(r.Context(), "api failed", "method", r.Method, "path", r.URL.Path, "error", err)
	http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
}
