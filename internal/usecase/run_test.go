package usecase

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// ANA-11、ANA-12。解析は Start を呼んだ要求を待たせずに進み、段階ごとの数を Progress で読める。
func TestStartAnalyzesInTheBackgroundAndReportsEachStage(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newRepository(commitA)
		r.projects = []domain.Project{{ID: "p1", Dir: "/src/app", Branch: "main"}}
		r.branches = map[string]string{"main": ""}
		stages := newSteppedLoad(r)
		u := startWorking(t, r, stages.load, nil)

		// ほかに解析がなければ、待たずに読み始める
		want := AnalysisRun{
			State: domain.ProjectAnalyzing, Branch: "main", Started: time.Now(),
			Progress: domain.Progress{Stage: domain.StageReadFiles},
		}
		run, err := u.Start("p1")

		if err != nil || !reflect.DeepEqual(run, want) {
			t.Fatalf("Start() = %+v, %v, want %+v", run, err, want)
		}

		for _, progress := range steps {
			synctest.Wait()

			want.Progress = progress
			if got := progressOf(t, u, "p1"); !reflect.DeepEqual(got, want) {
				t.Errorf("Progress() = %+v, want %+v", got, want)
			}

			stages.next <- struct{}{}
		}

		synctest.Wait()

		if got := progressOf(t, u, "p1"); got.State != domain.ProjectAnalyzed {
			t.Errorf("Progress() after the analysis = %+v, want analyzed", got)
		}

		summaries, err := NewProjectsUsecase(r, findGoModAtTop, nil, "", u).List()
		if err != nil || len(summaries) != 1 || summaries[0].State != domain.ProjectAnalyzed {
			t.Errorf("List() after the analysis = %+v, %v, want analyzed", summaries, err)
		}
	})
}

func TestStartWhileAnalyzingReturnsTheRunningAnalysis(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newRepository(commitA)
		r.projects = []domain.Project{{ID: "p1", Dir: "/src/app"}}
		stages := newSteppedLoad(r)
		u := startWorking(t, r, stages.load, nil)

		first, err := u.Start("p1")
		if err != nil {
			t.Fatal(err)
		}

		synctest.Wait()
		time.Sleep(time.Minute)

		second, err := u.Start("p1")
		if err != nil || !second.Started.Equal(first.Started) || second.Progress.Stage != domain.StageReadFiles {
			t.Errorf("second Start() = %+v, %v, want the running analysis started at %v", second, err, first.Started)
		}

		stages.finish()
		synctest.Wait()

		if stages.loads != 1 {
			t.Errorf("analyzed %d times, want 1", stages.loads)
		}
	})
}

// PRJ-13。ほかのプロジェクトは、前の解析が終わるまで待ち、その間も一覧を読める。
func TestStartAnotherProjectWaitsForTheRunningAnalysis(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newRepository(commitA)
		r.projects = []domain.Project{{ID: "p1", Dir: "/src/one"}, {ID: "p2", Dir: "/src/two"}}
		stages := newSteppedLoad(r)
		u := startWorking(t, r, stages.load, nil)

		if _, err := u.Start("p1"); err != nil {
			t.Fatal(err)
		}

		if second, err := u.Start("p2"); err != nil || second.Progress.Stage != domain.StageWaiting {
			t.Fatalf("Start() of the second project = %+v, %v, want waiting", second, err)
		}

		synctest.Wait()

		got := progressOf(t, u, "p2")
		if got.State != domain.ProjectAnalyzing || got.Progress.Stage != domain.StageWaiting {
			t.Errorf("Progress() of the second project = %+v, want waiting", got)
		}

		analyzing := []domain.ProjectState{domain.ProjectAnalyzing, domain.ProjectAnalyzing}
		if got := listedStates(t, r, u); !slices.Equal(got, analyzing) {
			t.Errorf("List() while analyzing = %v, want %v", got, analyzing)
		}

		stages.finish()
		synctest.Wait()

		analyzed := []domain.ProjectState{domain.ProjectAnalyzed, domain.ProjectAnalyzed}
		if got := listedStates(t, r, u); !slices.Equal(got, analyzed) {
			t.Errorf("List() after the analyses = %v, want %v", got, analyzed)
		}
	})
}

// ANA-13 の前回の結果を残すことは、Open で確かめる。ここでは、一覧と進み具合が失敗を示し、理由を知らせることを確かめる。
func TestFailedAnalysisIsShownAsFailed(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newRepository(commitA)
		r.projects = []domain.Project{{ID: "p1", Dir: "/src/app"}}
		r.loadErr = errors.New("go list failed")

		var reasons []error

		u := startWorking(t, r, r.load, func(id string, err error) {
			reasons = append(reasons, fmt.Errorf("%s: %w", id, err))
		})

		if _, err := u.Start("p1"); err != nil {
			t.Fatal(err)
		}

		synctest.Wait()

		if got := progressOf(t, u, "p1"); got.State != domain.ProjectFailed {
			t.Errorf("Progress() = %+v, want failed", got)
		}

		summaries, err := NewProjectsUsecase(r, findGoModAtTop, nil, "", u).List()
		if err != nil || len(summaries) != 1 || summaries[0].State != domain.ProjectFailed {
			t.Errorf("List() = %+v, %v, want failed", summaries, err)
		}

		if len(reasons) != 1 || !errors.Is(reasons[0], r.loadErr) {
			t.Errorf("reported %v, want %v once", reasons, r.loadErr)
		}
	})
}

