package usecase

import (
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// removeCase は、外す前の p1 の解析の様子。
type removeCase struct {
	name string
	// stoppedBefore は、前の起動で解析の途中で止められた印を置いておくこと
	stoppedBefore bool
	start         bool
	finish        bool
	loadErr       error
}

func (tc removeCase) prepare(t *testing.T, dir string) (*repository, *AnalyzeUsecase, *steppedLoad) {
	t.Helper()

	r := newRepository(commitA)
	r.projects = []domain.Project{{ID: "p1", Dir: dir}}
	r.loadErr = tc.loadErr

	if tc.stoppedBefore {
		r.unfinished["p1"] = true
	}

	stages := newSteppedLoad(r)

	u := NewAnalyzeUsecase(r, stages.load, r.git(), analyzer, r.now)
	if err := u.RestoreStopped(); err != nil {
		t.Fatal(err)
	}

	work(t, u, nil)

	if tc.start {
		startedAgain(t, u, "p1")
	}

	if tc.finish {
		stages.finish()
	}

	synctest.Wait()

	return r, u, stages
}

// PRJ-12。外すと、登録、解析結果、解析を始めた印、この起動で覚えた様子が消え、フォルダは残る。
// 同じフォルダをもう一度追加すると、前の結果も様子も引き継がず、未解析から始まる。
func TestRemoveForgetsTheProjectKeepsItsFolderAndItCanBeAddedAgain(t *testing.T) {
	t.Parallel()

	for _, tc := range []removeCase{
		{name: "analyzed", start: true, finish: true},
		{name: "failed", start: true, loadErr: domain.ErrNoGoMod},
		{name: "stopped before", stoppedBefore: true},
		{name: "analyzing", start: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				dir := writeRepo(t, "app", true)
				r, u, stages := tc.prepare(t, dir)
				projects := newProjectsWith(r, u)

				if err := projects.Remove("p1"); err != nil {
					t.Fatal(err)
				}

				// 外し終えた時には、解析は止まっていて、後から結果や印を書かない
				if tc.start && !tc.finish && tc.loadErr == nil && !stages.stopped {
					t.Error("Remove() returned before the analysis stopped")
				}

				assertRemoved(t, r, u, dir)
				synctest.Wait()
				assertRemoved(t, r, u, dir)

				assertAddedAgain(t, projects, r, u, dir)
			})
		})
	}
}

// PRJ-12。待っているだけの解析は始めずに外し、動いている解析はそのまま進む。
func TestRemoveAWaitingProjectDoesNotStopTheRunningOne(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newRepository(commitA)
		r.projects = []domain.Project{{ID: "p1", Dir: "/src/one"}, {ID: "p2", Dir: "/src/two"}}
		stages := newSteppedLoad(r)
		u := startWorking(t, r, stages.load, nil)

		startedAgain(t, u, "p1")
		startedAgain(t, u, "p2")
		synctest.Wait()

		if err := newProjectsWith(r, u).Remove("p2"); err != nil {
			t.Fatal(err)
		}

		stages.finish()
		synctest.Wait()

		if got := listedStates(t, r, u); !slices.Equal(got, []domain.ProjectState{domain.ProjectAnalyzed}) ||
			stages.loads != 1 {
			t.Errorf("List() = %v after %d analyses, want only p1 analyzed once", got, stages.loads)
		}
	})
}

// PRJ-12。やめた直後に始め直してから外しても、やめた解析が止まりきるまで待つ。待たないと、取得したフォルダで git が動き続ける。
func TestRemoveRightAfterCancelAndStartWaitsForTheCanceledAnalysis(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newRepository(commitA)
		r.projects = []domain.Project{{ID: "p1", Dir: "/src/one"}}
		stages := newSteppedLoad(r)
		stopped := false
		// すぐに止まると、外す前に、始め直した解析が動き出すことがある
		u := startWorking(t, r, func(
			ctx context.Context, dir string, scope domain.Scope, report func(domain.Progress),
		) (*domain.Analysis, error) {
			defer func() {
				time.Sleep(time.Second)

				stopped = true
			}()

			return stages.load(ctx, dir, scope, report)
		}, nil)

		startedAgain(t, u, "p1")
		synctest.Wait()
		canceledOf(t, u, "p1")
		startedAgain(t, u, "p1")

		if err := newProjectsWith(r, u).Remove("p1"); err != nil {
			t.Fatal(err)
		}

		if !stopped {
			t.Error("Remove() returned before the canceled analysis stopped")
		}

		synctest.Wait()

		if stages.loads != 1 || len(r.saved) != 0 || len(r.unfinished) != 0 {
			t.Errorf("after Remove() %d analyses, saved %v, marks %v, want 1 and none",
				stages.loads, slices.Collect(maps.Keys(r.saved)), r.unfinished)
		}
	})
}

