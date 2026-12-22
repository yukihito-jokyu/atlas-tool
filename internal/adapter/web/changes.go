package web

import (
	"context"
	"log/slog"
	"net/http"
	"net/url"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
	"github.com/yukihito-jokyu/atlas-tool/internal/usecase"
)

// Changes は、選んだブランチの変更で確かめる場所と、選べるブランチを返す。どれも、登録していないプロジェクトには usecase.ErrProjectNotFound を返す。
type Changes interface {
	// Start は、変更の前と後のコードの解析を始めて、終わるのを待たずに返る。
	Start(ctx context.Context, id string, selected usecase.Selection) (usecase.Comparison, error)
	// Read は、解析を始めずに、今の様子か結果を返す。limit は、影響をたどる段の上限で、0 ならすべてたどる。
	Read(ctx context.Context, id string, selected usecase.Selection, limit int) (usecase.Comparison, error)
	// Branches は、選べるブランチを、base と比べたコミットの数を付けて返す。base が空なら、既定のブランチと比べる。
	Branches(ctx context.Context, id, base string) (usecase.BranchList, error)
	// WorktreeFiles は、まだコミットしていない変更で変わったファイルを返す。
	WorktreeFiles(ctx context.Context, id string) (usecase.ChangedFiles, error)
	// Files は、usecase.Comparison の Compared の間で変わったファイルを返す。
	Files(ctx context.Context, id string, commits usecase.CommitPair) (usecase.ChangedFiles, error)
	// Diff は、Files の path のファイルの差分を返す。なければ domain.ErrNotChanged を返す。
	Diff(ctx context.Context, id string, commits usecase.CommitPair, path string) (domain.FileDiff, error)
}

