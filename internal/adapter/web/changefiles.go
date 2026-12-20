package web

import (
	"errors"
	"log/slog"
	"net/http"
	"unicode/utf8"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
	"github.com/yukihito-jokyu/atlas-tool/internal/usecase"
)

// ChangedFilesResponse は、GET /api/projects/{id}/changes/files?baseCommit=<コミット>&headCommit=<コミット> の応答（DIF-04）。
// コミットは、changes の応答の baseCommit と headCommit。応答の worktree が true なら、worktree=1 も付ける。
// ブランチの名前で選ばないので、ブランチが動いても、changes の結果と同じ範囲になる。
type ChangedFilesResponse struct {
	// Problem は、比べられない理由で、changes の problem と同じ名前。比べられれば空にする。
	Problem string `json:"problem"`
	// Files は、git diff と同じ順に並べる。
	Files []ChangedFileItem `json:"files"`
}

// ChangedFileItem は、変わったファイル。
type ChangedFileItem struct {
	// Path は、プロジェクトのフォルダからのパスで、外のファイルは ../ で始まる。UTF-8 でない名前と、引用符で始まる名前は、"\xff.go" のように引用符を付けて書く。
	Path string `json:"path"`
	// OldPath は、名前を変えたときの、前のパス。ほかでは空にする。
	OldPath string `json:"oldPath"`
	// Status は、added、deleted、modified、renamed、type のどれか。type は、ファイル、リンク、サブモジュールの間で種類を変えたこと。
	Status string `json:"status"`
	// Binary は、文字でない中身を変えたので、行を数えられないこと。
	Binary bool `json:"binary"`
	// Submodule は、行の数が、サブモジュールの指すコミットを 1 行と数えたものであること。
	Submodule bool `json:"submodule"`
	Added     int  `json:"added"`
	Deleted   int  `json:"deleted"`
}

// WorktreeFilesResponse は、GET /api/projects/{id}/changes/worktree の応答で、まだコミットしていない変更（DIF-02）で変わったファイルの数。
type WorktreeFilesResponse struct {
	// Problem は、比べられない理由で、changes の problem と同じ名前。比べられれば空にする。
	Problem string `json:"problem"`
	// Files は、changes/files が返すファイルの数。
	Files int `json:"files"`
}

// FileDiffResponse は、GET /api/projects/{id}/changes/diff?baseCommit=<コミット>&headCommit=<コミット>&file=<path> の応答（DIF-04）。
// file は、changes/files の path。そこにないファイルは、あっても 404 にする。
type FileDiffResponse struct {
	// Problem は、作業中の変更の、比べたときの中身がもうないときだけ、worktreeMoved にして入れる。ほかのものは空にする。
	Problem string `json:"problem,omitempty"`
	// Before と After は、前と後のファイルの種類で、file、executable、symlink、submodule のどれか。その側にファイルがなければ空にする。
	Before string `json:"before"`
	After  string `json:"after"`
	// Hunks は、変えた行と、その前後 3 行まで。行の中身を変えていないときと、文字でないファイルでは、空にする。
	Hunks []DiffHunk `json:"hunks"`
	// Omitted は、多すぎるので hunks に入れなかった行の数。
	Omitted int `json:"omitted"`
	// Replaced は、UTF-8 でないバイトを U+FFFD に置き換えたこと。
	Replaced bool `json:"replaced"`
}

// DiffHunk は、続いている行。old と new は、初めの行の、前と後の番号。
type DiffHunk struct {
	Old   int        `json:"old"`
	New   int        `json:"new"`
	Lines []DiffLine `json:"lines"`
}

// DiffLine は、差分の 1 行。20 万行でも応答が大きくなりすぎないよう、めったにないものは、あるときだけ入れる。
type DiffLine struct {
	// Kind は、same、added、deleted のどれか。
	Kind string `json:"kind"`
	// Tokens は、行末の改行を除いた中身。definition は入れない。
	Tokens []CodeToken `json:"tokens"`
	// Cut は、長すぎるので入れなかった、行の終わりのバイトの数。
	Cut int `json:"cut,omitempty"`
	// CR は、改行が CRLF であること。
	CR bool `json:"cr,omitempty"`
	// NoNewline は、ファイルの最後の行で、終わりに改行がないこと。
	NoNewline bool `json:"noNewline,omitempty"`
}

