package domain

import (
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// ブランチ同士を比べられない理由。ブランチがないことは ErrBranchNotFound、中身が手元にないことは ErrPartialClone で表す。
var (
	// ErrNoMergeBase は、2 つのコミットに共通の祖先がなく、分かれた時点が決まらないことを表す。
	ErrNoMergeBase = errors.New("no common ancestor")
	// ErrShallowClone は、履歴を途中までしか取得していない（浅い clone）ので、分かれた時点が手元にないことを表す。
	ErrShallowClone = errors.New("common ancestor not in the repository (shallow clone)")
	// ErrDetachedHead は、HEAD がブランチでなくコミットを指していて、今いるブランチがないことを表す。
	ErrDetachedHead = errors.New("not on a branch (detached HEAD)")
	// ErrNoDefaultBranch は、リポジトリの既定のブランチが見つからないことを表す。
	ErrNoDefaultBranch = errors.New("default branch not found")
	// ErrBranchGone と ErrBaseGone は、選んだ確かめるブランチか、比べる先のブランチが、手元にも origin にもないことを表す。
	ErrBranchGone = errors.New("branch to review not found")
	ErrBaseGone   = errors.New("base branch not found")
)

// 作業中の変更を比べられない理由。
var (
	// ErrWorktreeUnreadable は、作業中のフォルダに、読めないファイルがあることを表す。
	ErrWorktreeUnreadable = errors.New("cannot read a file in the working tree")
	// ErrWorktreeMoved は、比べた後に作業中のフォルダが変わり、比べたときの中身がもうないことを表す。
	ErrWorktreeMoved = errors.New("working tree changed since it was compared")
)

// Snapshot は、ある時点の、作業中のフォルダの中身（DIF-02）。
type Snapshot struct {
	// Head は、そのときの今いるコミット。
	Head string
	// Tree は、すべての変更と新しいファイルを入れた、リポジトリ全体のツリーの名前。中身が同じなら、同じ名前になる。
	Tree string
}

// ErrNotChanged は、差分を読もうとしたファイルが、Changes にないことを表す。
var ErrNotChanged = errors.New("file not in the changes")

// Branch は、手元か origin にあるブランチ（DIF-01）。
type Branch struct {
	Name string
	// Commits は、比べる先にないコミットの数（DIF-14）。git rev-list --count <比べる先>..<ブランチ> と同じ。
	Commits int
	// Last は、ブランチの最後のコミットの日時。
	Last time.Time
}

// Changes は、From から To までに変わったファイル（DIF-03）。
type Changes struct {
	// From は、変える前のコミット。ブランチ同士では、比べる先の今のコミットでなく、2 つが分かれた時点のコミット。
	From string
	// To は、変えた後のコミット。作業中の変更では、Snapshot の Tree。
	To    string
	Files []ChangedFile
}

// ChangedFile は、変わったファイル。
// 中身を変えずに実行できるかだけを変えたファイルは、Status が ChangeModified で、Binary が false、Added と Deleted が 0 になる。
type ChangedFile struct {
	// Path は、変えた後のパス。削除したファイルでは、前のパス。
	// Analysis と同じく、解析するフォルダからの相対パスで、その外のファイルは ../ で始まる。UTF-8 でないことがある。
	Path string
	// OldPath は、名前を変えたときの、前のパス。ほかでは空にする。
	OldPath string
	Status  ChangeStatus
	// Submodule は、前か後がサブモジュールであること。Added と Deleted は、指すコミットを 1 行と数えたもの。
	Submodule bool
	// Binary は、文字でない中身を変えたので、行を数えられないこと。Added と Deleted は 0 にする。
	// 中身を変えずに名前などだけを変えたときは、文字のファイルと同じく、0 行変えたものとして false にする。
	Binary  bool
	Added   int
	Deleted int
	// Lines は、変えた行。上から順に並べる。前か後が Go のファイルのときだけ入れ、ほかでは空にする（DIF-13）。
	Lines []LineChange
}

// ShownPath は、Path を、画面に出し、URL と API で渡せる文字にしたもの。UTF-8 でない名前と、引用符で始まる名前は、"\xff.go" のように引用符を付けて書く。
// バイトを置き換えるだけだと、違うファイルが同じ名前になる。
func (f ChangedFile) ShownPath() string {
	return shownPath(f.Path)
}

// ShownOldPath は、OldPath を ShownPath と同じ文字にしたもの。
func (f ChangedFile) ShownOldPath() string {
	return shownPath(f.OldPath)
}

func shownPath(path string) string {
	// 引用符で始まる名前も引用符を付けて書かないと、UTF-8 でない名前を書いたものと重なることがある
	if utf8.ValidString(path) && !strings.HasPrefix(path, `"`) {
		return path
	}

	return strconv.Quote(path)
}

// LineChange は、続けて変えた行。Old の行が New の行に変わったことを表す。
type LineChange struct {
	Old LineRange
	New LineRange
}

// LineRange は、Start 行目から Count 行。Count が 0 なら、Start 行目のすぐ後ろの位置を指し、ファイルの初めでは Start も 0 になる。
type LineRange struct {
	Start int
	Count int
}

// ChangeStatus は、ファイルか関数の変わり方。説明は、ファイルのもの。関数では FunctionChange に書く。
type ChangeStatus string

const (
	// ChangeAdded は、ファイルを足したこと。
	ChangeAdded ChangeStatus = "added"
	// ChangeDeleted は、ファイルを削除したこと。
	ChangeDeleted ChangeStatus = "deleted"
	// ChangeModified は、中身か、実行できるかを変えたこと。
	ChangeModified ChangeStatus = "modified"
	// ChangeRenamed は、名前か置き場所を変えたこと。中身も変えていることがある。
	ChangeRenamed ChangeStatus = "renamed"
	// ChangeType は、ファイル、シンボリックリンク、サブモジュールの間で種類を変えたこと。
	ChangeType ChangeStatus = "type"
)

// ChangeEnd は、変更の前か後。Changes の From か To のコミットを表す。
type ChangeEnd string

const (
	// EndBefore は、Changes の From。
	EndBefore ChangeEnd = "before"
	// EndAfter は、Changes の To。
	EndAfter ChangeEnd = "after"
)