// ChangesResponse は、GET /api/projects/{id}/changes?branch=<ブランチ>&base=<比べる先>&depth=<深さ> と、
// POST /api/projects/{id}/changes?branch=<ブランチ>&base=<比べる先> の応答（DIF-07、DIF-08）。
// 作業中の変更（DIF-02）は、branch と base の代わりに worktree=1 で選ぶ。GET に、前の応答の baseCommit と headCommit も付けると、
// 今の中身でなく、そのときの中身の結果を返す。もうなければ、problem を worktreeMoved にする。
// branch がなければ今いるブランチ、base がなければ既定のブランチにする。深さは、function-map と同じ。結果は、state が analyzed のときだけ入れ、ほかでは 0 と空にする。
type ChangesResponse struct {
	// State は、domain.ProjectState の値。notAnalyzed なら、POST で前と後のコードの解析を始める。
	State string `json:"state"`
	// Worktree は、作業中の変更を、今いるコミットと比べていること。Branch は今いるブランチで、ブランチにいなければ空、Base はいつも空にする。
	Worktree bool `json:"worktree"`
	// Branch は、確かめるブランチ。Base は、比べる先のブランチ。選んでいないものが見つかる前に失敗したら、空にする。
	Branch string `json:"branch"`
	Base   string `json:"base"`
	// Current は、Branch が今いるブランチであること。違えば、作業中のフォルダのコードは、Branch のコードと違うことがある。
	Current bool `json:"current"`
	// Commits は、Base にない Branch のコミットの数。Last は、その最後のコミットの日時を RFC 3339 で書いたもので、1 つもなければ空にする（DIF-14）。
	// failed のときと、作業中の変更では、0 と空にする。
	Commits int    `json:"commits"`
	Last    string `json:"last"`
	// BaseCommit と HeadCommit は、比べた 2 つのコミット。作業中の変更の HeadCommit は、中身のツリー。
	// Worktree と一緒に、changes/files と changes/diff に渡す。比べられないときは空にする。
	BaseCommit string `json:"baseCommit"`
	HeadCommit string `json:"headCommit"`
	// Problem は、failed のときの理由で、failureReasons の名前か other。ほかでは空にする。
	Problem string `json:"problem"`
	// Progress は、analyzing のときだけ入れる（DIF-16）。
	Progress *ChangesProgress `json:"progress,omitempty"`
	// Uncommitted は、結果に入っていない、今いるブランチの未コミットの変更か新しいファイルがあること。
	Uncommitted bool `json:"uncommitted"`
	// Files は、変わったファイルの数。GoFiles は、そのうち Go のファイルの数。変更した関数がないときに、何が変わっていないのかを見分ける（DIF-15）。
	Files   int `json:"files"`
	GoFiles int `json:"goFiles"`
	// Depth は、places を出した段の上限。0 なら、すべて。
	Depth  int          `json:"depth"`
	Counts ChangeCounts `json:"counts"`
	// Functions は、差分のファイルごとの、変更した関数。counts の changed に数えないテストの関数も、印を付けて入れる。
	Functions []FileFunctions `json:"functions"`
	// Deeper は、depth の段より先で影響を受ける関数の数。0 でなければ、places と、counts の impacts と untested は途中までである。
	Deeper int `json:"deeper"`
	// Places は、確認する場所。影響を受けるテスト以外の関数を、段の順に並べる。
	Places []ChangePlace `json:"places"`
	// Entries は、変更した関数から届く入口。depth の段より先にあるものも入れる。
	Entries []ChangeEntry `json:"entries"`
	// Unread は、読めなかったので、変更した関数を見落としているかもしれない Go のファイル。
	Unread []string `json:"unread"`
	// Unreadable は、読めなかったパッケージ。before のもの、after のもの、の順に並べる。Missing は、取得できなかった依存のパッケージ。
	// どちらかがあれば、影響も見落としているかもしれない。Unreadable は、nothingReadable で failed のときも入れる。
	Unreadable []UnreadablePackage `json:"unreadable"`
	Missing    []string            `json:"missing"`
	// Tests は、流すテスト（DIF-12）。変更したテストと、変更した関数から届くテストを、depth に関わらず、ファイル、行の順に並べる。
	// 作業中のフォルダにあるとは限らない、後のコードのテストである。
	Tests []ChangeTest `json:"tests"`
	// TestCommand は、tests を流すコマンド。端末に貼れば、どのフォルダからでも、作業中のフォルダのコードで流す。tests がなければ空にする。
	TestCommand string `json:"testCommand"`
	// TestRun は、TestCommand から、作業中のフォルダへ移る cd を除いたもの。PR に貼る報告（REP-01）に書く。
	// 読む人の手元では、作業中のフォルダの場所が違い、場所を書くと、利用者のフォルダの名前が人に伝わる。
	TestRun string `json:"testRun"`
}

// ChangeTest は、流すテストの関数。line は、始まる行。
type ChangeTest struct {
	File string `json:"file"`
	Line int    `json:"line"`
	Name string `json:"name"`
}

// UnreadablePackage は、読めなかったパッケージと、その理由。コードの中身と、go の出した文は入れない。
type UnreadablePackage struct {
	Package string `json:"package"`
	// End は、読めなかった側で、before か after。
	End string `json:"end"`
	// Reason は、domain.Reason の値。
	Reason string `json:"reason"`
	// Test は、読めなかったのがテストだけであること。
	Test bool `json:"test,omitempty"`
	// File と Line は、誤りの場所。わからなければ入れない。
	File string `json:"file,omitempty"`
	Line int    `json:"line,omitempty"`
	// Cause は、このパッケージが使っている、壊れたパッケージ。なければ入れない。
	Cause string `json:"cause,omitempty"`
}

// ChangesProgress は、変更の前と後のコードの解析を合わせた進み具合。
type ChangesProgress struct {
	// End は、解析している側で、before か after。Last は、その後に解析する側がないこと。before で Last なら、後の側は解析し終えている。
	End  string `json:"end"`
	Last bool   `json:"last"`
	// Stage は、stageNames の名前のどれか。
	Stage string `json:"stage"`
	// Percent は、2 つを合わせた、終わった割合。見積もれないうちは 0 にする。
	Percent int `json:"percent"`
	// Remaining は、終わるまでの残りの秒数で、切り上げる。見積もれないうちは 0 にし、見込んだ時刻を過ぎたら 1 にする。
	Remaining int `json:"remaining"`
}

