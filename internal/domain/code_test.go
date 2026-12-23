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
		t.Errorf("CodeLinesOf() =\n%+v\nwant\n%+v", got, want)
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
		t.Errorf("CodeLinesOf() =\n%+v\nwant\n%+v", got, want)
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
			t.Errorf("CodeLinesOf(%q) = %+v, want %+v", src, got, want)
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
		t.Errorf("line 11 = %+v, want %+v", lines[10], want)
	}

	want := []Token{
		{Text: "\t\treturn nil, fmt.Errorf("}, {Text: `"validate: %w"`, Kind: TokenString}, {Text: ", err)"},
	}
	if !reflect.DeepEqual(lines[19], want) {
		t.Errorf("line 20 = %+v, want %+v", lines[19], want)
	}
}

func TestCodeOf(t *testing.T) {
	t.Parallel()

	a := &Analysis{
		Functions: []Function{
			{FullName: "m/a.A", Name: "A", File: "a/a.go", StartLine: 3, EndLine: 5},
			{FullName: "m/b.B", Name: "B", File: "b/b.go", StartLine: 1, EndLine: 2},
			{FullName: "m/a.C", Name: "C", File: "a/a.go", StartLine: 7, EndLine: 9},
		},
		Types: []Type{{Name: "T", File: "a/a.go", Line: 1}, {Name: "U", File: "b/b.go", Line: 4}},
		NameUses: []NameUse{
			{File: "a/a.go", Name: "A", Line: 3, Unused: true},
			{File: "b/b.go", Name: "B", Line: 1, Unused: true},
		},
	}

	got := CodeOf(a, "a/a.go", []byte("package a\n"), openAll)

	want := Code{
		Lines: [][]Token{{{Text: "package a"}}},
		Functions: []Function{
			{FullName: "m/a.A", Name: "A", File: "a/a.go", StartLine: 3, EndLine: 5},
			{FullName: "m/a.C", Name: "C", File: "a/a.go", StartLine: 7, EndLine: 9},
		},
		Types: []Type{{Name: "T", File: "a/a.go", Line: 1}},
		// 印は、解析のときに数えた NameUses のうち、そのファイルの分（HOT-08）
		Uses: []NameUse{{File: "a/a.go", Name: "A", Line: 3, Unused: true}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("CodeOf() = %+v, want %+v", got, want)
	}
}

// MAP-11。定義を指す名前を、字句に分けて返す。解析の後に書き換えて、その場所に定義の名前がなくなったものは出さない。
func TestCodeOfRefs(t *testing.T) {
	t.Parallel()

	src := "package a\n" +
		"\n" +
		"// 注文 B\n" +
		"var x = \"B\" + b.B(T{}) // B\n" +
		"/* 注 */ var y T\n"

	a := &Analysis{
		Refs: []FileRefs{
			{File: "b/b.go", Refs: []Ref{{Line: 4, Column: 17, Definition: 0}}},
			{File: "a/a.go", Refs: []Ref{
				{Line: 3, Column: 11, Definition: 0},
				{Line: 4, Column: 1, Definition: 2},
				{Line: 4, Column: 10, Definition: 0},
				{Line: 4, Column: 15, Definition: 0},
				{Line: 4, Column: 17, Definition: 0},
				{Line: 4, Column: 19, Definition: 1},
				{Line: 5, Column: 17, Definition: 1},
				{Line: 5, Column: 30, Definition: 1},
				{Line: 9, Column: 1, Definition: 1},
			}},
		},
		Definitions: []Definition{
			{Name: "B", File: "b/b.go", Line: 1, Function: "m/b.B"},
			{Name: "T", File: "a/a.go", Line: 1},
			{Name: "va", File: "a/a.go", Line: 2},
		},
	}

	got := CodeOf(a, "a/a.go", []byte(src), openAll).Lines

	b, typ := &a.Definitions[0], &a.Definitions[1]

	want := [][]Token{
		{{Text: "package a"}},
		{},
		{{Text: "// 注文 B", Kind: TokenComment}},
		{
			{Text: "var x = "},
			{Text: `"B"`, Kind: TokenString},
			{Text: " + b."},
			{Text: "B", Definition: b},
			{Text: "("},
			{Text: "T", Definition: typ},
			{Text: "{}) "},
			{Text: "// B", Kind: TokenComment},
		},
		{{Text: "/* 注 */", Kind: TokenComment}, {Text: " var y "}, {Text: "T", Definition: typ}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("CodeOf().Lines =\n%+v\nwant\n%+v", got, want)
	}
}

// 解析の後に書き換えて、定義の名前が、数値やほかの名前の一部か、別の行の名前になった場所には、定義を付けない。
func TestCodeOfRefsInsideOtherTokens(t *testing.T) {
	t.Parallel()

	for _, src := range []string{"100.e3\n", "0x1.e3\n", "1234e3\n", "1 + e3x\n", "x + ae3\n", "1 +\ne3\n"} {
		a := &Analysis{
			Refs:        []FileRefs{{File: "a/a.go", Refs: []Ref{{Line: 1, Column: 5, Definition: 0}}}},
			Definitions: []Definition{{Name: "e3", File: "a/a.go", Line: 1, Function: "m/a.e3"}},
		}

		for _, line := range CodeOf(a, "a/a.go", []byte(src), openAll).Lines {
			for _, token := range line {
				if token.Definition != nil {
					t.Errorf("CodeOf(%q) puts a definition on %q", src, token.Text)
				}
			}
		}
	}
}

func openAll(string) bool { return true }
