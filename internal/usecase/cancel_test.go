package usecase

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// ANA-20。やめると解析が止まり、前回の結果を残して解析済みに戻る。止められた印も残さず、失敗として知らせない。
func TestCancelStopsTheAnalysisAndKeepsThePreviousResult(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newRepository(commitA)
		r.projects = []domain.Project{{ID: "p1", Dir: "/src/app"}}

		previous := time.Date(2026, time.December, 7, 14, 32, 0, 0, time.UTC)
		if err := r.SaveAnalysis("p1", &domain.Analysis{GoVersion: "1.23", Finished: previous}); err != nil {
			t.Fatal(err)
		}

		var reasons []error

		stages := newSteppedLoad(r)
		u := startWorking(t, r, stages.load, func(_ string, err error) { reasons = append(reasons, err) })

		startedAgain(t, u, "p1")
		synctest.Wait()

		canceled := canceledOf(t, u, "p1")

		synctest.Wait()

		if canceled != (AnalysisRun{State: domain.ProjectAnalyzed}) || !stages.stopped {
			t.Errorf("Cancel() = %+v, stopped %v, want analyzed and stopped", canceled, stages.stopped)
		}

		if got := progressOf(t, u, "p1"); got != (AnalysisRun{State: domain.ProjectAnalyzed}) {
			t.Errorf("Progress() after Cancel() = %+v, want analyzed", got)
		}

		if saved, err := r.Analysis("p1"); err != nil || !saved.Finished.Equal(previous) {
			t.Errorf("saved analysis after Cancel() = %+v, %v, want the previous one", saved, err)
		}

		analyzed := []domain.ProjectState{domain.ProjectAnalyzed}
		if got := listedStates(t, r, restart(t, r)); len(reasons) != 0 || !slices.Equal(got, analyzed) {
			t.Errorf("reported %v and List() on the next start = %v, want no failure and analyzed", reasons, got)
		}
	})
}

// ANA-20。前回の結果がなければ、やめると未解析に戻る。
func TestCancelWithoutAPreviousResultIsNotAnalyzed(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newRepository(commitA)
		r.projects = []domain.Project{{ID: "p1", Dir: "/src/app"}}
		u := startWorking(t, r, newSteppedLoad(r).load, nil)

		if _, err := u.Start("p1"); err != nil {
			t.Fatal(err)
		}

		synctest.Wait()

		if got := canceledOf(t, u, "p1"); got != (AnalysisRun{State: domain.ProjectNotAnalyzed}) {
			t.Errorf("Cancel() = %+v, want not analyzed", got)
		}

		synctest.Wait()

		if got := progressOf(t, u, "p1"); got != (AnalysisRun{State: domain.ProjectNotAnalyzed}) {
			t.Errorf("Progress() after Cancel() = %+v, want not analyzed", got)
		}

		if r.unfinished["p1"] {
			t.Error("the mark of the canceled analysis is left")
		}
	})
}

// ANA-20。やめると、待っている次の解析が始まる。待っているだけの解析をやめると、始めずに前の状態に戻る。
func TestCancelStartsTheNextAnalysisAndDropsAWaitingOne(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newRepository(commitA)
		r.projects = []domain.Project{
			{ID: "p1", Dir: "/src/one"}, {ID: "p2", Dir: "/src/two"}, {ID: "p3", Dir: "/src/three"},
		}
		stages := newSteppedLoad(r)
		u := startWorking(t, r, stages.load, nil)

		startedAgain(t, u, "p1")
		startedAgain(t, u, "p2")
		startedAgain(t, u, "p3")

		synctest.Wait()

		if got := canceledOf(t, u, "p2"); got != (AnalysisRun{State: domain.ProjectNotAnalyzed}) {
			t.Errorf("Cancel() of the waiting analysis = %+v, want not analyzed", got)
		}

		canceledOf(t, u, "p1")

		synctest.Wait()

		got := progressOf(t, u, "p3")
		if got.State != domain.ProjectAnalyzing || got.Progress.Stage != domain.StageReadFiles {
			t.Errorf("Progress() of the next analysis = %+v, want reading files", got)
		}

		stages.finish()
		synctest.Wait()

		want := []domain.ProjectState{domain.ProjectNotAnalyzed, domain.ProjectNotAnalyzed, domain.ProjectAnalyzed}
		if got := listedStates(t, r, u); !slices.Equal(got, want) || stages.loads != 2 {
			t.Errorf("List() = %v after %d analyses, want %v after 2", got, stages.loads, want)
		}
	})
}

// ANA-20。やめた直後に始めると、やめた解析の後片付けを待たずに新しい解析になり、やめた解析はそれを書き換えない。
func TestStartRightAfterCancelStartsANewAnalysis(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newRepository(commitA)
		r.projects = []domain.Project{{ID: "p1", Dir: "/src/app", Branch: "main"}}
		r.branches = map[string]string{"main": ""}
		stages := newSteppedLoad(r)
		u := startWorking(t, r, stages.load, nil)

		if _, err := u.Start("p1"); err != nil {
			t.Fatal(err)
		}

		synctest.Wait()

		canceledOf(t, u, "p1")

		again, err := u.Start("p1")
		if err != nil || again.State != domain.ProjectAnalyzing || again.Branch != "main" {
			t.Fatalf("Start() right after Cancel() = %+v, %v, want a new analysis of main", again, err)
		}

		synctest.Wait()

		got := progressOf(t, u, "p1")
		if got.State != domain.ProjectAnalyzing || got.Progress.Stage != domain.StageReadFiles {
			t.Errorf("Progress() of the new analysis = %+v, want reading files", got)
		}

		stages.finish()
		synctest.Wait()

		if got = progressOf(t, u, "p1"); got.State != domain.ProjectAnalyzed || stages.loads != 2 {
			t.Errorf("Progress() = %+v after %d analyses, want analyzed after 2", got, stages.loads)
		}
	})
}