// ChangeCounts は、変更した関数、影響する関数、そのうちのテストがない関数、届く入口の数。どれにも、テストの関数を入れない。
type ChangeCounts struct {
	Changed  int `json:"changed"`
	Impacts  int `json:"impacts"`
	Untested int `json:"untested"`
	Entries  int `json:"entries"`
}

// FileFunctions は、file の差分にある、変更した関数。file は、changes/files の path。
type FileFunctions struct {
	File      string            `json:"file"`
	Functions []ChangedFunction `json:"functions"`
}

// ChangedFunction は、変更した関数。
type ChangedFunction struct {
	// ID は、places の callees が指す番号。移した関数は、両方のファイルに同じ番号で出る。
	ID   int    `json:"id"`
	Name string `json:"name"`
	// OldName は、名前を変えたときの、前の名前。
	OldName string `json:"oldName,omitempty"`
	// Status は、added、deleted、modified、renamed のどれか。
	Status string `json:"status"`
	Test   bool   `json:"test,omitempty"`
	// Line と OldLine は、file の、後と前の始まる行。その側になければ入れない。
	Line    int `json:"line,omitempty"`
	OldLine int `json:"oldLine,omitempty"`
	// OtherFile は、別のファイルへ移したときの、もう片側のファイル。
	OtherFile string `json:"otherFile,omitempty"`
}

// ChangePlace は、確認する場所の 1 つの関数。
type ChangePlace struct {
	// FullName、File、Line は、つながりの条件の function、file、line にそのまま使う。
	FullName string `json:"fullName"`
	Name     string `json:"name"`
	File     string `json:"file"`
	Line     int    `json:"line"`
	Depth    int    `json:"depth"`
	// Tested は、名前でじかに呼ぶテストがあること。
	Tested bool `json:"tested"`
	// Before は、変える前のコードで見つけたこと。calls は変える前の行で、今は呼んでいないかもしれない。
	Before bool `json:"before"`
	// Calls は、1 つ手前の段の関数を呼んでいる所。行の順に、1 つ以上ある。
	Calls []ChangeCall `json:"calls"`
	// Callees は、calls で呼ぶ関数の番号（DIF-09）。depth が 1 なら functions の id、ほかなら places の番号。
	Callees []int `json:"callees"`
	// Entries は、この関数が受け付ける入口の、entries の番号。
	Entries []int `json:"entries"`
	// Digest は、この関数と、前か後のコードで呼ぶ関数をたどって届く関数の中身の指紋（DIF-11）。確認した印は、これが同じときだけ出す。depth を変えても変わらない。
	Digest string `json:"digest"`
}

// ChangeCall は、file の line 行目で、name の関数を呼ぶこと。
type ChangeCall struct {
	File string `json:"file"`
	Line int    `json:"line"`
	Name string `json:"name"`
}

// ChangeEntry は、届く入口。method と path は、コードから読み取れないと空になる。file と line は、登録を書いた場所。
// before は、変える前のコードにだけある登録であること。
type ChangeEntry struct {
	Method string `json:"method"`
	Path   string `json:"path"`
	File   string `json:"file"`
	Line   int    `json:"line"`
	Before bool   `json:"before"`
}

func handleChanges(
	logger *slog.Logger,
	status int,
	read func(ctx context.Context, id string, selected usecase.Selection, limit int) (usecase.Comparison, error),
	goWork GoWork,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		limit := depthLimit(query)
		selected := usecase.Selection{
			Worktree: isWorktree(query), Branch: query.Get("branch"), Base: query.Get("base"),
			Taken: domain.Snapshot{Head: query.Get("baseCommit"), Tree: query.Get("headCommit")},
		}

		found, err := read(r.Context(), r.PathValue("id"), selected, limit)
		if err != nil {
			failChanges(w, r, logger, err)

			return
		}

		var outside []string
		if len(found.Review.Tests) > 0 {
			outside = goWork(r.Context(), found.Dir, testFolders(found.Review.Tests))
		}

		writeJSON(w, r, logger, status, newChangesResponse(found, limit, outside))
	}
}

