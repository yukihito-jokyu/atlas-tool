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

	view, err := newProjects(packagesSaved(), home).Tour("shop-api")
	if err != nil {
		t.Fatal(err)
	}

	got := view.Files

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

	saved := readable([]string{"a.go", "b.go"}, "p1")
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

	saved := readable([]string{"a.go"}, "p1", "p2")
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

	const sent = 20

	paths := make([]string, sent)
	for i := range sent {
		paths[i] = strconv.Itoa(i) + ".go"
	}

	saved := readable(paths, "p1")
	u := newProjects(saved, "")

	var wg sync.WaitGroup
	for i := range sent {
		wg.Go(func() {
			if err := u.MarkRead("p1", paths[i]); err != nil {
				t.Error(err)
			}
		})
	}

	wg.Wait()

	if got, err := u.ReadFiles("p1"); err != nil || len(got) != sent {
		t.Errorf("ReadFiles() = %v, %v, want %d files", got, err, sent)
	}
}

// 解析した読む順番にないパスは、保存先に残さない。解析していなければ、読む順番がないので受けない
func TestMarkReadTakesOnlyFilesInTheTour(t *testing.T) {
	t.Parallel()

	saved := packagesSaved()
	u := newProjects(saved, home)

	for _, tt := range []struct {
		id, path string
		want     error
	}{
		{"shop-api", "missing.go", ErrNotInTour},
		{"shop-api", "api/../api/api.go", ErrNotInTour},
		{"old-api", "api/api.go", ErrNotAnalyzed},
		{"new-api", "api/api.go", ErrNotAnalyzed},
	} {
		if err := u.MarkRead(tt.id, tt.path); !errors.Is(err, tt.want) {
			t.Errorf("MarkRead(%q, %q) error = %v, want %v", tt.id, tt.path, err, tt.want)
		}
	}

	if saved.read != nil {
		t.Errorf("saved read files %v, want none", saved.read)
	}
}

// TUR-05、TUR-06。変えた順番を保存し、次に開いたときもその順にする。解析の順番と同じに戻すと、保存した順番を消す
func TestArrangeTourIsKeptUntilItIsTheOriginal(t *testing.T) {
	t.Parallel()

	saved := readable([]string{"a.go", "b.go", "c.go"}, "p1")
	u := newProjects(saved, "")

	original, err := u.Tour("p1")
	if err != nil {
		t.Fatal(err)
	}

	paths := func(files []domain.TourFile) []string {
		var got []string
		for _, f := range files {
			got = append(got, f.Path)
		}

		return got
	}
	arranged := []string{paths(original.Files)[2], paths(original.Files)[0]}

	view, err := u.ArrangeTour("p1", arranged, []string{paths(original.Files)[1]})
	if err != nil || !slices.Equal(paths(view.Files), arranged) {
		t.Fatalf("ArrangeTour() = %v, %v, want %v", view.Files, err, arranged)
	}

	if view, err := u.Tour("p1"); err != nil || !slices.Equal(paths(view.Files), arranged) ||
		!reflect.DeepEqual(view.Original, original.Files) {
		t.Errorf("Tour() = %v, %v, want %v and the original", view, err, arranged)
	}

	if _, err := u.ArrangeTour("p1", paths(original.Files), nil); err != nil {
		t.Fatal(err)
	}

	if _, ok := saved.orders["p1"]; ok || !slices.Equal(saved.unordered, []string{"p1"}) {
		t.Errorf("orders = %v, want none after going back to the original", saved.orders)
	}
}

// 外したファイルも、開いていて移ったときの読んだ印は残す。読んだ印は解析から作った順番で受け付ける
func TestMarkReadTakesAFileRemovedFromTheTour(t *testing.T) {
	t.Parallel()

	saved := readable([]string{"a.go", "b.go"}, "p1")
	u := newProjects(saved, "")

	view, err := u.Tour("p1")
	if err != nil {
		t.Fatal(err)
	}

	first, second := view.Files[0].Path, view.Files[1].Path
	if _, err = u.ArrangeTour("p1", []string{first}, []string{second}); err != nil {
		t.Fatal(err)
	}

	if err = u.MarkRead("p1", second); err != nil {
		t.Errorf("MarkRead(%q) = %v, want nil", second, err)
	}

	if got, err := u.ReadFiles("p1"); err != nil || !slices.Equal(got, []string{second}) {
		t.Errorf("ReadFiles() = %v, %v, want [%s]", got, err, second)
	}
}

