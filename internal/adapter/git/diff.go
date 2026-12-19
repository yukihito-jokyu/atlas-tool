package git

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

const (
	submoduleMode = "160000"
	// ふつうのファイルのモードは 100644 か 100755
	regularPrefix = "100"
)

var (
	errBadDiff    = errors.New("unexpected output of git diff-tree")
	patchHeader   = []byte("diff --git ")
	binaryHeader  = []byte("Binary files ")
	hunkHeader    = []byte("@@ -")
	statusLetters = map[byte]domain.ChangeStatus{
		'A': domain.ChangeAdded, 'D': domain.ChangeDeleted, 'M': domain.ChangeModified,
		'R': domain.ChangeRenamed, 'T': domain.ChangeType,
	}
)

// diffReader は、git diff-tree -z --raw --patch の出力を読む。
// 出力は、ファイルの一覧、NUL、一覧と同じ順に並んだファイルごとの差分からなる。
// パスは一覧から取る。差分の見出しのパスは、名前によって引用符が付き、どこで切れるかも決まらないからである。
type diffReader struct {
	*bufio.Reader
}

func readDiff(stdout io.Reader) ([]diffFile, error) {
	r := diffReader{bufio.NewReader(stdout)}

	files, err := r.files()
	if err != nil {
		return nil, err
	}

	for i := range files {
		if err := r.patch(&files[i]); err != nil {
			return nil, fmt.Errorf("%s: %w", files[i].Path, err)
		}
	}

	return files, nil
}

// files は、ファイルの一覧を、後に続く NUL まで読む。
func (r diffReader) files() ([]diffFile, error) {
	var files []diffFile

	for {
		record, err := r.field()
		// 何も変わっていなければ、何も出ない
		if errors.Is(err, io.EOF) && len(files) == 0 {
			return nil, nil
		}

		if err != nil || record == "" {
			return files, err
		}

		file, err := r.file(record)
		if err != nil {
			return nil, err
		}

		files = append(files, file)
	}
}

// file は、record の「:前のモード 後のモード 前の名前 後の名前 状態」と、続くパスを読む。名前を変えたときは、前のパスが先に付く。
func (r diffReader) file(record string) (diffFile, error) {
	fields := strings.Fields(strings.TrimPrefix(record, ":"))
	if len(fields) != 5 { //nolint:mnd // モードと名前が 2 つずつと、状態
		return diffFile{}, errBadDiff
	}

	status, ok := statusLetters[fields[4][0]]
	if !ok {
		return diffFile{}, errBadDiff
	}

	path, err := r.field()
	if err != nil {
		return diffFile{}, err
	}

	oldPath := ""
	if status == domain.ChangeRenamed {
		oldPath = path

		if path, err = r.field(); err != nil {
			return diffFile{}, err
		}
	}

	return diffFile{
		Path: path, OldPath: oldPath, Status: status,
		Submodule: fields[0] == submoduleMode || fields[1] == submoduleMode,
		oldMode:   fields[0], newMode: fields[1],
	}, nil
}

func (r diffReader) field() (string, error) {
	field, err := r.ReadString(0)
	if err != nil {
		return "", fmt.Errorf("read diff-tree: %w", err)
	}

	return strings.TrimSuffix(field, "\x00"), nil
}

// patch は、file の差分を読む。種類を変えたファイルの差分は、前のファイルの削除と、後のファイルの追加の 2 つに分かれる。
func (r diffReader) patch(file *diffFile) error {
	modes := []string{file.newMode}

	switch file.Status {
	case domain.ChangeDeleted:
		modes = []string{file.oldMode}
	case domain.ChangeType:
		modes = []string{file.oldMode, file.newMode}
	default:
	}

	for _, mode := range modes {
		if err := r.section(file, file.isGo() && strings.HasPrefix(mode, regularPrefix)); err != nil {
			return err
		}
	}

	if file.Binary {
		file.Added, file.Deleted, file.Lines = 0, 0, nil
	}

	return nil
}

