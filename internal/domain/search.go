package domain

import (
	"bytes"
	"slices"
	"unicode/utf8"
)

const (
	// 候補の幅で、半角の文字だけなら 2 行に収まる長さ
	shownRunes = 80
	// 長い行で、当たった所の前に残す長さ
	runesBefore = 20
)

// CodeHit は、探した言葉を含む行（SCH-01）。
type CodeHit struct {
	// Line は、1 から数えた行。
	Line int
	// Text は、前後の空白を除いた行。長い行では、初めに当たった所の前後だけにし、切った側に … を付ける。
	Text string
}

// CodeQuery は、コードの行から探す言葉。
type CodeQuery struct {
	// texts は、大文字にした言葉。小文字にすると、Σ が語の終わりだけ別の形になって当たらない。
	texts [][]byte
}

// NewCodeQuery は、texts のどれかを含む行を、大文字と小文字を区別せずに探す CodeQuery を返す。texts は空にしない。
// 標準ライブラリは Unicode の正規化をしないので、濁点を別の文字で持つ書き方などは、呼ぶ側が texts に並べる。
func NewCodeQuery(texts []string) CodeQuery {
	var query CodeQuery
	for _, text := range texts {
		query.texts = append(query.texts, bytes.ToUpper([]byte(text)))
	}

	return query
}

// Lines は、src のうち言葉を含む行を、前から limit 行まで返す。2 つ目の値は、言葉を含むすべての行の数。
// 行の数え方は CodeLinesOf と同じ。
func (q CodeQuery) Lines(src []byte, limit int) ([]CodeHit, int) {
	var hits []CodeHit

	// 大文字にするとバイトの数が変わることがあるので、行の数で src の場所と合わせる
	folded := bytes.ToUpper(src)
	next := q.next(folded, 0, slices.Repeat([]int{-1}, len(q.texts)))
	count, line, counted, start := 0, 1, 0, 0

	for at := slices.Min(next); at < len(folded); at = slices.Min(next) {
		count++

		if len(hits) < limit {
			for range bytes.Count(folded[counted:at], []byte{'\n'}) {
				start = lineEnd(src, start) + 1
				line++
			}

			hits = append(hits, CodeHit{Line: line, Text: q.excerpt(src[start:lineEnd(src, start)])})
			counted = at
		}

		next = q.next(folded, lineEnd(folded, at), next)
	}

	return hits, count
}

// next は、言葉ごとに、folded の from から後ろで初めに当たる場所を返す。なければ len(folded) にする。
// 前に返した場所の found が from から後ろにあれば、探し直さずに使う。
func (q CodeQuery) next(folded []byte, from int, found []int) []int {
	places := slices.Clone(found)

	for i, text := range q.texts {
		if places[i] < from {
			places[i] = indexFrom(folded, text, from)
		}
	}

	return places
}

// excerpt は、言葉を含む line を、CodeHit の Text にする。
func (q CodeQuery) excerpt(line []byte) string {
	line = bytes.TrimSpace(line)

	total := utf8.RuneCount(line)
	if total <= shownRunes {
		return string(line)
	}

	folded := bytes.ToUpper(line)
	at := len(folded)

	for _, text := range q.texts {
		at = min(at, indexFrom(folded, text, 0))
	}

	at = utf8.RuneCount(folded[:at])
	first := max(0, min(at-runesBefore, total-shownRunes))
	line = line[runeOffset(line, first):]
	text := string(line[:runeOffset(line, shownRunes)])

	if first > 0 {
		text = "…" + text
	}

	if first+shownRunes < total {
		text += "…"
	}

	return text
}

// indexFrom は、text が folded の from から後ろで初めに現れる場所を返す。なければ len(folded) を返す。
// 「か」の後ろに濁点の文字が続く所のように、1 つの文字の途中で終わる所は除く。
func indexFrom(folded, text []byte, from int) int {
	for {
		i := bytes.Index(folded[from:], text)
		if i < 0 {
			return len(folded)
		}

		from += i
		if r, _ := utf8.DecodeRune(folded[from+len(text):]); !joinsPrevious(r) {
			return from
		}

		from++
	}
}

// joinsPrevious は、r が、正規化すると前の文字と 1 つになる、アクセント、濁点、ハングルの部品かを返す。
func joinsPrevious(r rune) bool {
	return r >= 0x0300 && r <= 0x036F || r == 0x3099 || r == 0x309A || r >= 0x1160 && r <= 0x11FF
}

func lineEnd(src []byte, start int) int {
	if i := bytes.IndexByte(src[start:], '\n'); i >= 0 {
		return start + i
	}

	return len(src)
}

func runeOffset(line []byte, n int) int {
	offset := 0

	for range n {
		_, size := utf8.DecodeRune(line[offset:])
		offset += size
	}

	return offset
}