// PRJ-12。URL から取得したリポジトリは、atlas が保存先に置いた写しなので消す。保存先の外のフォルダは、URL のプロジェクトでも消さない。
func TestRemoveDeletesTheFetchedCopyOnly(t *testing.T) {
	t.Parallel()

	repos := t.TempDir()
	fetched := filepath.Join(repos, "shop-api")
	outside := writeRepo(t, "mail-worker", true)
	writeGoMod(t, fetched)

	saved := &savedProjects{
		projects: []domain.Project{
			{ID: "shop-api", Dir: fetched, URL: "https://github.com/example/shop-api"},
			{ID: "mail-worker", Dir: outside, URL: "https://github.com/example/mail-worker"},
		},
		repos: repos,
	}
	projects := newProjects(saved, "")

	for _, id := range []string{"shop-api", "mail-worker"} {
		if err := projects.Remove(id); err != nil {
			t.Fatal(err)
		}

		saved.projects = saved.saved
	}

	if _, err := os.Lstat(fetched); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the fetched copy after Remove(): %v, want removed", err)
	}

	if _, err := os.Stat(filepath.Join(outside, "go.mod")); err != nil {
		t.Errorf("the folder outside the store after Remove(): %v, want kept", err)
	}

	if !reflect.DeepEqual(saved.removed, []string{"shop-api", "mail-worker"}) || len(saved.saved) != 0 {
		t.Errorf("removed analyses %v and saved projects %v, want both analyses and no projects",
			saved.removed, saved.saved)
	}
}

func TestRemoveAProjectNotRegisteredIsNotFound(t *testing.T) {
	t.Parallel()

	saved := &savedProjects{projects: []domain.Project{{ID: "p1", Dir: "/src/app"}}}

	if err := newProjects(saved, "").Remove("p2"); !errors.Is(err, ErrProjectNotFound) {
		t.Errorf("Remove() error = %v, want %v", err, ErrProjectNotFound)
	}

	if saved.saved != nil || saved.removed != nil {
		t.Errorf("saved %v and removed %v, want nothing changed", saved.saved, saved.removed)
	}
}

// 登録は最後に外すので、結果を消せなければ一覧に残り、もう一度外せる。
func TestRemoveKeepsTheProjectWhenItsAnalysisCannotBeRemoved(t *testing.T) {
	t.Parallel()

	removeErr := errors.New("permission denied")
	saved := &savedProjects{projects: []domain.Project{{ID: "p1", Dir: "/src/app"}}, removeErr: removeErr}

	if err := newProjects(saved, "").Remove("p1"); !errors.Is(err, removeErr) {
		t.Errorf("Remove() error = %v, want %v", err, removeErr)
	}

	if saved.saved != nil {
		t.Errorf("saved projects %v, want the project kept", saved.saved)
	}
}

// PRJ-12。やめた直後に、始め直さずに外しても、やめた解析が止まりきるまで待つ。
func TestRemoveRightAfterCancelWaitsForTheCanceledAnalysis(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newRepository(commitA)
		r.projects = []domain.Project{{ID: "p1", Dir: "/src/one"}}
		stages := newSteppedLoad(r)
		u := startWorking(t, r, stages.load, nil)

		startedAgain(t, u, "p1")
		synctest.Wait()
		canceledOf(t, u, "p1")

		if err := newProjectsWith(r, u).Remove("p1"); err != nil {
			t.Fatal(err)
		}

		if !stages.stopped {
			t.Error("Remove() returned before the canceled analysis stopped")
		}
	})
}

