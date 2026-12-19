package domain

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestCodeLinesOf(t *testing.T) {
	t.Parallel()

	src := "package a\n" +
		"\n" +
		"// 注文を受ける。\n" +
		"var s = \"a\\\"b\" + `x` // 後ろ\n" +
		"var r = 'x'\n" +
		"/* 1\n" +
		"2 */ var y = `p\n" +
		"q`\n"

	want := [][]Token{
		{{Text: "package a"}},
		{},
		{{Text: "// 注文を受ける。", Kind: TokenComment}},
		{
			{Text: "var s = "},
			{Text: `"a\"b"`, Kind: TokenString},
			{Text: " + "},
			{Text: "`x`", Kind: TokenString},
			{Text: " "},
			{Text: "// 後ろ", Kind: TokenComment},
		},
		{{Text: "var r = "}, {Text: "'x'", Kind: TokenString}},
		{{Text: "/* 1", Kind: TokenComment}},
		{{Text: "2 */", Kind: TokenComment}, {Text: " var y = "}, {Text: "`p", Kind: TokenString}},
		{{Text: "q`", Kind: TokenString}},
	}
	if got := CodeLinesOf([]byte(src)); !reflect.DeepEqual(got, want) {
		t.Errorf("CodeLinesOf() =\n%q\nwant\n%q", got, want)
	}
}

// 改行が \r\n でも、行の末尾の \r は出さず、\r を除いて短くなる raw string とコメントも、ずれずに分ける。
func TestCodeLinesOfCRLF(t *testing.T) {
	t.Parallel()

	src := "var y = `a\r\nb` // c\r\n/* d\r\ne */ x\r\n"

	want := [][]Token{
		{{Text: "var y = "}, {Text: "`a", Kind: TokenString}},
		{{Text: "b`", Kind: TokenString}, {Text: " "}, {Text: "// c", Kind: TokenComment}},
		{{Text: "/* d", Kind: TokenComment}},
		{{Text: "e */", Kind: TokenComment}, {Text: " x"}},
	}
	if got := CodeLinesOf([]byte(src)); !reflect.DeepEqual(got, want) {
		t.Errorf("CodeLinesOf() =\n%q\nwant\n%q", got, want)
	}
}

// 閉じていない文字列とコメントは、ファイルの終わりまでとする。改行で終わらないファイルの最後の行も出す。
func TestCodeLinesOfUnterminated(t *testing.T) {
	t.Parallel()

	tests := map[string][][]Token{
		"":           nil,
		"x":          {{{Text: "x"}}},
		"x\n\n":      {{{Text: "x"}}, {}},
		"a /* b\nc":  {{{Text: "a "}, {Text: "/* b", Kind: TokenComment}}, {{Text: "c", Kind: TokenComment}}},
		"a `b\nc":    {{{Text: "a "}, {Text: "`b", Kind: TokenString}}, {{Text: "c", Kind: TokenString}}},
		"a \"b\nc\n": {{{Text: "a "}, {Text: `"b`, Kind: TokenString}}, {{Text: "c"}}},
	}
	for src, want := range tests {
		if got := CodeLinesOf([]byte(src)); !reflect.DeepEqual(got, want) {
			t.Errorf("CodeLinesOf(%q) = %q, want %q", src, got, want)
		}
	}
}

// 画面案の service.go は 31 行で、11 行目がコメント、20 行目に文字列がある。
func TestCodeLinesOfSample(t *testing.T) {
	t.Parallel()

	src, err := os.ReadFile(filepath.Join("..", "..", "testdata", "sample", "internal", "order", "service.go"))
	if err != nil {
		t.Fatal(err)
	}

	lines := CodeLinesOf(src)
	if len(lines) != 31 {
		t.Fatalf("lines = %d, want 31", len(lines))
	}

	if want := []Token{{Text: "// Service は注文の受付をまとめる。", Kind: TokenComment}}; !reflect.DeepEqual(lines[10], want) {
		t.Errorf("line 11 = %q, want %q", lines[10], want)
	}

	want := []Token{
		{Text: "\t\treturn nil, fmt.Errorf("}, {Text: `"validate: %w"`, Kind: TokenString}, {Text: ", err)"},
	}
	if !reflect.DeepEqual(lines[19], want) {
		t.Errorf("line 20 = %q, want %q", lines[19], want)
	}
}

func TestCodeOf(t *testing.T) {
	t.Parallel()

	a := &Analysis{
		Functions: []Function{
			{FullName: "m/a.A", File: "a/a.go", StartLine: 3, EndLine: 5},
			{FullName: "m/b.B", File: "b/b.go", StartLine: 1, EndLine: 2},
			{FullName: "m/a.C", File: "a/a.go", StartLine: 7, EndLine: 9},
		},
		Types: []Type{{Name: "T", File: "a/a.go", Line: 1}, {Name: "U", File: "b/b.go", Line: 4}},
	}

	got := CodeOf(a, "a/a.go", []byte("package a\n"))

	want := Code{
		Lines: [][]Token{{{Text: "package a"}}},
		Functions: []Function{
			{FullName: "m/a.A", File: "a/a.go", StartLine: 3, EndLine: 5},
			{FullName: "m/a.C", File: "a/a.go", StartLine: 7, EndLine: 9},
		},
		Types: []Type{{Name: "T", File: "a/a.go", Line: 1}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("CodeOf() = %+v, want %+v", got, want)
	}
}
