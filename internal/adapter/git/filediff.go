package git

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

const (
	// 1 行に残すバイトの数。画面で読める長さより、ずっと長くする
	maxLineBytes = 4 << 10
	// 差分に残す行とバイトの数。20 万行のファイルをすべて書き換えた差分（40 万行）まで出せる
	maxDiffLines = 500_000
	maxDiffBytes = 32 << 20
	// 色を付けるコードの大きさ。コードの欄に出せる大きさと同じにする
	maxColorBytes = 4 << 20
)

// BranchDiff は、BranchChanges(base, head) のうち、ShownPath が path のファイルの差分を返す（DIF-04）。
// 変わったファイルになければ、ErrNotChanged を包んで返す。ほかに返すエラーと、何も変えないことは、BranchChanges と同じ。
func BranchDiff(ctx context.Context, dir, base, head, path string) (domain.FileDiff, error) {
	from, err := mergeBase(ctx, dir, base, head)
	if err != nil {
		return domain.FileDiff{}, gitError(ctx, "merge base", err)
	}

	return diffOfFile(ctx, dir, from, head, path)
}

// diffOfFile は、changesOf(from, to) のうち、ShownPath が path のファイルの差分を返す。
func diffOfFile(ctx context.Context, dir, from, to, path string) (domain.FileDiff, error) {
	// 1 つのファイルだけを git に渡すと、名前の変更がほかのファイルと比べられず、一覧と違う差分になることがある
	files, err := changedFiles(ctx, dir, from, to, path)
	if err != nil {
		return domain.FileDiff{}, err
	}

	i := slices.IndexFunc(files, func(file diffFile) bool { return file.text != nil })
	if i < 0 {
		return domain.FileDiff{}, fmt.Errorf("diff of %s: %w", path, domain.ErrNotChanged)
	}

	file := files[i]
	diff := domain.FileDiff{
		File:   file.ChangedFile,
		Before: kindOf(file.oldMode), After: kindOf(file.newMode),
		Hunks: file.text.hunks, Omitted: file.text.omitted,
	}

	if err := colorDiff(ctx, dir, file, &diff); err != nil {
		return domain.FileDiff{}, gitError(ctx, "diff of "+path, err)
	}

	return diff, nil
}

func kindOf(mode string) domain.FileKind {
	switch {
	case mode == submoduleMode:
		return domain.KindSubmodule
	case mode == linkMode:
		return domain.KindSymlink
	case mode == "100755":
		return domain.KindExecutable
	case strings.HasPrefix(mode, regularPrefix):
		return domain.KindFile
	}

	return ""
}

func colorDiff(ctx context.Context, dir string, file diffFile, diff *domain.FileDiff) error {
	if len(diff.Hunks) == 0 {
		return nil
	}

	oldPath := file.Path
	if file.OldPath != "" {
		oldPath = file.OldPath
	}

	before, beforeErr := goSource(ctx, dir, oldPath, file.oldMode, file.oldBlob)
	if beforeErr != nil {
		return beforeErr
	}

	after, afterErr := goSource(ctx, dir, file.Path, file.newMode, file.newBlob)
	if afterErr != nil {
		return afterErr
	}

	diff.Color(before, after)

	return nil
}

// goSource は、Go のふつうのファイルの中身を返す。ほかのものと、大きすぎるものでは、空を返す。
func goSource(ctx context.Context, dir, path, mode, blob string) ([]byte, error) {
	if !strings.HasSuffix(path, ".go") || !strings.HasPrefix(mode, regularPrefix) {
		return nil, nil
	}

	text, err := output(dir, readCommand(ctx, "cat-file", "-s", blob))
	if err != nil {
		return nil, fmt.Errorf("cat-file -s: %w", err)
	}

	size, err := strconv.Atoi(string(bytes.TrimSpace(text)))
	if err != nil {
		return nil, errBadObject
	}

	if size > maxColorBytes {
		return nil, nil
	}

	src, err := output(dir, readCommand(ctx, "cat-file", "blob", blob))
	if err != nil {
		return nil, fmt.Errorf("cat-file: %w", err)
	}

	return src, nil
}

// diffText は、1 つのファイルの差分の本文をためる。nil なら、何もためない。
type diffText struct {
	hunks       []domain.DiffHunk
	lines, size int
	// omitted は、上限を超えたので捨てた行の数。1 行でも捨てたら、後の行もすべて捨てる。
	omitted int
}

func (t *diffText) startHunk(before, after int) {
	if t != nil && !t.isFull() {
		t.hunks = append(t.hunks, domain.DiffHunk{Old: before, New: after})
	}
}

func (t *diffText) isFull() bool {
	return t.lines == maxDiffLines || t.size > maxDiffBytes
}

// add は、diff-tree の 1 行をためる。cut は、line に入っていないバイトの数。
func (t *diffText) add(line []byte, cut int) {
	if t == nil {
		return
	}

	isMark := line[0] == '\\'

	if t.omitted > 0 || (!isMark && t.isFull()) {
		if !isMark {
			t.omitted++
		}

		return
	}

	hunk := &t.hunks[len(t.hunks)-1]

	if isMark {
		markNoNewline(&hunk.Lines[len(hunk.Lines)-1])

		return
	}

	added := newDiffLine(line, cut)
	hunk.Lines = append(hunk.Lines, added)
	t.lines++
	t.size += len(line)
}

func newDiffLine(line []byte, cut int) domain.DiffLine {
	// diff.suppressBlankEmpty が効いていると、空の行には空白が付かない
	kind, text := domain.LineSame, bytes.TrimPrefix(line, []byte(" "))

	switch line[0] {
	case '+':
		kind, text = domain.LineAdded, line[1:]
	case '-':
		kind, text = domain.LineDeleted, line[1:]
	}

	text, hasCR := bytes.CutSuffix(bytes.TrimSuffix(text, []byte("\n")), []byte("\r"))

	if cut > 0 {
		whole := wholeRunes(text)
		cut += len(text) - len(whole)
		text = whole
	}

	found := domain.DiffLine{Kind: kind, Tokens: []domain.Token{}, Cut: cut, CR: hasCR}

	if len(text) > 0 {
		found.Tokens = append(found.Tokens, domain.Token{Text: string(text)})
	}

	return found
}

// markNoNewline は、line に、終わりに改行がない印を付ける。改行は git が付けたものなので、その前の \r は中身に戻す。
func markNoNewline(line *domain.DiffLine) {
	line.NoNewline = true

	if !line.CR {
		return
	}

	line.CR = false

	switch {
	case line.Cut > 0:
		line.Cut++
	case len(line.Tokens) == 0:
		line.Tokens = []domain.Token{{Text: "\r"}}
	default:
		line.Tokens[0].Text += "\r"
	}
}

// wholeRunes は、終わりの、途中で切れた文字を除く。UTF-8 でない文字は残す。
func wholeRunes(text []byte) []byte {
	for i := 1; i < utf8.UTFMax && i <= len(text); i++ {
		if start := text[len(text)-i:]; utf8.RuneStart(start[0]) {
			if !utf8.FullRune(start) {
				return text[:len(text)-i]
			}

			break
		}
	}

	return text
}