// 欄を開いた後にほかのタブで解析し直して増えたファイルは、欄に出ていなかったので外さない。
// 前に外したファイルは、外したとして送り直すので、並べ替えて保存し直しても戻らない
func TestArrangeTourRemovesOnlyTheFilesSentAsRemoved(t *testing.T) {
	t.Parallel()

	saved := readable([]string{"a.go", "b.go", "c.go"}, "p1")
	u := newProjects(saved, "")

	if _, err := u.ArrangeTour("p1", []string{"a.go", "b.go"}, []string{"c.go"}); err != nil {
		t.Fatal(err)
	}

	saved.analyses["p1"] = &domain.Analysis{Files: []domain.File{
		{Path: "a.go"}, {Path: "b.go"}, {Path: "c.go"}, {Path: "new.go"},
	}}

	view, err := u.ArrangeTour("p1", []string{"b.go", "a.go"}, []string{"c.go"})
	if err != nil {
		t.Fatal(err)
	}

	var got []string
	for _, f := range view.Files {
		got = append(got, f.Path)
	}

	if want := []string{"b.go", "a.go", "new.go"}; !slices.Equal(got, want) {
		t.Errorf("ArrangeTour() = %v, want %v", got, want)
	}
}

// 外した後に順番を書き戻すと、同じフォルダを追加し直したときに、前の順番が出る
func TestArrangeTourTakesOnlyFilesInTheTourOfARegisteredProject(t *testing.T) {
	t.Parallel()

	saved := packagesSaved()
	u := newProjects(saved, home)

	for _, tt := range []struct {
		id    string
		files []string
		want  error
	}{
		{"nope", []string{"api/api.go"}, ErrProjectNotFound},
		{"old-api", []string{"api/api.go"}, ErrNotAnalyzed},
		{"shop-api", nil, ErrNotInTour},
		{"shop-api", []string{"missing.go"}, ErrNotInTour},
		{"shop-api", []string{"api/api.go", "api/api.go"}, ErrNotInTour},
	} {
		if _, err := u.ArrangeTour(tt.id, tt.files, nil); !errors.Is(err, tt.want) {
			t.Errorf("ArrangeTour(%q, %q) error = %v, want %v", tt.id, tt.files, err, tt.want)
		}
	}

	if saved.orders != nil {
		t.Errorf("orders = %v, want none", saved.orders)
	}
}

// PRJ-12、6.2。一覧から外すと、そのプロジェクトの変えた順番を消す
func TestRemoveDeletesTheTourOrder(t *testing.T) {
	t.Parallel()

	saved := readable([]string{"a.go", "b.go"}, "p1", "p2")
	u := newProjects(saved, "")

	if err := u.Remove("p1"); err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(saved.unordered, []string{"p1"}) {
		t.Errorf("removed tour orders of %v, want only p1", saved.unordered)
	}
}

// 読めない順番を空とすると、外したファイルがまた出るので、読む順番もエラーにする
func TestTourWithAnUnreadableOrder(t *testing.T) {
	t.Parallel()

	saved := readable([]string{"a.go"}, "p1")
	saved.orderErr = errors.New("tour order of another version")

	if _, err := newProjects(saved, "").Tour("p1"); err == nil {
		t.Error("Tour() error = nil, want an error")
	}
}

// readable は、ids のプロジェクトを、paths のファイルを解析した結果とともに登録した保存先を返す
func readable(paths []string, ids ...string) *savedProjects {
	files := make([]domain.File, 0, len(paths))
	for _, path := range paths {
		files = append(files, domain.File{Path: path})
	}

	saved := &savedProjects{analyses: map[string]*domain.Analysis{}}
	for _, id := range ids {
		saved.projects = append(saved.projects, domain.Project{ID: id, Dir: "/src/" + id})
		saved.analyses[id] = &domain.Analysis{Files: files}
	}

	return saved
}