func (r diffReader) section(file *diffFile, keepLines bool) error {
	header, err := r.line()
	if err != nil {
		return err
	}

	if !bytes.HasPrefix(header, patchHeader) {
		return errBadDiff
	}

	for r.inSection() {
		line, err := r.line()
		if err != nil {
			return err
		}

		switch {
		case bytes.HasPrefix(line, binaryHeader):
			file.Binary = true
		case bytes.HasPrefix(line, hunkHeader):
			if err := r.hunk(file, line, keepLines); err != nil {
				return err
			}
		}
	}

	return nil
}

func (r diffReader) inSection() bool {
	next, _ := r.Peek(len(patchHeader)) //nolint:errcheck // 読めなければ next が短いか空になり、次に読む所で同じ失敗になる

	return len(next) > 0 && !bytes.Equal(next, patchHeader)
}

// hunk は、見出しに書いた行の数だけ読む。中の行が見出しと同じ形でも、取り違えない。
func (r diffReader) hunk(file *diffFile, header []byte, keepLines bool) error {
	before, after, err := hunkRanges(header)
	if err != nil {
		return err
	}

	// 続けて変えた行。Start は、次に読む行
	change := domain.LineChange{Old: domain.LineRange{Start: before.Start}, New: domain.LineRange{Start: after.Start}}
	flush := func() {
		if keepLines && (change.Old.Count > 0 || change.New.Count > 0) {
			file.Lines = append(file.Lines, domain.LineChange{Old: gitRange(change.Old), New: gitRange(change.New)})
		}

		change.Old = domain.LineRange{Start: change.Old.Start + change.Old.Count}
		change.New = domain.LineRange{Start: change.New.Start + change.New.Count}
	}

	for before.Count > 0 || after.Count > 0 {
		line, err := r.line()
		if err != nil {
			return err
		}

		switch line[0] {
		case '-':
			before.Count--
			change.Old.Count++
			file.Deleted++

		case '+':
			after.Count--
			change.New.Count++
			file.Added++

		case ' ', '\n': // diff.suppressBlankEmpty が効いていると、空の行には空白が付かない
			flush()

			before.Count--
			after.Count--
			change.Old.Start++
			change.New.Start++

		case '\\': // 終わりに改行がないことの印
		default:
			return errBadDiff
		}
	}

	flush()

	return nil
}

// line は、次の行を読む。返すのは長くてもバッファの大きさまでで、残りは捨てる。次に読むまでしか使えない。
func (r diffReader) line() ([]byte, error) {
	line, err := r.ReadSlice('\n')
	if errors.Is(err, bufio.ErrBufferFull) {
		line = bytes.Clone(line)

		for errors.Is(err, bufio.ErrBufferFull) {
			_, err = r.ReadSlice('\n')
		}
	}

	if err != nil {
		return nil, fmt.Errorf("read diff-tree: %w", err)
	}

	return line, nil
}

// hunkRanges は、「@@ -前の行,数 +後の行,数 @@」の前と後を読む。
func hunkRanges(header []byte) (domain.LineRange, domain.LineRange, error) {
	fields := strings.Fields(string(header))
	if len(fields) < 3 { //nolint:mnd // @@、前、後
		return domain.LineRange{}, domain.LineRange{}, errBadDiff
	}

	before, beforeErr := hunkRange(strings.TrimPrefix(fields[1], "-"))
	after, afterErr := hunkRange(strings.TrimPrefix(fields[2], "+"))

	return before, after, errors.Join(beforeErr, afterErr)
}

// 数は、1 なら書かれない。返す Start は初めの行にする。git は、数が 0 のときだけ、その前の行を書く。
func hunkRange(text string) (domain.LineRange, error) {
	start, count, hasCount := strings.Cut(text, ",")
	if !hasCount {
		count = "1"
	}

	first, startErr := strconv.Atoi(start)
	lines, countErr := strconv.Atoi(count)

	if startErr != nil || countErr != nil {
		return domain.LineRange{}, errBadDiff
	}

	if lines == 0 {
		first++
	}

	return domain.LineRange{Start: first, Count: lines}, nil
}

// gitRange は、行がない範囲を、domain.LineRange の決まりで、その前の行を指すものにする。
func gitRange(r domain.LineRange) domain.LineRange {
	if r.Count == 0 {
		r.Start--
	}

	return r
}
