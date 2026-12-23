package usecase

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// SCH-01。testdata/sample の行を別に数えたものと、件数も、並びも同じになる
func TestSearchCodeMatchesTheSourceLines(t *testing.T) {
	t.Parallel()

	dir := filepath.Join("..", "..", "testdata", "sample")
	files := sampleFiles(t, dir)

	for _, text := range []string{"CalcTotal", "ERR", "合計", "t", "(", "nothing here"} {
		var want []CodeHit

		for _, test := range []bool{false, true} {
			for _, file := range files {
				if file.IsTest() == test {
					want = append(want, linesWith(t, dir, file, text)...)
				}
			}
		}

		got := searchIn(t, dir, files, text)
		if got.Count != len(want) || !reflect.DeepEqual(got.Hits, want[:min(5, len(want))]) || got.Unread != 0 {
			t.Errorf("SearchCode(%q) = %+v, want %d lines from %+v", text, got, len(want), want)
		}
	}
}

// 並行して読んでも、いつもテストを後ろにして、ファイルと行の順にする
func TestSearchCodeOrdersHits(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	var files []domain.File

	for i := 99; i >= 0; i-- {
		for _, suffix := range []string{"", "_test"} {
			path := fmt.Sprintf("p%02d/a%s.go", i, suffix)
			writeFile(t, filepath.Join(dir, path), strings.Repeat("\n", i)+"x\nxy\n")

			files = append(files, domain.File{Path: path})
		}
	}

	want := CodeSearch{Count: 400}
	for i, line := range []int{1, 2, 2, 3, 3} {
		want.Hits = append(
			want.Hits,
			CodeHit{File: fmt.Sprintf("p%02d/a.go", i/2), Line: line, Text: []string{"x", "xy"}[i%2]},
		)
	}

	for range 20 {
		if got := searchIn(t, dir, files, "X"); !reflect.DeepEqual(got, want) {
			t.Fatalf("SearchCode() = %+v, want %+v", got, want)
		}
	}
}

// コードの欄と同じ決まりで読み、読めないファイルは数えて知らせる
func TestSearchCodeCountsFilesItCannotRead(t *testing.T) {
	t.Parallel()

	saved, dir := codeSaved(t, time.Now())
	writeFile(t, filepath.Join(dir, "large.go"), strings.Repeat("/", maxCodeSize+1))
	writeFile(t, filepath.Join(dir, "new.go"), "package new\n")

	a := saved.analyses["shop-api"]
	a.Files = append(a.Files, domain.File{Path: "large.go"})

	got, err := newProjects(saved, home).SearchCode(t.Context(), "shop-api", []string{"package"})
	// link.go は外を指し、gone.go は消えている。new.go は解析の結果にない
	want := CodeSearch{Hits: []CodeHit{{File: "order/order.go", Line: 1, Text: "package order"}}, Count: 1, Unread: 3}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("SearchCode() = %+v %v, want %+v", got, err, want)
	}

	if err = os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}

	got, err = newProjects(saved, home).SearchCode(t.Context(), "shop-api", []string{"package"})
	if want = (CodeSearch{Unread: 4}); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("SearchCode() without the folder = %+v %v, want %+v", got, err, want)
	}
}

func TestSearchCodeStopsWhenCanceled(t *testing.T) {
	t.Parallel()

	saved, dir := codeSaved(t, time.Now())
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := newProjects(saved, home).SearchCode(ctx, "shop-api", []string{"a"})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("SearchCode() error = %v, want %v", err, context.Canceled)
	}

	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()

	// 残りのファイルを読まない
	files := []domain.File{{Path: "order/order.go"}}
	if got := searchFiles(ctx, codeSource{root: root}, files, domain.NewCodeQuery([]string{"a"})); got[0].count != 0 {
		t.Errorf("searchFiles() = %+v, want nothing", got)
	}
}

func TestSearchCodeWithoutAReadableAnalysis(t *testing.T) {
	t.Parallel()

	for id, want := range map[string]error{"nope": ErrProjectNotFound, "new-api": ErrNotAnalyzed} {
		_, err := newProjects(packagesSaved(), home).SearchCode(t.Context(), id, []string{"secret words"})
		if !errors.Is(err, want) || strings.Contains(err.Error(), "secret words") {
			t.Errorf("SearchCode(%q) error = %v, want %v without the words", id, err, want)
		}
	}
}

func searchIn(t *testing.T, dir string, files []domain.File, text string) CodeSearch {
	t.Helper()

	saved := &savedProjects{
		projects: []domain.Project{{ID: "shop-api", Dir: dir}},
		analyses: map[string]*domain.Analysis{"shop-api": {Files: files}},
	}

	found, err := newProjects(saved, home).SearchCode(t.Context(), "shop-api", []string{text})
	if err != nil {
		t.Fatal(err)
	}

	return found
}

func sampleFiles(t *testing.T, dir string) []domain.File {
	t.Helper()

	var files []domain.File

	err := filepath.WalkDir(dir, func(path string, _ os.DirEntry, err error) error {
		if filepath.Ext(path) == ".go" {
			name := strings.TrimPrefix(filepath.ToSlash(path), filepath.ToSlash(dir)+"/")
			files = append(files, domain.File{Path: name})
		}

		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	// フォルダをまたぐと、歩く順はパスの順と違う
	slices.SortFunc(files, func(a, b domain.File) int { return strings.Compare(a.Path, b.Path) })

	return files
}

func linesWith(t *testing.T, dir string, file domain.File, text string) []CodeHit {
	t.Helper()

	src, err := os.ReadFile(filepath.Join(dir, file.Path))
	if err != nil {
		t.Fatal(err)
	}

	pattern := regexp.MustCompile("(?i)" + regexp.QuoteMeta(text))

	var hits []CodeHit

	for i, line := range strings.Split(string(src), "\n") {
		if pattern.MatchString(line) {
			hits = append(
				hits,
				CodeHit{File: file.Path, Line: i + 1, Text: strings.TrimSpace(line), Test: file.IsTest()},
			)
		}
	}

	return hits
}
