package domain

import (
	"reflect"
	"strings"
	"testing"
)

// SCH-01、SCH-03。行は、コードの欄と同じく 1 から数え、同じ行にいくつ当たっても 1 件にする
func TestCodeQueryFindsLines(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		texts []string
		src   string
		want  []CodeHit
	}{
		{
			"大文字と小文字を区別せず、字下げを除く",
			[]string{"calctotal("},
			"package a\n\n\to.Total = CalcTotal(o.Items)\nfunc CALCTOTAL() {}",
			[]CodeHit{{3, "o.Total = CalcTotal(o.Items)"}, {4, "func CALCTOTAL() {}"}},
		},
		{"同じ行の 2 つは 1 件にする", []string{"a"}, "a, a\nb\na\n", []CodeHit{{1, "a, a"}, {3, "a"}}},
		{"正規表現にしない", []string{".*"}, "abc\na.*b\n", []CodeHit{{2, "a.*b"}}},
		{"CRLF の行", []string{"b"}, "a\r\n\tb\r\n", []CodeHit{{2, "b"}}},
		{"行をまたがない", []string{"ab"}, "a\nb\n", nil},
		{"語の終わりで形の変わる Σ", []string{"ΣΊΣΥΦΟΣ"}, "// Σίσυφος\n", []CodeHit{{1, "// Σίσυφος"}}},
		{"全角は半角と分ける", []string{"ａｂ"}, "ab\nＡＢ\n", []CodeHit{{2, "ＡＢ"}}},
		{
			"どれかの書き方を含む行を、行の順に出す",
			[]string{"が", "か\u3099"},
			"が\nか\u3099とが\nか\nか\u3099\n",
			[]CodeHit{{1, "が"}, {2, "か\u3099とが"}, {4, "か\u3099"}},
		},
		// 名前の検索は、濁点まで 1 つの文字にそろえて比べるので、「か」で、濁点を別に持つ「が」は当たらない
		{
			"文字の途中で終わる所は当てない",
			[]string{"か", "e"},
			"か\u3099\ncafe\u0301\nか\u3099か\n",
			[]CodeHit{{3, "か\u3099か"}},
		},
		{"壊れた文字の後ろ", []string{"b"}, "\xff\xfe\nb\n", []CodeHit{{2, "b"}}},
		{"ない", []string{"x"}, "a\n", nil},
		{"空のファイル", []string{"x"}, "", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, count := NewCodeQuery(tt.texts).Lines([]byte(tt.src), 5)
			if !reflect.DeepEqual(got, tt.want) || count != len(tt.want) {
				t.Errorf("Lines() = %+v %d, want %+v %d", got, count, tt.want, len(tt.want))
			}
		})
	}
}

func TestCodeQueryCountsEveryLineAndReturnsTheFirst(t *testing.T) {
	t.Parallel()

	got, count := NewCodeQuery([]string{"a"}).Lines([]byte(strings.Repeat("b\na\n", 100)), 2)
	if want := []CodeHit{{2, "a"}, {4, "a"}}; !reflect.DeepEqual(got, want) || count != 100 {
		t.Errorf("Lines() = %+v %d, want %+v 100", got, count, want)
	}
}

// 長い行は、当たった所が見えるように切る
func TestCodeQueryCutsALongLine(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("あ", 100)

	tests := []struct{ name, src, want string }{
		{"初め", "\tx" + long, "x" + strings.Repeat("あ", 79) + "…"},
		{"途中", long + "x" + long, "…" + strings.Repeat("あ", 20) + "x" + strings.Repeat("あ", 59) + "…"},
		{"終わり", long + "x", "…" + strings.Repeat("あ", 79) + "x"},
		// 大文字にするとバイトの数が変わる文字でも、切る所はずれない
		{"長さの変わる文字", strings.Repeat("ɐ", 100) + "x", "…" + strings.Repeat("ɐ", 79) + "x"},
		{"ちょうど入る長さ", strings.Repeat("あ", 79) + "x", strings.Repeat("あ", 79) + "x"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, _ := NewCodeQuery([]string{"X"}).Lines([]byte(tt.src), 1)
			if want := []CodeHit{{1, tt.want}}; !reflect.DeepEqual(got, want) {
				t.Errorf("Lines() = %+v, want %+v", got, want)
			}
		})
	}
}
