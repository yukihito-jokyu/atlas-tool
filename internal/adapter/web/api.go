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

// 応答の理由の名前。noGit は PATH に git がないこと、outsideGit は git で管理していないフォルダであることを表す。
const (
	noGit      = "noGit"
	outsideGit = "outsideGit"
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
	// Git は、変更の確認と注意するファイルで git を使えない理由を返す。登録していなければ usecase.ErrProjectNotFound を返す。
	Git(ctx context.Context, id string) (usecase.GitProblem, error)
	// Remove は、プロジェクトを一覧から外す。登録していなければ usecase.ErrProjectNotFound を返す。
	Remove(id string) error
	// Packages は、保存した解析結果から、パッケージの図を返す。登録していなければ usecase.ErrProjectNotFound を、
	// 使える解析結果がなければ usecase.ErrNotAnalyzed を返す。
	Packages(id, selected string) (usecase.PackageView, error)
	// Files は、保存した解析結果から、フォルダとファイルの木に出すファイルを返す。返すエラーは Packages と同じ。
	Files(id string) ([]domain.FileSize, error)
	// Overview は、保存した解析結果から、全体の数と、直すと影響が広いパッケージを返す。返すエラーは Packages と同じ。
	Overview(id string) (usecase.Overview, error)
	// Code は、保存した解析結果にある path のファイルのコードを返す。返すエラーは Packages と同じほか、
	// usecase.ErrCodeNotAnalyzed、usecase.ErrCodeUnreadable、usecase.ErrCodeTooLarge を返す。
	Code(ctx context.Context, id, path string) (usecase.Code, error)
	// FileMap は、保存した解析結果から、path のファイルの前後を返す。返すエラーは Packages と同じ。
	FileMap(id, path string) (usecase.FileView, error)
	// FunctionMap は、保存した解析結果から、choice の関数の前後と届く入口を返す。limit は、呼んでいる側をたどる段の上限で、0 ならすべてたどる。返すエラーは Packages と同じ。
	FunctionMap(id string, choice usecase.FunctionChoice, limit int) (usecase.FunctionView, error)
}

// API は、画面の API が使うもの。
type API struct {
	// Projects は、/api/projects で、一覧を作り、登録する。
	Projects Projects
	// Analyses は、/api/projects/{id}/analysis で、解析を始め、その様子を返す。
	Analyses Analyses
	// Names は、/api/projects/{id}/names で、検索欄で探すものを返す。
	Names Names
	// CodeSearcher は、/api/projects/{id}/search で、コードの中から探す。
	CodeSearcher CodeSearcher
	// Entries は、/api/projects/{id}/entry で、入口から呼ばれる関数を返す。
	Entries Entries
	// Changes は、/api/projects/{id}/changes で、変更で確かめる場所を、branches で、比べるブランチの候補を返す。
	Changes Changes
	// Hotspots は、/api/projects/{id}/hotspots で、注意するファイルを返す。
	Hotspots Hotspots
	// Tours は、/api/projects/{id}/tour で、読む順番を返し、tour/order で、読む順番を変え、tour/read で、読んだファイルを読み、足す。
	Tours Tours
	// Rules は、/api/projects/{id}/rules で、atlas.yml のルールを確かめた結果を返す。
	Rules Rules
	// Marks は、/api/projects/{id}/marks で、変更の確認で確認した印を読み、付け外す。
	Marks Marks
	// GoWork は、/api/projects/{id}/changes の流すテストのコマンドで、GOWORK=off で流すパッケージを選ぶ。
	GoWork GoWork
	// Settings は、/api/projects/{id}/settings で、プロジェクトの設定を読み、置き換える。
	Settings Settings
}

// GoWork は、dir からの folders（/ で区切る）のうち、そこで go を動かすと go.work を使い、その use にそこのモジュールがないものを返す。
type GoWork func(ctx context.Context, dir string, folders []string) []string

// Analyses は、プロジェクトの解析を始め、その様子を返す。どちらも、登録していないプロジェクトには usecase.ErrProjectNotFound を返す。
type Analyses interface {
	// Start は、解析を始めて、終わるのを待たずに返る。解析が動いていれば、新しく始めずに、その様子を返す。
	Start(id string) (usecase.AnalysisRun, error)
	Progress(id string) (usecase.AnalysisRun, error)
	// Cancel は、解析をやめ、やめた後の様子を返す。解析していなければ、何もせずに今の様子を返す。
	Cancel(id string) (usecase.AnalysisRun, error)
}

// Names は、保存した解析結果から、検索欄で探すファイルと関数を返す（SCH-01）。登録していなければ usecase.ErrProjectNotFound を、
// 使える解析結果がなければ usecase.ErrNotAnalyzed を返す。
type Names interface {
	Names(id string) (usecase.Names, error)
}

