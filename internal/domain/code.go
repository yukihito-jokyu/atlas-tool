package domain

import (
	"bytes"
	"go/scanner"
	"go/token"
	"slices"
	"unicode"
	"unicode/utf8"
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
}

// CodeOf は、a の path のファイルの中身が src のときの Code を返す。関数の数え方は FileSizesOf と同じ。
func CodeOf(a *Analysis, path string, src []byte) Code {
	code := Code{Lines: codeLines(src, refSpans(a, path, src))}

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

func codeLines(src []byte, refs []span) [][]Token {
	spans := withRefs(spansOf(src), refs)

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
	if stop > start && src[stop-1] == '\r' {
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

// spansOf は、src のコメントと文字列の場所を、前から順に返す。
// 誤りの文にはコードの文字が入るので、受け取らずに読み進める。
func spansOf(src []byte) []span {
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

		var kind TokenKind

		switch tok {
		case token.COMMENT:
			kind = TokenComment
		case token.STRING, token.CHAR:
			kind = TokenString
		default:
			continue
		}

		start := file.Offset(pos)
		spans = append(spans, span{start: start, end: literalEnd(src, start, lit), kind: kind})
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

// refSpans は、a の path の Refs のうち、src のその場所に定義の名前があるものの場所を、前から順に返す。
// 解析の後に書き換えたファイルでは、場所がずれて、別の名前やコメントの中を指すことがあるからである。
func refSpans(a *Analysis, path string, src []byte) []span {
	i := slices.IndexFunc(a.Refs, func(f FileRefs) bool { return f.File == path })
	if i < 0 {
		return nil
	}

	// ends は、行ごとの、改行を除いた終わり
	starts, ends := []int{0}, []int{}

	for i, b := range src {
		if b == '\n' {
			ends = append(ends, i)
			starts = append(starts, i+1)
		}
	}

	ends = append(ends, len(src))

	var spans []span

	for _, ref := range a.Refs[i].Refs {
		if ref.Line < 1 || ref.Line > len(starts) || ref.Column < 1 ||
			ref.Definition < 0 || ref.Definition >= len(a.Definitions) {
			continue
		}

		def := &a.Definitions[ref.Definition]
		start := starts[ref.Line-1] + ref.Column - 1

		if end := start + len(def.Name); isNameAt(src[:ends[ref.Line-1]], start, def.Name) {
			spans = append(spans, span{start: start, end: end, definition: def})
		}
	}

	return spans
}

// isNameAt は、line の start から、ほかの名前の一部でない name があるかを返す。
func isNameAt(line []byte, start int, name string) bool {
	end := start + len(name)

	return start < len(line) && end <= len(line) && string(line[start:end]) == name &&
		(start == 0 || !isNameByte(line[start-1])) && (end == len(line) || !isNameByte(line[end]))
}

// isNameByte は、b が名前の一部になりうるかを返す。0x80 からは、文字か数字の UTF-8 の一部とみなす。
func isNameByte(b byte) bool {
	return b == '_' || b >= utf8.RuneSelf || unicode.IsLetter(rune(b)) || unicode.IsDigit(rune(b))
}

// withRefs は、コメントと文字列の spans に refs を前から順に混ぜる。コメントと文字列の中にある refs は除く。
func withRefs(spans, refs []span) []span {
	if len(refs) == 0 {
		return spans
	}

	merged := make([]span, 0, len(spans)+len(refs))
	end := 0

	for len(spans) > 0 || len(refs) > 0 {
		var s span

		if len(refs) == 0 || (len(spans) > 0 && spans[0].start <= refs[0].start) {
			s, spans = spans[0], spans[1:]
		} else {
			s, refs = refs[0], refs[1:]
			if s.start < end {
				continue
			}
		}

		merged = append(merged, s)
		end = s.end
	}

	return merged
}
