package domain

import (
	"bytes"
	"go/scanner"
	"go/token"
	"slices"
)

// TokenKind は、コードの色分けの種類（MAP-11）。画面案が色を付けるのは、コメントと文字列だけ。
type TokenKind string

const (
	// TokenPlain は、色を付けない部分。
	TokenPlain TokenKind = ""
	// TokenComment は、コメント。
	TokenComment TokenKind = "comment"
	// TokenString は、文字列と rune のリテラル。
	TokenString TokenKind = "string"
)

// Token は、1 行の中の、同じ種類が続く部分。
type Token struct {
	Text string
	Kind TokenKind
	// Definition は、Text が Analysis の Refs の名前のときの、その定義（MAP-11）。ほかの部分では nil にする。
	Definition *Definition
}

// Code は、1 つのファイルのコードと、そこに書いた関数と型（MAP-11、MAP-12）。
type Code struct {
	// Lines は、行ごとの Token。行の末尾の改行は含めない。
	Lines     [][]Token
	Functions []Function
	Types     []Type
	// Uses は、ファイルで宣言した名前を使っているファイルの数と、使われていない関数（HOT-08）。
	Uses []NameUse
}

// CodeOf は、a の path のファイルの中身が src のときの Code を返す。関数の数え方は FileSizesOf と同じ。
// 定義は、そのファイルを canOpen が開けるとするものだけを付ける。canOpen は、1 つのファイルに 1 回だけ呼ぶ。
func CodeOf(a *Analysis, path string, src []byte, canOpen func(file string) bool) Code {
	code := Code{Lines: codeLines(src, refsOf(a, path, canOpen)), Uses: NameUsesOf(a, path)}

	for _, fn := range a.Functions {
		if fn.File == path {
			code.Functions = append(code.Functions, fn)
		}
	}

	for _, t := range a.Types {
		if t.File == path {
			code.Types = append(code.Types, t)
		}
	}

	return code
}

type span struct {
	start, end int
	kind       TokenKind
	definition *Definition
}

// CodeLinesOf は、Go のコード src を行に分け、コメントと文字列に印を付ける。
// 改行で終わるファイルの、最後の改行の後ろは行に数えない。
func CodeLinesOf(src []byte) [][]Token {
	return codeLines(src, nil)
}

func codeLines(src []byte, refs map[token.Position]*Definition) [][]Token {
	spans := spansOf(src, refs)

	var lines [][]Token

	next := 0

	for start := 0; start < len(src); {
		end := bytes.IndexByte(src[start:], '\n')
		if end < 0 {
			end = len(src)
		} else {
			end += start
		}

		lines = append(lines, lineTokens(src, start, end, spans, &next))
		start = end + 1
	}

	return lines
}

// lineTokens は、src[start:end] の行を Token に分ける。next は、この行より前で終わっていない最初の span。
func lineTokens(src []byte, start, end int, spans []span, next *int) []Token {
	stop := end
	// 改行のない最後の行の \r は、改行の一部ではない
	if end < len(src) && stop > start && src[stop-1] == '\r' {
		stop--
	}

	tokens := []Token{}
	pos := start

	for ; *next < len(spans) && spans[*next].start < stop; *next++ {
		s := spans[*next]
		if s.start > pos {
			tokens = append(tokens, Token{Text: string(src[pos:s.start])})
			pos = s.start
		}

		if e := min(s.end, stop); e > pos {
			tokens = append(tokens, Token{Text: string(src[pos:e]), Kind: s.kind, Definition: s.definition})
			pos = e
		}

		// 次の行へ続くコメントと文字列は、次の行でも使う
		if s.end > end {
			break
		}
	}

	if pos < stop {
		tokens = append(tokens, Token{Text: string(src[pos:stop])})
	}

	return tokens
}

// spansOf は、src のコメントと文字列と、refs の場所にある定義の名前の場所を、前から順に返す。
// 解析の後に書き換えたファイルでは、refs の場所がずれるので、定義の名前と丸ごと同じ識別子だけを名前とみなす。
// 誤りの文にはコードの文字が入るので、受け取らずに読み進める。
func spansOf(src []byte, refs map[token.Position]*Definition) []span {
	fset := token.NewFileSet()
	file := fset.AddFile("", fset.Base(), len(src))

	var s scanner.Scanner
	s.Init(file, src, nil, scanner.ScanComments)

	var spans []span

	for {
		pos, tok, lit := s.Scan()
		if tok == token.EOF {
			return spans
		}

		var (
			kind TokenKind
			def  *Definition
		)

		switch tok {
		case token.COMMENT:
			kind = TokenComment
		case token.STRING, token.CHAR:
			kind = TokenString
		case token.IDENT:
			at := file.PositionFor(pos, false)

			def = refs[token.Position{Line: at.Line, Column: at.Column}]
			if def == nil || def.Name != lit {
				continue
			}

		default:
			continue
		}

		start := file.Offset(pos)
		spans = append(spans, span{start: start, end: literalEnd(src, start, lit), kind: kind, definition: def})
	}
}

// literalEnd は、start から始まるリテラルの終わりを返す。
// scanner は raw string と /* */ のコメントから \r を除くので、lit の長さでは終わりがずれる。
func literalEnd(src []byte, start int, lit string) int {
	var closing string

	switch {
	case src[start] == '`':
		closing = "`"
	case bytes.HasPrefix(src[start:], []byte("/*")):
		closing = "*/"
	case bytes.HasPrefix(src[start:], []byte("//")):
		if end := bytes.IndexByte(src[start:], '\n'); end >= 0 {
			return start + end
		}

		return len(src)

	default:
		return start + len(lit)
	}

	if end := bytes.Index(src[start+len(closing):], []byte(closing)); end >= 0 {
		return start + 2*len(closing) + end
	}

	return len(src)
}

// refsOf は、a の path の Refs の定義のうち、ファイルを開けるものを、行と列だけの場所で引けるようにする。
func refsOf(a *Analysis, path string, canOpen func(file string) bool) map[token.Position]*Definition {
	i := slices.IndexFunc(a.Refs, func(f FileRefs) bool { return f.File == path })
	if i < 0 {
		return nil
	}

	refs := make(map[token.Position]*Definition, len(a.Refs[i].Refs))
	opens := map[string]bool{}

	for _, ref := range a.Refs[i].Refs {
		if ref.Definition < 0 || ref.Definition >= len(a.Definitions) {
			continue
		}

		def := &a.Definitions[ref.Definition]

		ok, asked := opens[def.File]
		if !asked {
			ok = canOpen(def.File)
			opens[def.File] = ok
		}

		if ok {
			refs[token.Position{Line: ref.Line, Column: ref.Column}] = def
		}
	}

	return refs
}