func comparedCommits(r *http.Request) usecase.CommitPair {
	query := r.URL.Query()

	return usecase.CommitPair{Base: query.Get("baseCommit"), Head: query.Get("headCommit"), Worktree: isWorktree(query)}
}

func handleChangedFiles(logger *slog.Logger, changes Changes) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		found, err := changes.Files(r.Context(), r.PathValue("id"), comparedCommits(r))
		if err != nil {
			failChangedFiles(w, r, logger, err)

			return
		}

		res := ChangedFilesResponse{Files: make([]ChangedFileItem, 0, len(found.Files))}
		if found.Err != nil {
			res.Problem = failureReason(found.Err)
		}

		for _, file := range found.Files {
			res.Files = append(res.Files, ChangedFileItem{
				Path: file.ShownPath(), OldPath: file.ShownOldPath(), Status: string(file.Status),
				Binary: file.Binary, Submodule: file.Submodule, Added: file.Added, Deleted: file.Deleted,
			})
		}

		writeJSON(w, r, logger, http.StatusOK, res)
	}
}

func handleWorktreeFiles(logger *slog.Logger, changes Changes) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		found, err := changes.WorktreeFiles(r.Context(), r.PathValue("id"))
		if err != nil {
			failChangedFiles(w, r, logger, err)

			return
		}

		res := WorktreeFilesResponse{Files: len(found.Files)}
		if found.Err != nil {
			res.Problem = failureReason(found.Err)
		}

		writeJSON(w, r, logger, http.StatusOK, res)
	}
}

func handleFileDiff(logger *slog.Logger, changes Changes) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		diff, err := changes.Diff(r.Context(), r.PathValue("id"), comparedCommits(r), r.URL.Query().Get("file"))
		if errors.Is(err, domain.ErrWorktreeMoved) {
			writeJSON(w, r, logger, http.StatusOK, FileDiffResponse{Problem: failureReason(err), Hunks: []DiffHunk{}})

			return
		}

		if err != nil {
			failChangedFiles(w, r, logger, err)

			return
		}

		writeJSON(w, r, logger, http.StatusOK, newFileDiffResponse(diff))
	}
}

func failChangedFiles(w http.ResponseWriter, r *http.Request, logger *slog.Logger, err error) {
	switch {
	// 画面を離れたか、atlas を止めたので、答える相手がいない
	case r.Context().Err() != nil:
	case errors.Is(err, usecase.ErrProjectNotFound), errors.Is(err, domain.ErrNotChanged):
		http.NotFound(w, r)
	case errors.Is(err, usecase.ErrBadCommit):
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
	default:
		fail(w, r, logger, err)
	}
}

func newFileDiffResponse(diff domain.FileDiff) FileDiffResponse {
	res := FileDiffResponse{
		Before: string(diff.Before), After: string(diff.After),
		Hunks: make([]DiffHunk, 0, len(diff.Hunks)), Omitted: diff.Omitted,
	}

	for _, hunk := range diff.Hunks {
		lines := make([]DiffLine, 0, len(hunk.Lines))

		for _, line := range hunk.Lines {
			tokens := make([]CodeToken, 0, len(line.Tokens))
			for _, token := range line.Tokens {
				tokens = append(tokens, CodeToken{Text: token.Text, Kind: string(token.Kind)})
				res.Replaced = res.Replaced || !utf8.ValidString(token.Text)
			}

			lines = append(lines, DiffLine{
				Kind: string(line.Kind), Tokens: tokens, Cut: line.Cut, CR: line.CR, NoNewline: line.NoNewline,
			})
		}

		res.Hunks = append(res.Hunks, DiffHunk{Old: hunk.Old, New: hunk.New, Lines: lines})
	}

	return res
}