// Entries は、保存した解析結果から、choice の入口から呼ばれる関数を、呼ばれる順に返す（ENT-01〜ENT-07）。
// 返すエラーは Names と同じ。
type Entries interface {
	Entry(id string, choice usecase.EntryChoice) (usecase.EntryView, error)
}

// Hotspots は、保存した解析結果のファイルの注意度を、高い順に返す。変更回数は since からの履歴で数える。
// 登録していなければ usecase.ErrProjectNotFound を、使える解析結果がなければ usecase.ErrNotAnalyzed を返す。
type Hotspots interface {
	Hotspots(ctx context.Context, id string, since time.Time) ([]domain.Hotspot, error)
}

// Tours は、保存した解析結果から、初めて読む人がファイルを読む順番を返す（TUR-01〜TUR-03）。
// 登録していなければ usecase.ErrProjectNotFound を、使える解析結果がなければ usecase.ErrNotAnalyzed を返す。
// ReadFiles と MarkRead は、読む順番で読んだファイルを読み、足す（TUR-04、TUR-06）。どちらも、登録していなければ
// usecase.ErrProjectNotFound を返す。ArrangeTour は、読む順番を files の順に並べ、removed を外して保存する（TUR-05、TUR-06）。登録していなければ
// usecase.ErrProjectNotFound を、使える解析結果がなければ usecase.ErrNotAnalyzed を、読む順番にないファイルを含めば
// usecase.ErrNotInTour を返す。
type Tours interface {
	Tour(id string) (usecase.TourView, error)
	ArrangeTour(id string, files, removed []string) (usecase.TourView, error)
	ReadFiles(id string) ([]string, error)
	MarkRead(id, path string) error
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
	// Stale は、保存した解析結果が、今の設定と違う解析しないフォルダかテストで作ったものであること（SET-05）。
	Stale bool `json:"stale,omitempty"`
}

