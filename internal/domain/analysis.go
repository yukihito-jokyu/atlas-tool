// Package domain は、解析結果の形を決める。
package domain

import (
	"errors"
	"slices"
	"time"
)

// 解析できない理由。
var (
	// ErrNoGoMod は、解析するフォルダと、その下の解析するフォルダのどこにも go.mod がないことを表す。
	ErrNoGoMod = errors.New("go.mod not found")
	// ErrNoGo は、PATH に go がないことを表す。
	ErrNoGo = errors.New("go not found")
	// ErrPartialClone は、部分 clone のリポジトリで、解析するコミットのファイルの中身が手元にないことを表す。
	ErrPartialClone = errors.New("file content not in the repository (partial clone)")
	// ErrNothingReadable は、読めるパッケージが 1 つもないことを表す。
	ErrNothingReadable = errors.New("no readable package")
)

// DefaultSkippedFolders は、解析しないフォルダの初めの値を返す。
func DefaultSkippedFolders() []string {
	return []string{"vendor/", "testdata/"}
}

// Analysis は、1 つのリポジトリの解析結果。
// ファイルのパスとフォルダは、解析したフォルダからの相対パスで、区切りは / にする。
type Analysis struct {
	// Commit は、解析したコミット。未コミットの変更があったときと、git で管理していないフォルダでは、空にする。
	Commit string
	// FromCommit は、作業中のフォルダでなく、ブランチのコミットを書き出して解析したこと。コードは、Commit から読む。
	FromCommit bool
	Condition  Condition
	// GoVersion は、解析したモジュールの go.mod に書いた go の版のうち、最も新しいもの。どれにも書いていなければ空にする。
	GoVersion string
	// Finished は、解析が終わった時刻。
	Finished time.Time
	Packages []Package
	Files    []File
	// ExcludedTests は、ビルドの条件で外れて解析しなかったテストのファイル（//go:build integration の _test.go など）。
	// Package は、そのフォルダのパッケージの Path にする。テストを解析しないときは入れない。
	ExcludedTests []File
	Functions     []Function
	Types         []Type
	Imports       []Import
	Uses          []Use
	// Refs は、ファイルごとの、リポジトリの中で定義した関数、メソッド、型の名前を書いた場所。1 つのファイルは 1 件だけにする。
	Refs []FileRefs
	// Definitions は、Refs が指す定義。同じ定義は 1 件だけにする。
	Definitions []Definition
	// Fields は、構造体のフィールドのうち、宣言したファイルとは別のファイルで名前を書いたもの（HOT-08）。
	Fields []Field
	// NameUses は、Refs、Fields、Calls、Entries から NameUses で数えた、ファイルで宣言した名前の印（HOT-08）。
	NameUses []NameUse
	Calls    []Call
	Entries  []Entry
	// Requests は、テストが送るリクエスト。ほかのテストの関数から呼ばれる補助の関数が送るものは、呼ぶ側のテストの関数ごとに入れる。
	Requests []Request
	// Unreadable は、読めなかったパッケージ。1 つのパッケージは 1 件だけにする。
	Unreadable []Unreadable
	// Missing は、取得できなかった依存のパッケージ。1 つのパッケージは 1 件だけにする。
	Missing []Missing
}

// Condition は、同じコミットでも解析結果を変える条件。
type Condition struct {
	// Skip は、解析しなかったフォルダ。書き方は Project の Skip と同じ。
	Skip []string
	// SkipTests は、テストのファイルを解析しなかったこと。
	SkipTests bool
	// Analyzer は、解析したプログラムを見分ける値。わからなければ空にする。
	Analyzer string
}

// Equal は、c と other が同じ条件かを返す。
func (c Condition) Equal(other Condition) bool {
	return c.Analyzer == other.Analyzer && c.Scope().Equal(other.Scope())
}

// Scope は、c のうち、プロジェクトの設定で変える範囲を返す。
func (c Condition) Scope() Scope {
	return Scope{Skip: c.Skip, SkipTests: c.SkipTests}
}

// IsOf は、a が、commit を condition で解析したものかを返す。
func (a *Analysis) IsOf(commit string, condition Condition) bool {
	return a.Commit == commit && a.Condition.Equal(condition)
}

