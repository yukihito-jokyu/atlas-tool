package usecase

import (
	"errors"
	"reflect"
	"slices"
	"strconv"
	"sync"
	"testing"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// 入口も、使われるファイルもないので、テスト以外のファイルをパスの順に並べる
func TestTourOfTheSavedAnalysis(t *testing.T) {
	t.Parallel()

	got, err := newProjects(packagesSaved(), home).Tour("shop-api")
	if err != nil {
		t.Fatal(err)
	}

	unused := "ほかのファイルからは使われていません"
	want := []domain.TourFile{
		{Path: "api/api.go", Reason: unused},
		{Path: "model/model.go", Reason: unused},
		{Path: "order/order.go", Reason: unused},
	}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("Tour() = %v, want %v", got, want)
	}
}

func TestTourWithoutAProjectOrAnalysis(t *testing.T) {
	t.Parallel()

	for id, want := range map[string]error{"nope": ErrProjectNotFound, "old-api": ErrNotAnalyzed} {
		if _, err := newProjects(packagesSaved(), home).Tour(id); !errors.Is(err, want) {
			t.Errorf("Tour(%q) error = %v, want %v", id, err, want)
		}
	}
}

// TUR-04、TUR-06。読んだファイルは、読んだ順に残り、何度送っても 1 つにする
func TestReadFilesAreKeptInOrder(t *testing.T) {
	t.Parallel()

	saved := &savedProjects{projects: []domain.Project{{ID: "p1", Dir: "/src/app"}}}
	u := newProjects(saved, "")

	for _, path := range []string{"b.go", "a.go", "b.go"} {
		if err := u.MarkRead("p1", path); err != nil {
			t.Fatal(err)
		}
	}

	if got, err := u.ReadFiles("p1"); err != nil || !slices.Equal(got, []string{"b.go", "a.go"}) {
		t.Errorf("ReadFiles() = %v, %v, want [b.go a.go]", got, err)
	}
}

// 外した後に記録を書き戻すと、同じフォルダを追加し直したときに、前の印が出る
func TestReadFilesOfAProjectNotRegisteredAreNotFound(t *testing.T) {
	t.Parallel()

	saved := &savedProjects{projects: []domain.Project{{ID: "p1", Dir: "/src/app"}}}
	u := newProjects(saved, "")

	if err := u.MarkRead("p2", "a.go"); !errors.Is(err, ErrProjectNotFound) {
		t.Errorf("MarkRead() error = %v, want %v", err, ErrProjectNotFound)
	}

	if _, err := u.ReadFiles("p2"); !errors.Is(err, ErrProjectNotFound) {
		t.Errorf("ReadFiles() error = %v, want %v", err, ErrProjectNotFound)
	}

	if saved.read != nil {
		t.Errorf("saved read files %v, want none", saved.read)
	}
}

// PRJ-12、6.2。一覧から外すと、そのプロジェクトの読んだ記録だけを消す
func TestRemoveDeletesTheReadFiles(t *testing.T) {
	t.Parallel()

	saved := &savedProjects{projects: []domain.Project{{ID: "p1", Dir: "/src/app"}, {ID: "p2", Dir: "/src/b"}}}
	u := newProjects(saved, "")

	for _, id := range []string{"p1", "p2"} {
		if err := u.MarkRead(id, "a.go"); err != nil {
			t.Fatal(err)
		}
	}

	if err := u.Remove("p1"); err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(saved.unread, []string{"p1"}) || len(saved.read["p2"]) != 1 {
		t.Errorf("removed read files of %v, kept %v, want only p1 removed", saved.unread, saved.read)
	}
}

// 続けて送った読んだファイルは、どれも残る
func TestReadFilesSentTogetherAreAllKept(t *testing.T) {
	t.Parallel()

	saved := &savedProjects{projects: []domain.Project{{ID: "p1", Dir: "/src/app"}}}
	u := newProjects(saved, "")

	const sent = 20

	var wg sync.WaitGroup
	for i := range sent {
		wg.Go(func() {
			if err := u.MarkRead("p1", strconv.Itoa(i)+".go"); err != nil {
				t.Error(err)
			}
		})
	}

	wg.Wait()

	if got, err := u.ReadFiles("p1"); err != nil || len(got) != sent {
		t.Errorf("ReadFiles() = %v, %v, want %d files", got, err, sent)
	}
}
