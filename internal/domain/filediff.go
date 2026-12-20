package domain

// FileDiff は、変わったファイルの差分（DIF-04）。
type FileDiff struct {
	// File は、Changes のものと同じ。Lines の、足した行と消した行の数は、Added と Deleted と同じになる。
	File ChangedFile
	// Before と After は、前と後のファイルの種類。足したファイルの前と、削除したファイルの後は、空にする。
	Before FileKind
	After  FileKind
	// Hunks は、変えた行と、その前後の変わっていない行。文字でないファイルと、中身を変えていないファイルでは空にする。
	Hunks []DiffHunk
	// Omitted は、多すぎるので Hunks に入れなかった行の数。変わっていない行も数える。
	Omitted int
}

// FileKind は、ファイルの種類。
type FileKind string

const (
	// KindFile は、ふつうのファイル。
	KindFile FileKind = "file"
	// KindExecutable は、実行できるファイル。
	KindExecutable FileKind = "executable"
	// KindSymlink は、シンボリックリンク。中身は、指す先の名前になる。
	KindSymlink FileKind = "symlink"
	// KindSubmodule は、サブモジュール。中身は、指すコミットを書いた 1 行になる。
	KindSubmodule FileKind = "submodule"
)

// DiffHunk は、続いている行のまとまり。種類を変えたファイルでは、前をすべて消すものと、後をすべて足すものに分かれる。
type DiffHunk struct {
	// Old と New は、初めの行の、前と後の番号。片側に行がなければ、行があるとしたときの番号にする。
	Old   int
	New   int
	Lines []DiffLine
}

// LineKind は、差分の行の種類。
type LineKind string

const (
	// LineSame は、変わっていない行。
	LineSame LineKind = "same"
	// LineAdded は、足した行。
	LineAdded LineKind = "added"
	// LineDeleted は、消した行。
	LineDeleted LineKind = "deleted"
)

// DiffLine は、差分の 1 行。
type DiffLine struct {
	Kind LineKind
	// Tokens は、行末の改行と \r を除いた中身。UTF-8 でないことがある。
	Tokens []Token
	// Cut は、長すぎるので Tokens に入れなかった、終わりのバイトの数。0 でなければ、CR はわからない。
	Cut int
	// CR は、改行が \r\n であること。
	CR bool
	// NoNewline は、ファイルの最後の行で、終わりに改行がないこと。
	NoNewline bool
}

// Color は、Go のコードの中身 before と after で、Hunks の行のコメントと文字列に印を付ける。中身を渡さない側の行は、そのままにする。
// 差分の行だけでは、複数行のコメントの途中かがわからないので、ファイルの全部から決める。
func (d *FileDiff) Color(before, after []byte) {
	olds, news := CodeLinesOf(before), CodeLinesOf(after)

	for _, hunk := range d.Hunks {
		old, current := hunk.Old-1, hunk.New-1

		for i := range hunk.Lines {
			line := &hunk.Lines[i]

			switch line.Kind {
			case LineDeleted:
				line.color(olds, old)

				old++

			case LineAdded:
				line.color(news, current)

				current++

			case LineSame:
				line.color(news, current)

				old++
				current++
			}
		}
	}
}

func (l *DiffLine) color(lines [][]Token, at int) {
	if at >= len(lines) {
		return
	}

	if l.Cut == 0 {
		l.Tokens = lines[at]

		return
	}

	left := 0
	for _, token := range l.Tokens {
		left += len(token.Text)
	}

	var tokens []Token

	for _, token := range lines[at] {
		if left == 0 {
			break
		}

		token.Text = token.Text[:min(left, len(token.Text))]
		left -= len(token.Text)

		tokens = append(tokens, token)
	}

	l.Tokens = tokens
}