// PRJ-16。止めると解析も止まり、書き出したブランチのファイルを消してから Work が戻る。止めたのは失敗として知らせない。
func TestStoppingRemovesTheWrittenOutFilesBeforeWorkReturns(t *testing.T) {
	t.Parallel()

	r := newRepository(commitA)
	r.temp = t.TempDir()
	r.branches = map[string]string{"feature": commitB}
	r.projects = []domain.Project{{ID: "p1", Dir: "/src/app", Branch: "feature"}}

	loading := make(chan struct{})
	load := func(ctx context.Context, _ string, _ []string, _ func(domain.Progress)) (*domain.Analysis, error) {
		close(loading)
		<-ctx.Done()

		return nil, fmt.Errorf("load: %w", ctx.Err())
	}

	var reasons []error

	u := NewAnalyzeUsecase(r, load, r.git(), analyzer, r.now)
	ctx, cancel := context.WithCancel(t.Context())
	worked := make(chan struct{})

	go func() {
		u.Work(ctx, func(_ string, err error) { reasons = append(reasons, err) })
		close(worked)
	}()

	if _, err := u.Start("p1"); err != nil {
		t.Fatal(err)
	}

	<-loading
	cancel()
	<-worked

	assertEmpty(t, r.temp)

	if len(reasons) != 0 {
		t.Errorf("reported %v, want no failure for stopping", reasons)
	}
}

func TestProgressWithoutAnalysisShowsTheSavedState(t *testing.T) {
	t.Parallel()

	r := newRepository(commitA)
	r.projects = []domain.Project{{ID: "analyzed"}, {ID: "new"}}

	if err := r.SaveAnalysis("analyzed", &domain.Analysis{}); err != nil {
		t.Fatal(err)
	}

	u := NewAnalyzeUsecase(r, r.load, r.git(), analyzer, r.now)

	for id, want := range map[string]domain.ProjectState{
		"analyzed": domain.ProjectAnalyzed,
		"new":      domain.ProjectNotAnalyzed,
	} {
		if got, err := u.Progress(id); err != nil || got != (AnalysisRun{State: want}) {
			t.Errorf("Progress(%s) = %+v, %v, want %s", id, got, err, want)
		}
	}
}

func TestUnknownProjectIsNotFound(t *testing.T) {
	t.Parallel()

	r := newRepository(commitA)
	r.projects = []domain.Project{{ID: "p1"}}
	u := NewAnalyzeUsecase(r, r.load, r.git(), analyzer, r.now)

	if _, err := u.Start("p2"); !errors.Is(err, ErrProjectNotFound) {
		t.Errorf("Start() error = %v, want %v", err, ErrProjectNotFound)
	}

	if _, err := u.Progress("p2"); !errors.Is(err, ErrProjectNotFound) {
		t.Errorf("Progress() error = %v, want %v", err, ErrProjectNotFound)
	}
}

func listedStates(t *testing.T, r *repository, u *AnalyzeUsecase) []domain.ProjectState {
	t.Helper()

	summaries, err := NewProjectsUsecase(r, findGoModAtTop, nil, "", u).List()
	if err != nil {
		t.Fatal(err)
	}

	states := make([]domain.ProjectState, 0, len(summaries))
	for _, s := range summaries {
		states = append(states, s.State)
	}

	return states
}

func progressOf(t *testing.T, u *AnalyzeUsecase, id string) AnalysisRun {
	t.Helper()

	run, err := u.Progress(id)
	if err != nil {
		t.Fatal(err)
	}

	return run
}

// steps は、steppedLoad が 1 段ずつ知らせる進み具合。
var steps = []domain.Progress{
	{Stage: domain.StageReadFiles},
	{Stage: domain.StageFindFunctions, Files: 2},
	{Stage: domain.StageTraceCalls, Files: 2, Functions: 5},
	{Stage: domain.StageMatchTests, Files: 2, Functions: 5, Calls: 7},
}

// steppedLoad は、steps を 1 つ知らせるたびに、next を受けるまで止まる解析。
type steppedLoad struct {
	r     *repository
	next  chan struct{}
	loads int
}

func newSteppedLoad(r *repository) *steppedLoad {
	return &steppedLoad{r: r, next: make(chan struct{})}
}

func (s *steppedLoad) load(
	ctx context.Context, dir string, skip []string, report func(domain.Progress),
) (*domain.Analysis, error) {
	s.loads++

	for _, progress := range steps {
		report(progress)

		select {
		case <-s.next:
		case <-ctx.Done():
			return nil, fmt.Errorf("load: %w", ctx.Err())
		}
	}

	return s.r.load(ctx, dir, skip, report)
}

// finish は、動いている解析と、待っている解析を、すべて終わらせる。
func (s *steppedLoad) finish() {
	close(s.next)
}

// startWorking は、解析を進める Work を動かし、テストの終わりに止める。failed が nil なら、失敗を気にしない。
func startWorking(t *testing.T, r *repository, load LoadFunc, failed func(id string, err error)) *AnalyzeUsecase {
	t.Helper()

	if failed == nil {
		failed = func(string, error) {}
	}

	u := NewAnalyzeUsecase(r, load, r.git(), analyzer, time.Now)
	ctx, cancel := context.WithCancel(t.Context())

	var working sync.WaitGroup
	working.Go(func() { u.Work(ctx, failed) })
	t.Cleanup(func() { cancel(); working.Wait() })

	return u
}