// Reusable は、commit と condition で解析し直す代わりに、a を使えるかを返す。
// コミットか解析したプログラムがわからなければ、中身が同じとは言えないので、使えないとする。
// 取得できなかった依存か、構文の誤り以外で読めなかったパッケージがあれば、端末の様子しだいで結果が変わるので、使えないとする。
func (a *Analysis) Reusable(commit string, condition Condition) bool {
	return commit != "" && condition.Analyzer != "" && a.IsOf(commit, condition) &&
		len(a.Missing) == 0 &&
		!slices.ContainsFunc(a.Unreadable, func(u Unreadable) bool { return u.Reason != ReasonSyntax })
}

// Package は、Go のパッケージ。外部テストパッケージ（auth_test など）は、確かめる相手のパッケージに含める。
type Package struct {
	Path string
	Dir  string
}

// File は、Go のファイル。
type File struct {
	Path string
	// Package は、入っているパッケージの Path。
	Package string
}

// Function は、関数かメソッド。
type Function struct {
	// FullName は、go/types の Func.FullName と同じ形の名前。
	// init と _ は同じ名前を何度でも書けるので、File と行も見て区別する。
	FullName string
	Name     string
	// Receiver は、*OrderHandler や *List[T] のように書いたレシーバの型。関数では空にする。
	Receiver  string
	File      string
	StartLine int
	EndLine   int
	Comment   string
	// Digest は、func から閉じ括弧までの中身の指紋。中身が 1 バイトでも違えば違う値になり、行がずれただけでは変わらない（DIF-11）。
	Digest string
	// Satisfies は、メソッドが、読んだパッケージの直下の interface か error のメソッドとして、型に求められていること（HOT-08）。
	// 標準ライブラリだけが呼ぶ String や ServeHTTP は、呼び出しがつながらないので、これで使われていないとしない。
	Satisfies bool
}

// Type は、パッケージの直下で宣言した型。
type Type struct {
	Name    string
	File    string
	Line    int
	Comment string
}

// Import は、ファイルに書いた import の 1 行。標準ライブラリと外の部品の import も、テストのファイルの import も含める。
type Import struct {
	File string
	// Package は、import しているパッケージの Path。cgo を使うファイルでは "C" もある。
	Package string
	Line    int
}

// Use は、File が、同じリポジトリの UsedFile で宣言した名前を使っていること。
// interface 越しの呼び出しでは、UsedFile は interface を宣言したファイルになる。
type Use struct {
	File     string
	UsedFile string
}

// FileRefs は、File に書いた Ref を、行と列の順に並べたもの（MAP-11）。
// 参照の数は呼び出しより多いので、保存が大きくならないよう、ファイルと定義を Ref ごとに持たない。
type FileRefs struct {
	File string
	Refs []Ref
}

// Ref は、名前を書いた場所と、その名前の定義。
// 標準ライブラリと外の部品の名前、変数、定数、フィールド、パッケージの名前は入れない。
type Ref struct {
	Line int
	// Column は、go/token と同じく、行の初めから数えたバイトの位置で、1 から始まる。
	Column int
	// Definition は、Analysis の Definitions の番号。
	Definition int
}

// Field は、構造体のフィールドと、その名前を書いたファイル（HOT-08）。
// 参照の数は多いので、Ref と違い、書いた場所ではなくファイルだけを持つ。
type Field struct {
	Name string
	File string
	// Line は、フィールドの名前の行。
	Line int
	// Users は、名前を書いた、File とは別のファイル。テストのファイルも含め、パスの順に 1 回ずつ入れる。
	Users []string
}

// Definition は、関数、メソッド、パッケージの直下の型の定義。
type Definition struct {
	Name string
	File string
	// Line は、関数とメソッドでは Function の StartLine、型と interface のメソッドでは名前の行。
	Line int
	// Function は、関数とメソッドの FullName。型と interface のメソッドでは空にする。
	Function string
}

// Call は、関数の呼び出し。解析したリポジトリの関数どうしの呼び出しだけを入れる。
type Call struct {
	// Caller と Callee は、関数の FullName。関数リテラルの中の呼び出しでは、Caller は、それを囲む名前付きの関数にする。
	Caller string
	Callee string
	File   string
	Line   int
	// Order は、Caller の中で関数の名前が書かれている順で、1 から始まる。1 か所から複数の関数につながるときは、同じ番号にする。
	Order int
	Kind  CallKind
	// Via は、interface のメソッドの FullName。interface 越しでなければ空にする。
	Via string
}

// CallKind は、呼び出しの種類。
type CallKind string