// ANA-20。解析していないプロジェクトでは、何もせずに今の状態を返す。
func TestCancelWithoutAnAnalysisReturnsTheState(t *testing.T) {
	t.Parallel()

	r := newRepository(commitA)
	r.projects = []domain.Project{{ID: "p1", Dir: "/src/app"}}
	u := NewAnalyzeUsecase(r, r.load, r.git(), analyzer, r.now)

	if got := canceledOf(t, u, "p1"); got != (AnalysisRun{State: domain.ProjectNotAnalyzed}) {
		t.Errorf("Cancel() = %+v, want not analyzed", got)
	}

	if _, err := u.Cancel("missing"); !errors.Is(err, ErrProjectNotFound) {
		t.Errorf("Cancel() of an unknown project error = %v, want %v", err, ErrProjectNotFound)
	}
}

// ANA-20、PRJ-16。前の起動で止められた解析をもう一度頼み、待っている間にやめても、止められた印を残さない。
func TestCancelAWaitingAnalysisClearsTheStoppedMark(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newRepository(commitA)
		r.projects = []domain.Project{{ID: "p1", Dir: "/src/one"}, {ID: "p2", Dir: "/src/two"}}
		r.unfinished["p2"] = true

		u := restart(t, r)
		stages := newSteppedLoad(r)
		u.load = stages.load
		work(t, u, nil)

		startedAgain(t, u, "p1")
		startedAgain(t, u, "p2")
		synctest.Wait()

		if got := canceledOf(t, u, "p2"); got != (AnalysisRun{State: domain.ProjectNotAnalyzed}) {
			t.Errorf("Cancel() of the waiting analysis = %+v, want not analyzed", got)
		}

		stages.finish()
		synctest.Wait()

		want := []domain.ProjectState{domain.ProjectAnalyzed, domain.ProjectNotAnalyzed}
		if got := listedStates(t, r, restart(t, r)); !slices.Equal(got, want) {
			t.Errorf("List() on the next start = %v, want %v", got, want)
		}
	})
}

// ANA-20。保存を始めた後にやめると、保存が終わるのを待ってから返る。やめた後で保存した結果が置き換わらない。
func TestCancelWhileSavingReturnsAfterTheSave(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newRepository(commitA)
		r.projects = []domain.Project{{ID: "p1", Dir: "/src/app"}}

		if err := r.SaveAnalysis("p1", &domain.Analysis{GoVersion: "1.23"}); err != nil {
			t.Fatal(err)
		}

		saving := &pausedSave{repository: r, started: make(chan struct{}), resume: make(chan struct{})}
		u := NewAnalyzeUsecase(saving, r.load, r.git(), analyzer, time.Now)
		work(t, u, nil)

		startedAgain(t, u, "p1")
		<-saving.started

		canceled := make(chan string, 1)

		go func() {
			canceledOf(t, u, "p1")

			saved, err := r.Analysis("p1")
			if err != nil {
				t.Error(err)
			}

			canceled <- saved.GoVersion
		}()

		synctest.Wait()
		close(saving.resume)
		synctest.Wait()

		atCancel := <-canceled
		if saved, err := r.Analysis("p1"); err != nil || saved.GoVersion != atCancel {
			t.Errorf(
				"saved analysis after Cancel() returned = %+v, %v, want the one when it returned (%s)",
				saved,
				err,
				atCancel,
			)
		}
	})
}

// ANA-20、PRJ-16。やめた直後、後片付けの前に atlas を止めても、止められた印を残さない。
func TestStopRightAfterCancelClearsTheStoppedMark(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newRepository(commitA)
		r.projects = []domain.Project{{ID: "p1", Dir: "/src/app"}}
		entered, finish := make(chan struct{}), make(chan struct{})
		load := func(ctx context.Context, _ string, _ domain.Scope, _ func(domain.Progress)) (*domain.Analysis, error) {
			close(entered)
			<-ctx.Done()
			<-finish

			return nil, fmt.Errorf("load: %w", ctx.Err())
		}
		u := NewAnalyzeUsecase(r, load, r.git(), analyzer, time.Now)
		stop := work(t, u, nil)

		startedAgain(t, u, "p1")
		<-entered
		canceledOf(t, u, "p1")

		go stop()

		synctest.Wait()
		close(finish)
		synctest.Wait()

		notAnalyzed := []domain.ProjectState{domain.ProjectNotAnalyzed}
		if got := listedStates(t, r, restart(t, r)); !slices.Equal(got, notAnalyzed) {
			t.Errorf("List() on the next start = %v, want %v", got, notAnalyzed)
		}
	})
}

type pausedSave struct {
	*repository

	started, resume chan struct{}
}

func (s *pausedSave) SaveAnalysis(id string, analysis *domain.Analysis) error {
	close(s.started)
	<-s.resume

	return s.repository.SaveAnalysis(id, analysis)
}

func canceledOf(t *testing.T, u *AnalyzeUsecase, id string) AnalysisRun {
	t.Helper()

	run, err := u.Cancel(id)
	if err != nil {
		t.Fatal(err)
	}

	return run
}