// PRJ-12。保存した ID が書き換えられていても、repos の外も repos そのものも消さない。
func TestRemoveKeepsFoldersOutsideTheFetchedCopyWhenTheIDIsRewritten(t *testing.T) {
	t.Parallel()

	for _, id := range []string{filepath.Join("..", "victim"), "."} {
		t.Run(id, func(t *testing.T) {
			t.Parallel()

			store := t.TempDir()
			repos := filepath.Join(store, "repos")
			writeGoMod(t, filepath.Join(store, "victim"))
			writeGoMod(t, filepath.Join(repos, "kept"))

			removeFetched(t, repos, id)

			assertKept(t, filepath.Join(store, "victim"))
			assertKept(t, filepath.Join(repos, "kept"))
		})
	}
}

// PRJ-12。repos が保存先の外へのリンクに置き換えられていても、リンク先を消さない。
func TestRemoveKeepsTheLinkTargetWhenReposIsALink(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	repos := filepath.Join(root, "store", "repos")
	outside := filepath.Join(root, "outside")
	writeGoMod(t, filepath.Join(outside, "victim"))

	if err := os.MkdirAll(filepath.Dir(repos), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.Symlink(outside, repos); err != nil {
		t.Fatal(err)
	}

	removeFetched(t, repos, "victim")

	assertKept(t, filepath.Join(outside, "victim"))
}

func newProjectsWith(r *repository, u *AnalyzeUsecase) *ProjectsUsecase {
	return NewProjectsUsecase(r, findGoModAtTop, ProjectGit{CheckRepository: inRepository}, "", u)
}

func assertAddedAgain(t *testing.T, projects *ProjectsUsecase, r *repository, u *AnalyzeUsecase, dir string) {
	t.Helper()

	id, err := projects.Add(t.Context(), dir, "", nil)
	if err != nil {
		t.Fatal(err)
	}

	notAnalyzed := []domain.ProjectState{domain.ProjectNotAnalyzed}
	if got := listedStates(t, r, u); !slices.Equal(got, notAnalyzed) {
		t.Errorf("List() after adding %s again = %v, want %v", id, got, notAnalyzed)
	}

	if got := progressOf(t, u, id); got != (AnalysisRun{State: domain.ProjectNotAnalyzed}) {
		t.Errorf("Progress() after adding %s again = %+v, want not analyzed", id, got)
	}
}

func assertRemoved(t *testing.T, r *repository, u *AnalyzeUsecase, dir string) {
	t.Helper()

	if len(r.projects) != 0 || len(r.saved) != 0 || len(r.unfinished) != 0 {
		t.Errorf("after Remove() projects %v, saved %v, marks %v, want all removed",
			r.projects, slices.Collect(maps.Keys(r.saved)), r.unfinished)
	}

	if _, err := u.Progress("p1"); !errors.Is(err, ErrProjectNotFound) {
		t.Errorf("Progress() after Remove() error = %v, want %v", err, ErrProjectNotFound)
	}

	if _, err := os.Stat(filepath.Join(dir, "go.mod")); err != nil {
		t.Errorf("the folder of the removed project: %v, want kept", err)
	}
}

// removeFetched は、repos/id に取得したと保存したプロジェクトを外す。外せたかは問わず、何が残るかだけを見る。
func removeFetched(t *testing.T, repos, id string) {
	t.Helper()

	saved := &savedProjects{
		projects: []domain.Project{{ID: id, Dir: filepath.Join(repos, id), URL: "https://github.com/example/x"}},
		repos:    repos,
	}

	if err := newProjects(saved, "").Remove(id); err != nil {
		t.Logf("Remove(%q) error = %v", id, err)
	}
}

func assertKept(t *testing.T, dir string) {
	t.Helper()

	if _, err := os.Stat(filepath.Join(dir, "go.mod")); err != nil {
		t.Errorf("%s after Remove(): %v, want kept", dir, err)
	}
}
