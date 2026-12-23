package usecase

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// MAP-11、MAP-12
func TestCodeReadsAnAnalyzedFile(t *testing.T) {
	t.Parallel()

	saved, _ := codeSaved(t, time.Now().Add(time.Hour))

	got, err := newProjects(saved, home).Code(t.Context(), "shop-api", "order/order.go")
	if err != nil {
		t.Fatal(err)
	}

	if len(got.Lines) != 4 || got.Lines[2][0].Kind != domain.TokenComment {
		t.Errorf("lines = %+v, want 4 lines with a comment on line 3", got.Lines)
	}

	if len(got.Functions) != 1 || len(got.Types) != 0 || got.Changed {
		t.Errorf("Code() = %+v, want 1 function, no type, not changed", got)
	}

	// MAP-11。保存した Refs の名前に、定義を付ける
	def := &domain.Definition{Name: "A", File: "order/order.go", Line: 4, Function: "m/order.A"}
	if want := (domain.Token{Text: "A", Definition: def}); len(got.Lines[3]) != 3 ||
		!reflect.DeepEqual(got.Lines[3][1], want) {
		t.Errorf("line 4 = %+v, want A with its definition", got.Lines[3])
	}
}

// 解析の後に書き換えたファイルは、行がずれうるので、そう知らせる
func TestCodeTellsTheFileChangedAfterTheAnalysis(t *testing.T) {
	t.Parallel()

	saved, _ := codeSaved(t, time.Now().Add(-time.Hour))

	got, err := newProjects(saved, home).Code(t.Context(), "shop-api", "order/order.go")
	if err != nil {
		t.Fatal(err)
	}

	if !got.Changed {
		t.Error("Changed = false, want true")
	}
}

// 解析の結果にないパスは、読まずに断る。.. と絶対パスは、解析の結果に入らないので、ここで断られる
func TestCodeRefusesAFileOutsideTheAnalysis(t *testing.T) {
	t.Parallel()

	saved, dir := codeSaved(t, time.Now())
	paths := []string{"order/../order/order.go", "../secret.go", filepath.Join(dir, "order", "order.go"), "order", ""}

	for _, path := range paths {
		if _, err := newProjects(saved, home).Code(t.Context(), "shop-api", path); !errors.Is(err, ErrCodeNotAnalyzed) {
			t.Errorf("Code(%q) error = %v, want %v", path, err, ErrCodeNotAnalyzed)
		}
	}
}

// 解析の結果にあっても、リポジトリの外を指すリンクはたどらない。消えたファイルも読めないとする
func TestCodeDoesNotFollowALinkOutOfTheRepository(t *testing.T) {
	t.Parallel()

	saved, _ := codeSaved(t, time.Now())

	for _, path := range []string{"link.go", "gone.go"} {
		_, err := newProjects(saved, home).Code(t.Context(), "shop-api", path)
		if !errors.Is(err, ErrCodeUnreadable) {
			t.Errorf("Code(%q) error = %v, want %v", path, err, ErrCodeUnreadable)
		}

		if err != nil && strings.Contains(err.Error(), "package") {
			t.Errorf("Code(%q) error = %v, must not contain the code", path, err)
		}
	}
}

// 定義のファイルをコードの API で開けないときは、名前に定義を付けない（MAP-11）
func TestCodeLeavesOutDefinitionsItCannotOpen(t *testing.T) {
	t.Parallel()

	saved, dir := codeSaved(t, time.Now())
	writeFile(t, filepath.Join(dir, "use.go"), "A B C D\n")
	writeFile(t, filepath.Join(dir, "large.go"), strings.Repeat("/", maxCodeSize+1))

	a := saved.analyses["shop-api"]
	a.Files = append(a.Files, domain.File{Path: "use.go"}, domain.File{Path: "large.go"})
	a.Definitions = []domain.Definition{
		{Name: "A", File: "order/order.go"},
		{Name: "B", File: "link.go"},
		{Name: "C", File: "gone.go"},
		{Name: "D", File: "large.go"},
	}
	a.Refs = []domain.FileRefs{{File: "use.go", Refs: []domain.Ref{
		{Line: 1, Column: 1, Definition: 0},
		{Line: 1, Column: 3, Definition: 1},
		{Line: 1, Column: 5, Definition: 2},
		{Line: 1, Column: 7, Definition: 3},
	}}}

	got, err := newProjects(saved, home).Code(t.Context(), "shop-api", "use.go")
	if err != nil {
		t.Fatal(err)
	}

	want := [][]domain.Token{{{Text: "A", Definition: &a.Definitions[0]}, {Text: " B C D"}}}
	if !reflect.DeepEqual(got.Lines, want) {
		t.Errorf("lines = %+v, want %+v", got.Lines, want)
	}
}

func TestCodeRefusesALargeFile(t *testing.T) {
	t.Parallel()

	saved, dir := codeSaved(t, time.Now())
	writeFile(t, filepath.Join(dir, "order", "order.go"), strings.Repeat("/", maxCodeSize+1))

	_, err := newProjects(saved, home).Code(t.Context(), "shop-api", "order/order.go")
	if !errors.Is(err, ErrCodeTooLarge) {
		t.Errorf("Code() error = %v, want %v", err, ErrCodeTooLarge)
	}
}

func TestCodeOfAnUnknownOrUnanalyzedProject(t *testing.T) {
	t.Parallel()

	saved, _ := codeSaved(t, time.Now())

	_, err := newProjects(saved, home).Code(t.Context(), "nope", "order/order.go")
	if !errors.Is(err, ErrProjectNotFound) {
		t.Errorf("Code(nope) error = %v, want %v", err, ErrProjectNotFound)
	}

	_, err = newProjects(saved, home).Code(t.Context(), "new-api", "order/order.go")
	if !errors.Is(err, ErrNotAnalyzed) {
		t.Errorf("Code(new-api) error = %v, want %v", err, ErrNotAnalyzed)
	}
}

// codeSaved は、dir の下の order/order.go と link.go を解析したプロジェクト。link.go は dir の外を指すリンクにする。
func codeSaved(t *testing.T, finished time.Time) (*savedProjects, string) {
	t.Helper()

	outside := t.TempDir()
	writeFile(t, filepath.Join(outside, "secret.go"), "package secret\n")

	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "order", "order.go"), "package order\n\n// A は注文。\nfunc A() {}\n")

	if err := os.Symlink(filepath.Join(outside, "secret.go"), filepath.Join(dir, "link.go")); err != nil {
		t.Fatal(err)
	}

	return &savedProjects{
		projects: []domain.Project{{ID: "shop-api", Dir: dir}, {ID: "new-api", Dir: dir}},
		analyses: map[string]*domain.Analysis{
			"shop-api": {
				Finished: finished,
				Files:    []domain.File{{Path: "order/order.go"}, {Path: "link.go"}, {Path: "gone.go"}},
				Functions: []domain.Function{
					{FullName: "m/order.A", File: "order/order.go", StartLine: 4, EndLine: 4},
				},
				Types: []domain.Type{{Name: "T", File: "link.go", Line: 1}},
				Refs: []domain.FileRefs{
					{File: "order/order.go", Refs: []domain.Ref{{Line: 4, Column: 6, Definition: 0}}},
				},
				Definitions: []domain.Definition{{Name: "A", File: "order/order.go", Line: 4, Function: "m/order.A"}},
			},
		},
	}, dir
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}
