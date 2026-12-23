package domain

import (
	"errors"
	"slices"
	"strings"
)

// ErrOutdatedAnalysis は、保存した解析結果の形が今の版と違い、解析し直しが要ることを表す。
var ErrOutdatedAnalysis = errors.New("saved analysis is outdated")

// リポジトリを取得できない理由。GitHub は、ないリポジトリと読む権限がないリポジトリを、同じ答えで返すので分けない。
var (
	ErrRepoUnreachable = errors.New("repository not found or not readable")
	ErrBranchNotFound  = errors.New("branch not found")
	ErrOffline         = errors.New("cannot reach the server")
	ErrNoGit           = errors.New("git not found")
	ErrFetchFailed     = errors.New("fetch failed")
)

// ErrNotRepository は、フォルダを git で管理していないので、履歴と変更を読めないことを表す（ANA-24）。
var ErrNotRepository = errors.New("not in a git repository")

// Project は、解析するリポジトリ。
type Project struct {
	// ID は、プロジェクトを見分ける名前。解析結果は、この名前で保存する。
	ID string
	// Dir は、リポジトリのフォルダ。
	Dir string
	// URL は、GitHub から取得したリポジトリの URL。端末のフォルダを指定して追加したときは空にする。
	URL string
	// Branch は、解析するブランチ。今いるブランチと違えば、作業中のフォルダを変えずに、そのブランチのコミットを解析する。
	// 空なら、作業中のフォルダを解析する。URL から取得したときは、空なら既定のブランチを取得する。
	Branch string
	// Skip は、解析しないフォルダ。書き方は gosource.Load の skip と同じ。
	Skip []string
	// SkipTests は、テストのファイルを解析しないこと（SET-03）。前の版の一覧から読んでも今までどおり解析するよう、解析しない側を持つ。
	SkipTests bool
	// Depth は、呼んでいる側をたどる深さの初めの値（SET-03）。1、3、all のどれかで、空なら 3 にする。
	Depth string
	// Period は、注意するファイルで変更を数える期間の初めの値（SET-03）。空なら 90 日にする。
	Period ChurnPeriod
}

// Scope は、解析する範囲。
type Scope struct {
	// Skip は、解析しないフォルダ。書き方は Project の Skip と同じ。
	Skip []string
	// SkipTests は、テストのファイルを解析しないこと。
	SkipTests bool
}

// Equal は、s と other が同じ範囲かを返す。解析しないフォルダの並びと重なりは、範囲を変えないので比べない。
func (s Scope) Equal(other Scope) bool {
	return s.SkipTests == other.SkipTests && slices.Equal(folderSet(s.Skip), folderSet(other.Skip))
}

// Scope は、p を解析する範囲を返す。
func (p Project) Scope() Scope {
	return Scope{Skip: p.Skip, SkipTests: p.SkipTests}
}

// Condition は、p を analyzer で解析するときの条件を返す。
func (p Project) Condition(analyzer string) Condition {
	return Condition{Skip: p.Skip, SkipTests: p.SkipTests, Analyzer: analyzer}
}

// ProjectState は、プロジェクトの解析の様子。
type ProjectState string

const (
	// ProjectNotAnalyzed は、使える解析結果がないこと。保存した結果の形が古いときと、読めないときも含む。
	ProjectNotAnalyzed ProjectState = "notAnalyzed"
	// ProjectAnalyzed は、解析結果があること。
	ProjectAnalyzed ProjectState = "analyzed"
	// ProjectAnalyzing は、解析していること。ほかの解析が終わるのを待っている間も含む。
	ProjectAnalyzing ProjectState = "analyzing"
	// ProjectFailed は、この起動で最後に始めた解析に失敗したか、前の起動で解析の途中で止められたこと。
	ProjectFailed ProjectState = "failed"
)

// IsBranchName は、name が git のブランチの名前に使えるか（git check-ref-format --branch と同じ決まり）。
func IsBranchName(name string) bool {
	if name == "" || name == "HEAD" || strings.HasPrefix(name, "-") || strings.HasSuffix(name, ".") ||
		strings.Contains(name, "..") || strings.Contains(name, "@{") ||
		strings.ContainsFunc(
			name,
			func(r rune) bool { return r < ' ' || r == 0x7f || strings.ContainsRune(" ~^:?*[\\", r) },
		) {
		return false
	}

	for part := range strings.SplitSeq(name, "/") {
		if part == "" || strings.HasPrefix(part, ".") || strings.HasSuffix(part, ".lock") {
			return false
		}
	}

	return true
}

func folderSet(folders []string) []string {
	return slices.Compact(slices.Sorted(slices.Values(folders)))
}