// GitResponse は、GET /api/projects/{id}/git の応答。
type GitResponse struct {
	// Problem は、変更の確認と注意するファイルで git を使えない理由で、noGit か outsideGit。使えるときと、わからないときは空にする。
	Problem string `json:"problem"`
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

// AnalysisResponse は、POST と GET の /api/projects/{id}/analysis と、POST /api/projects/{id}/analysis/cancel の応答。
type AnalysisResponse struct {
	// State は、domain.ProjectState の値。
	State string `json:"state"`
	// Stage は、解析中のときの段階で、stageNames の名前のどれか。解析中でなければ、Stage と Started を空にする。
	Stage string `json:"stage"`
	// Branch は、解析中か失敗のときの、解析するブランチ。空なら作業中のフォルダを解析する。
	Branch string `json:"branch"`
	// Started は、解析を始めた時刻を RFC 3339 で書いたもの。
	Started string `json:"started"`
	// Reason は、失敗のときの理由で、failureReasons の名前か other。失敗でなければ空にする。
	Reason string `json:"reason"`
	// Failed は、失敗した時刻を RFC 3339 で書いたもの。止められた解析では空にする。
	Failed string `json:"failed"`
	// Previous は、解析中か失敗のときに、保存した前回の解析結果が終わった時刻を RFC 3339 で書いたもの。なければ空にする。
	Previous string `json:"previous"`
	// Files、Functions、Calls は、終わった段階で数えたもの。終わっていない段階の数は 0 にする。
	Files     int `json:"files"`
	Functions int `json:"functions"`
	Calls     int `json:"calls"`
	// Percent は、解析中のときの、終わった割合。見積もれないうちは 0 にする。
	Percent int `json:"percent"`
	// Remaining は、解析中のときの、終わるまでの残りの秒数で、切り上げる。見積もれないうちと、見込んだ時刻を過ぎたら 0 にする。
	Remaining int `json:"remaining"`
}

// PackagesResponse は、GET /api/projects/{id}/packages?package=<Path> の応答（DIR-01）。
type PackagesResponse struct {
	// Packages は、path の順に並べる。
	Packages []PackageItem `json:"packages"`
	// Imports は、テスト以外のファイルの、リポジトリの中のパッケージへの import を、パッケージの組ごとに 1 つにしたもの。
	Imports []PackageImport `json:"imports"`
	// Selected は、選んでいるパッケージの path。選んでいないときと、解析結果にないパッケージを選んだときは空にする。
	Selected string `json:"selected"`
	// Impacts は、Selected を直すと影響を受けるパッケージ。段、path の順に並べる。
	Impacts []PackageImpact `json:"impacts"`
}

// PackagesProblem は、GET /api/projects/{id}/packages、files、overview、file-map、function-map、hotspots、tour、rules で、
// 使える解析結果がないときの、409 の応答。
type PackagesProblem struct {
	// Problem は、notAnalyzed。
	Problem string `json:"problem"`
}

// FilesResponse は、GET /api/projects/{id}/files の応答（DIR-02）。
type FilesResponse struct {
	// Files は、path の順に並べる。
	Files []FileItem `json:"files"`
	// MostUsed は、ファイルを選ばずにファイルの単位を開いたときに選ぶファイル（MAP-14）。どのファイルも使われていなければ空にする。
	MostUsed string `json:"mostUsed"`
}

// FileItem は、フォルダとファイルの木の 1 つのファイル。
type FileItem struct {
	// Path は、解析したフォルダからの相対パス。
	Path string `json:"path"`
	Test bool   `json:"test"`
	// Functions は、ファイルに書いた、本体のある関数とメソッドの数。テストのファイルでは、テストの関数も数える。
	Functions int `json:"functions"`
}

// PackageItem は、図の 1 つのパッケージ。
type PackageItem struct {
	Path string `json:"path"`
	// Dir は、解析したフォルダからの相対パス。
	Dir string `json:"dir"`
	// Files は、テストのファイルも含めた数。Functions は、テスト以外の関数とメソッドの数。
	Files     int `json:"files"`
	Functions int `json:"functions"`
	// TestFiles は、Files のうちのテストのファイルの数。TestImports は、テストのファイルが import する、
	// リポジトリの中のほかのパッケージ。path の順に並べる。
	TestFiles   int      `json:"testFiles"`
	TestImports []string `json:"testImports"`
}

// PackageImport は、from のパッケージが to のパッケージを import していること。
type PackageImport struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// PackageImpact は、選んだパッケージを直すと影響を受けるパッケージ。depth は段で、1 なら直接、2 以上なら間接。
type PackageImpact struct {
	Path  string `json:"path"`
	Depth int    `json:"depth"`
}

// domain.Stage の順に並べる。
var stageNames = [...]string{"waiting", "readFiles", "findFunctions", "traceCalls", "matchTests"}

// 解析と、変更の確認の、失敗の理由。どれにも当たらなければ other とし、詳しい理由は記録にだけ出す。
var failureReasons = []struct {
	err    error
	reason string
}{
	{usecase.ErrStopped, "stopped"},
	{domain.ErrNoGoMod, "noGoMod"},
	{domain.ErrNoGo, "noGo"},
	{domain.ErrNoGit, noGit},
	{domain.ErrBranchNotFound, "noBranch"},
	{domain.ErrBranchGone, "branchGone"},
	{domain.ErrBaseGone, "baseGone"},
	{domain.ErrPartialClone, "partialClone"},
	{domain.ErrNothingReadable, "nothingReadable"},
	{domain.ErrRepoUnreachable, "unreachable"},
	{domain.ErrOffline, "offline"},
	{usecase.ErrFetchTimeout, "timeout"},
	{domain.ErrFetchFailed, "fetchFailed"},
	{domain.ErrNotRepository, outsideGit},
	{domain.ErrDetachedHead, "detached"},
	{domain.ErrNoDefaultBranch, "noBase"},
	{domain.ErrNoMergeBase, "noMergeBase"},
	{domain.ErrShallowClone, "shallowClone"},
	{domain.ErrWorktreeUnreadable, "worktreeUnreadable"},
	{domain.ErrWorktreeMoved, "worktreeMoved"},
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
	{domain.ErrNoGit, noGit},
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
				Stale: s.Stale,
			}
			if !s.Finished.IsZero() {
				item.Finished = s.Finished.Format(time.RFC3339)
			}

			items = append(items, item)
		}

		writeJSON(w, r, logger, http.StatusOK, ProjectsResponse{Projects: items})
	}
}

func handleGit(logger *slog.Logger, projects Projects) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		problem, err := projects.Git(r.Context(), r.PathValue("id"))
		if errors.Is(err, usecase.ErrProjectNotFound) {
			http.NotFound(w, r)

			return
		}

		if err != nil {
			fail(w, r, logger, err)

			return
		}

		writeJSON(w, r, logger, http.StatusOK, GitResponse{Problem: gitProblem(problem)})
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

func handleRemoveProject(logger *slog.Logger, projects Projects) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		err := projects.Remove(r.PathValue("id"))
		if errors.Is(err, usecase.ErrProjectNotFound) {
			http.NotFound(w, r)

			return
		}

		if err != nil {
			fail(w, r, logger, err)

			return
		}

		w.WriteHeader(http.StatusNoContent)
	}
}

func handlePackages(logger *slog.Logger, projects Projects) http.HandlerFunc {
	return handleSaved(logger, "package", projects.Packages, newPackagesResponse)
}