const (
	// CallDirect は、関数やメソッドを名前で呼ぶこと。
	CallDirect CallKind = "direct"
	// CallInterface は、interface 越しに呼ぶこと。Callee は、実際に使われている実装。
	CallInterface CallKind = "interface"
	// CallFuncValue は、変数や引数で受け取った関数を呼ぶこと。Callee は、渡されうる関数。
	CallFuncValue CallKind = "funcValue"
	// CallPassed は、関数を呼ばずに値として書くこと。引数、リテラルの要素、代入、return など、書く所は問わない。
	// パッケージの変数の名前を書いた所では、Callee は、変数の初めの値に書いた関数。初めの値を作るために呼ぶ関数も含む。
	CallPassed CallKind = "passed"
)

// Entry は、HTTP の入口の登録。テストのファイルに書いた登録は入れない。
// 1 つの登録が、複数のメソッドを受けるか、違うルーターを渡して何度も呼ぶ関数の中にあれば、File と Line が同じ入口が複数になる。
type Entry struct {
	// Method は、登録に書いたメソッド。書いていない登録と、Gin の Any では、空にする。
	Method string
	// Path は、登録に書いたパス。example.com/x/ のようにホストを書いていれば、ホストから始まる。
	// Gin では、Group の接頭辞をつなげる。接頭辞が決まらなければ、…/orders のように、決まらない部分を … にする。
	// 別の ServeMux に渡して付く接頭辞は含めない。コードを読むだけでは値が決まらなければ、Method とともに空にする。
	// Gin の NoRoute のように、パスのない登録でも空にする。
	Path string
	// Handler は、受け付ける関数の FullName。関数リテラルでは、それを囲む名前付きの関数にする。
	// 標準ライブラリか外の部品の関数、別の ServeMux、1 つに決められないもの、ハンドラーのない登録では、空にする。
	Handler string
	File    string
	Line    int
	// Middleware は、Handler を包む関数と、Gin でその前に通る関数の FullName を、外側から順に並べたもの。
	// 解析したリポジトリの関数だけを入れる。たどれないものは入らないので、すべてとは限らない。
	// 関数リテラルで包むと、Handler と同じく、それを囲む名前付きの関数が入る。
	Middleware []string
	// Literals は、Handler か Middleware になる関数リテラル。名前で呼んだ関数の中で作って返したリテラルは、その関数を直せば変わるので入れない。
	Literals []Literal
}

// Literal は、関数リテラルを書いた場所。
type Literal struct {
	// Function は、リテラルを囲む名前付きの関数の FullName。
	Function  string
	File      string
	StartLine int
	EndLine   int
}

// Request は、テストがサーバーかルーターに送る HTTP のリクエスト。ハンドラーをじかに呼ぶときに渡すものは入れない。
type Request struct {
	// Test は、送るテストの関数の FullName。同じテストが送る、メソッドとパスが同じリクエストは 1 件だけにする。
	Test string
	// Method は、決まらなければ空にする。
	Method string
	// Path からは、ホストとクエリーを除く。決まらない部分は、/users/… や …/users のように … にする。
	Path string
}

// Unreadable は、読めなかったパッケージ。読めなかったものの中身は、ほかの表に入れない。
type Unreadable struct {
	// Package は、パッケージの Path。外部テストパッケージ（auth_test など）では、確かめる相手の Path にする。
	Package string
	// Test は、読めなかったのがテストだけであること。本体は、あればほかの表に入っている。
	Test   bool
	Reason Reason
	// File と Line は、誤りの場所。わからなければ空と 0 にする。
	File string
	Line int
	// Cause は、このパッケージが使っている、壊れたパッケージの Path。なければ空にする。
	Cause string
	// Skipped は、解析しないフォルダの中のパッケージであること。解析するパッケージが import したときだけ入る。
	Skipped bool
}

// Missing は、取得できなかった依存のパッケージと、その直し方。
type Missing struct {
	// Package は、import のパス。
	Package string
	// Command は、File のあるフォルダで打つコマンド。File の replace の先を直すときは空にする。
	Command string
	// File は、直す go.mod か go.work。解析したフォルダの外にあれば、../ で始まる。
	File string
}

// Reason は、パッケージを読めなかった理由の種類。
type Reason string

const (
	// ReasonSyntax は、構文の誤り。
	ReasonSyntax Reason = "syntax"
	// ReasonType は、型の誤り。import したパッケージが見つからないこと、import の循環、cgo の誤りも含む。
	ReasonType Reason = "type"
	// ReasonList は、go がパッケージとして扱えないこと。フォルダの名前を import のパスにできないことも含む。
	ReasonList Reason = "list"
)