func isWorktree(query url.Values) bool {
	return query.Get("worktree") == "1"
}

func newChangesResponse(found usecase.Comparison, limit int, outside []string) ChangesResponse {
	review := found.Review
	res := ChangesResponse{
		State:       string(found.State),
		Worktree:    found.Worktree,
		Branch:      found.Branch,
		Base:        found.Base,
		Current:     found.Current,
		Commits:     found.Commits,
		Last:        formatTime(found.Last),
		BaseCommit:  found.Compared.Base,
		HeadCommit:  found.Compared.Head,
		Uncommitted: found.Uncommitted,
		Files:       review.ChangedFiles,
		GoFiles:     review.GoFiles,
		Depth:       limit,
		Counts: ChangeCounts{
			Changed:  review.Changed,
			Impacts:  len(review.Places),
			Untested: review.Untested(),
			Entries:  len(review.Entries),
		},
		Functions:   newFileFunctions(review.Files),
		Deeper:      review.Deeper,
		Places:      make([]ChangePlace, 0, len(review.Places)),
		Entries:     make([]ChangeEntry, 0, len(review.Entries)),
		Unread:      append([]string{}, review.Unread...),
		Unreadable:  newUnreadable(review.Unreadable),
		Missing:     append([]string{}, review.Missing...),
		Tests:       make([]ChangeTest, 0, len(review.Tests)),
		TestCommand: testCommand(found.Dir, review.Tests, outside),
		TestRun:     testRun(review.Tests, outside),
	}

	for _, test := range review.Tests {
		res.Tests = append(res.Tests, ChangeTest{File: test.File, Line: test.StartLine, Name: test.Name})
	}

	if found.State == domain.ProjectAnalyzing {
		res.Progress = &ChangesProgress{
			End: string(found.Progress.End), Last: found.Progress.Last, Stage: stageNames[found.Progress.Stage],
			Percent: found.Progress.Percent, Remaining: wholeSeconds(found.Progress.Remaining),
		}
	}

	if found.Err != nil {
		res.Problem = failureReason(found.Err)
	}

	for _, place := range review.Places {
		calls := make([]ChangeCall, 0, len(place.Calls))
		for _, call := range place.Calls {
			calls = append(calls, ChangeCall{File: call.File, Line: call.Line, Name: call.Callee})
		}

		res.Places = append(res.Places, ChangePlace{
			FullName: place.FullName,
			Name:     place.ShortName(),
			File:     place.File,
			Line:     place.StartLine,
			Depth:    place.Depth,
			Tested:   place.Tested,
			Before:   place.Before,
			Calls:    calls,
			Callees:  append([]int{}, place.Callees...),
			Entries:  append([]int{}, place.Entries...),
			Digest:   place.Digest,
		})
	}

	for _, entry := range review.Entries {
		res.Entries = append(res.Entries, ChangeEntry{
			Method: entry.Method, Path: entry.Path, File: entry.File, Line: entry.Line, Before: entry.Before,
		})
	}

	return res
}

func newFileFunctions(files []domain.FileFunctions) []FileFunctions {
	found := make([]FileFunctions, 0, len(files))

	for _, file := range files {
		functions := make([]ChangedFunction, 0, len(file.Functions))
		for _, fn := range file.Functions {
			functions = append(functions, ChangedFunction{
				ID: fn.ID, Name: fn.Name, OldName: fn.OldName, Status: string(fn.Status), Test: fn.Test,
				Line: fn.Line, OldLine: fn.OldLine, OtherFile: fn.OtherFile,
			})
		}

		found = append(found, FileFunctions{File: file.File, Functions: functions})
	}

	return found
}

func newUnreadable(unreadable []domain.UnreadableEnd) []UnreadablePackage {
	found := make([]UnreadablePackage, 0, len(unreadable))
	for _, u := range unreadable {
		found = append(found, UnreadablePackage{
			Package: u.Package, End: string(u.End), Reason: string(u.Reason), Test: u.Test,
			File: u.File, Line: u.Line, Cause: u.Cause,
		})
	}

	return found
}