// handleSaved は、プロジェクトの ID と、クエリーの name の値で、保存した解析結果から読み、応答の形にして返す。
func handleSaved[T, R any](
	logger *slog.Logger, name string, read func(id, value string) (T, error), respond func(T) R,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		view, err := read(r.PathValue("id"), r.URL.Query().Get(name))
		if err != nil {
			failSaved(w, r, logger, err)

			return
		}

		writeJSON(w, r, logger, http.StatusOK, respond(view))
	}
}

func handleFiles(logger *slog.Logger, projects Projects) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		files, err := projects.Files(r.PathValue("id"))
		if err != nil {
			failSaved(w, r, logger, err)

			return
		}

		res := FilesResponse{Files: make([]FileItem, 0, len(files)), MostUsed: domain.MostUsedFile(files)}
		for _, f := range files {
			res.Files = append(res.Files, FileItem{Path: f.File.Path, Test: f.File.IsTest(), Functions: f.Functions})
		}

		writeJSON(w, r, logger, http.StatusOK, res)
	}
}

// failSaved は、保存した解析結果を読めなかった理由を返す。登録していなければ 404、使える解析結果がなければ 409 にする。
func failSaved(w http.ResponseWriter, r *http.Request, logger *slog.Logger, err error) {
	switch {
	case errors.Is(err, usecase.ErrProjectNotFound):
		http.NotFound(w, r)
	case errors.Is(err, usecase.ErrNotAnalyzed):
		writeJSON(w, r, logger, http.StatusConflict, PackagesProblem{Problem: string(domain.ProjectNotAnalyzed)})
	default:
		fail(w, r, logger, err)
	}
}

func newPackagesResponse(view usecase.PackageView) PackagesResponse {
	res := PackagesResponse{
		Packages: make([]PackageItem, 0, len(view.Map.Packages)),
		Imports:  make([]PackageImport, 0, len(view.Map.Imports)),
		Selected: view.Selected,
		Impacts:  make([]PackageImpact, 0, len(view.Impacts)),
	}

	for _, p := range view.Map.Packages {
		res.Packages = append(res.Packages, PackageItem{
			Path: p.Package.Path, Dir: p.Package.Dir, Files: p.Files, Functions: p.Functions,
			TestFiles: p.TestFiles, TestImports: append([]string{}, p.TestImports...),
		})
	}

	for _, imp := range view.Map.Imports {
		res.Imports = append(res.Imports, PackageImport{From: imp.From, To: imp.To})
	}

	for _, impact := range view.Impacts {
		res.Impacts = append(res.Impacts, PackageImpact{Path: impact.Target.Path, Depth: impact.Depth})
	}

	return res
}

func handleAnalysis(
	logger *slog.Logger, status int, read func(id string) (usecase.AnalysisRun, error),
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		run, err := read(r.PathValue("id"))
		if errors.Is(err, usecase.ErrProjectNotFound) {
			http.NotFound(w, r)

			return
		}

		if err != nil {
			fail(w, r, logger, err)

			return
		}

		writeJSON(w, r, logger, status, newAnalysisResponse(run))
	}
}

func newAnalysisResponse(run usecase.AnalysisRun) AnalysisResponse {
	res := AnalysisResponse{
		State:     string(run.State),
		Files:     run.Progress.Files,
		Functions: run.Progress.Functions,
		Calls:     run.Progress.Calls,
	}
	switch run.State {
	case domain.ProjectAnalyzing:
		res.Stage = stageNames[run.Progress.Stage]
		res.Branch = run.Branch
		res.Started = run.Started.Format(time.RFC3339)
		res.Previous = formatTime(run.Previous)
		res.Percent = run.Estimate.Percent
		res.Remaining = wholeSeconds(run.Estimate.Remaining)

	case domain.ProjectFailed:
		res.Branch = run.Branch
		res.Reason = failureReason(run.Err)
		res.Failed = formatTime(run.Failed)
		res.Previous = formatTime(run.Previous)

	case domain.ProjectAnalyzed, domain.ProjectNotAnalyzed:
	}

	return res
}

func failureReason(err error) string {
	for _, r := range failureReasons {
		if errors.Is(err, r.err) {
			return r.reason
		}
	}

	return "other"
}

func gitProblem(problem usecase.GitProblem) string {
	switch problem {
	case usecase.GitMissing:
		return noGit
	case usecase.GitOutside:
		return outsideGit
	case usecase.GitUsable:
	}

	return ""
}

// wholeSeconds は、残りの時間を、切り上げた秒数にする。
func wholeSeconds(remaining time.Duration) int {
	return int((remaining + time.Second - 1) / time.Second)
}

func formatTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}

	return t.Format(time.RFC3339)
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
