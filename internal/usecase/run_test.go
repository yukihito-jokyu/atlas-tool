package usecase

import (
	"context"
	"errors"
	"fmt"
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

		want := AnalysisRun{
			State: domain.ProjectAnalyzing, Branch: "main", Started: time.Now(),
			Progress: domain.Progress{Stage: domain.StageReadFiles},
		}
		run, err := u.Start("p1")

		if err != nil || run != want {
			t.Fatalf("Start() = %+v, %v, want %+v", run, err, want)
		}

		// main は今いるブランチなので、作業中のフォルダを解析する
		want.Branch = ""
		want.began = time.Now()
		tracing := want.began.Add(2 * time.Second)

		// ANA-19。段階は 1 秒ずつ進め、関数が 5 つなら、つながりを調べ始めてから 2.000500125 秒で終わると見込む
		estimates := []struct {
			tracing  time.Time
			estimate domain.Estimate
		}{
			{},
			{},
			{tracing, domain.Estimate{Percent: 49, Remaining: 2000500125 * time.Nanosecond}},
			{tracing, domain.Estimate{Percent: 74, Remaining: 1000500125 * time.Nanosecond}},
		}

		for i, progress := range steps {
			synctest.Wait()

			want.Progress, want.tracing, want.Estimate = progress, estimates[i].tracing, estimates[i].estimate
			// 解析中にもう一度始めても、同じ見込みを返す
			if got, again := progressOf(t, u, "p1"), startedAgain(t, u, "p1"); got != want || again != want {
				t.Errorf("Progress() = %+v, Start() again = %+v, want %+v", got, again, want)
			}

			time.Sleep(time.Second)

			stages.next <- struct{}{}
		}

		synctest.Wait()

		if got := progressOf(t, u, "p1"); got.State != domain.ProjectAnalyzed {
			t.Errorf("Progress() after the analysis = %+v, want analyzed", got)
		}

		summaries, err := NewProjectsUsecase(
			r,
			findGoModAtTop,
			ProjectGit{CheckRepository: inRepository},
			"",
			u,
		).List(t.Context())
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

		summaries, err := NewProjectsUsecase(
			r,
			findGoModAtTop,
			ProjectGit{CheckRepository: inRepository},
			"",
			u,
		).List(t.Context())
		if err != nil || len(summaries) != 1 || summaries[0].State != domain.ProjectFailed {
			t.Errorf("List() = %+v, %v, want failed", summaries, err)
		}

		if len(reasons) != 1 || !errors.Is(reasons[0], r.loadErr) {
			t.Errorf("reported %v, want %v once", reasons, r.loadErr)
		}
	})
}

// ANA-13。解析の中で失敗したら、理由と失敗した時刻と、前回の結果が終わった時刻を持つ。
func TestFailedAnalysisKeepsTheReasonAndThePreviousResult(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newRepository(commitA)
		r.projects = []domain.Project{{ID: "p1", Dir: "/src/app", Branch: "main"}, {ID: "p2", Dir: "/src/new"}}
		r.branches = map[string]string{"main": ""}

		previous := time.Date(2026, time.December, 7, 14, 32, 0, 0, time.UTC)
		if err := r.SaveAnalysis("p1", &domain.Analysis{Finished: previous}); err != nil {
			t.Fatal(err)
		}

		load := func(context.Context, string, []string, func(domain.Progress)) (*domain.Analysis, error) {
			time.Sleep(time.Minute)

			return nil, fmt.Errorf("load: %w", domain.ErrNoGoMod)
		}
		u := startWorking(t, r, load, nil)

		started := time.Now()

		if run, err := u.Start("p1"); err != nil || !run.Previous.Equal(previous) {
			t.Fatalf("Start() = %+v, %v, want the previous result at %v", run, err, previous)
		}

		if _, err := u.Start("p2"); err != nil {
			t.Fatal(err)
		}

		time.Sleep(3 * time.Minute)
		synctest.Wait()

		want := AnalysisRun{
			State: domain.ProjectFailed, Started: started,
			Failed: started.Add(time.Minute), Previous: previous,
			Progress: domain.Progress{Stage: domain.StageReadFiles},
		}

		got := progressOf(t, u, "p1")
		if !errors.Is(got.Err, domain.ErrNoGoMod) {
			t.Errorf("Progress(p1).Err = %v, want %v", got.Err, domain.ErrNoGoMod)
		}

		if got.Err = nil; got != want {
			t.Errorf("Progress(p1) = %+v, want %+v", got, want)
		}

		if got := progressOf(t, u, "p2"); got.State != domain.ProjectFailed || !got.Previous.IsZero() {
			t.Errorf("Progress(p2) = %+v, want failed without a previous result", got)
		}
	})
}

// 開始の要求が前回の結果を読んだ後に、前の解析が結果を保存しても、失敗したら保存されている前回の結果を返す。
func TestFailedAnalysisReturnsThePreviousResultSavedAfterStart(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newRepository(commitA)
		r.projects = []domain.Project{{ID: "p1", Dir: "/src/app"}}

		saved := make(chan struct{})
		load := func(context.Context, string, []string, func(domain.Progress)) (*domain.Analysis, error) {
			<-saved

			return nil, fmt.Errorf("load: %w", domain.ErrNoGoMod)
		}
		u := startWorking(t, r, load, nil)

		if run, err := u.Start("p1"); err != nil || !run.Previous.IsZero() {
			t.Fatalf("Start() = %+v, %v, want no previous result", run, err)
		}

		// 解析が前回の結果を読んでから、前の解析が保存したことにする
		synctest.Wait()

		previous := time.Date(2026, time.December, 7, 14, 32, 0, 0, time.UTC)
		if err := r.SaveAnalysis("p1", &domain.Analysis{Finished: previous}); err != nil {
			t.Fatal(err)
		}

		close(saved)
		synctest.Wait()

		if got := progressOf(t, u, "p1"); got.State != domain.ProjectFailed || !got.Previous.Equal(previous) {
			t.Errorf("Progress() = %+v, want failed with the previous result at %v", got, previous)
		}
	})
}

// #57。指定したブランチが今いるブランチなら、作業中のフォルダを解析したので、ブランチを空にする。
func TestAnalysisOfTheCurrentBranchShowsTheWorkingFolder(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newRepository(commitA)
		r.projects = []domain.Project{{ID: "p1", Dir: "/src/app", Branch: "main"}}
		r.branches = map[string]string{"main": ""}

		load := func(context.Context, string, []string, func(domain.Progress)) (*domain.Analysis, error) {
			return nil, fmt.Errorf("load: %w", domain.ErrNoGoMod)
		}
		u := startWorking(t, r, load, nil)

		if _, err := u.Start("p1"); err != nil {
			t.Fatal(err)
		}

		synctest.Wait()

		if got := progressOf(t, u, "p1"); got.State != domain.ProjectFailed || got.Branch != "" {
			t.Errorf("Progress() = %+v, want failed without a branch", got)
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

// PRJ-16。止めて終わらなかった解析は、次の起動で失敗と出し、もう一度解析できる。待っていただけの解析は失敗にしない。
func TestStoppedAnalysisIsFailedOnTheNextStartAndCanBeAnalyzedAgain(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newRepository(commitA)
		r.projects = []domain.Project{{ID: "p1", Dir: "/src/one"}, {ID: "p2", Dir: "/src/two"}}

		previous := time.Date(2026, time.December, 7, 14, 32, 0, 0, time.UTC)
		if err := r.SaveAnalysis("p1", &domain.Analysis{GoVersion: "1.23", Finished: previous}); err != nil {
			t.Fatal(err)
		}

		r.projects[0].Branch = "main"
		r.branches = map[string]string{"main": ""}

		stopWhileAnalyzing(t, r, "p1", "p2")

		next := restart(t, r)

		want := AnalysisRun{State: domain.ProjectFailed, Branch: "main", Previous: previous, Err: ErrStopped}
		if got := progressOf(t, next, "p1"); got != want {
			t.Errorf("Progress() of the stopped analysis = %+v, want %+v", got, want)
		}

		failed := []domain.ProjectState{domain.ProjectFailed, domain.ProjectNotAnalyzed}
		if got := listedStates(t, r, next); !slices.Equal(got, failed) {
			t.Errorf("List() on the next start = %v, want %v", got, failed)
		}

		work(t, next, nil)

		if _, err := next.Start("p1"); err != nil {
			t.Fatal(err)
		}

		synctest.Wait()

		analyzed := []domain.ProjectState{domain.ProjectAnalyzed, domain.ProjectNotAnalyzed}
		if got := listedStates(t, r, next); !slices.Equal(got, analyzed) {
			t.Errorf("List() after analyzing again = %v, want %v", got, analyzed)
		}

		if got := listedStates(t, r, restart(t, r)); !slices.Equal(got, analyzed) {
			t.Errorf("List() on the start after analyzing again = %v, want %v", got, analyzed)
		}
	})
}

// PRJ-16。止められずに終わった解析は、成功しても失敗しても、次の起動で止められた失敗としない。
func TestFinishedAnalysisIsNotFailedOnTheNextStart(t *testing.T) {
	t.Parallel()

	for name, c := range map[string]struct {
		loadErr error
		want    domain.ProjectState
	}{
		"analyzed": {nil, domain.ProjectAnalyzed},
		"failed":   {errors.New("go list failed"), domain.ProjectNotAnalyzed},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				r := newRepository(commitA)
				r.projects = []domain.Project{{ID: "p1", Dir: "/src/app"}}
				r.loadErr = c.loadErr
				u := startWorking(t, r, r.load, nil)

				if _, err := u.Start("p1"); err != nil {
					t.Fatal(err)
				}

				synctest.Wait()

				if got := progressOf(t, restart(t, r), "p1"); got.State != c.want {
					t.Errorf("Progress() on the next start = %+v, want %s", got, c.want)
				}
			})
		})
	}
}

// 印を置けなければ、解析せずに失敗とし、理由を知らせる。
func TestAnalysisFailsWhenItCannotBeMarked(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newRepository(commitA)
		r.projects = []domain.Project{{ID: "p1", Dir: "/src/app"}}
		r.markErr = errors.New("disk full")

		var reasons []error

		u := startWorking(t, r, r.load, func(_ string, err error) { reasons = append(reasons, err) })

		if _, err := u.Start("p1"); err != nil {
			t.Fatal(err)
		}

		synctest.Wait()

		if got := progressOf(t, u, "p1"); got.State != domain.ProjectFailed || r.loads != 0 {
			t.Errorf("Progress() = %+v after %d loads, want failed without loading", got, r.loads)
		}

		if len(reasons) != 1 || !errors.Is(reasons[0], r.markErr) {
			t.Errorf("reported %v, want %v once", reasons, r.markErr)
		}
	})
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

// PRJ-16。保存の直前の git の間に止めると、結果を保存せず、次の起動で失敗と出す。
func TestStoppedDuringTheLastGitIsFailedOnTheNextStart(t *testing.T) {
	t.Parallel()

	r := newRepository(commitA)
	r.projects = []domain.Project{{ID: "p1", Dir: "/src/app"}}

	ctx, cancel := context.WithCancel(t.Context())
	calls := 0
	git := r.git()
	git.Commit = func(ctx context.Context, dir string) string {
		calls++
		if calls == 2 {
			cancel()
		}

		return r.commit(ctx, dir)
	}

	u := NewAnalyzeUsecase(r, r.load, git, analyzer, r.now)
	if _, err := u.Start("p1"); err != nil {
		t.Fatal(err)
	}

	u.Work(ctx, func(id string, err error) { t.Errorf("reported %s: %v, want no failure for stopping", id, err) })

	if _, err := r.Analysis("p1"); err == nil {
		t.Error("Analysis() after stopping = saved, want not saved")
	}

	if got := progressOf(t, restart(t, r), "p1"); got.State != domain.ProjectFailed {
		t.Errorf("Progress() on the next start = %+v, want failed", got)
	}
}

// stopWhileAnalyzing は、ids の解析を順に頼み、最初の解析が終わる前に止める。
func stopWhileAnalyzing(t *testing.T, r *repository, ids ...string) {
	t.Helper()

	u := NewAnalyzeUsecase(r, newSteppedLoad(r).load, r.git(), analyzer, time.Now)
	stop := work(t, u, nil)

	for _, id := range ids {
		if _, err := u.Start(id); err != nil {
			t.Fatal(err)
		}
	}

	synctest.Wait()
	stop()
}

// restart は、同じ保存先で起動し直したときの AnalyzeUsecase を返す。
func restart(t *testing.T, r *repository) *AnalyzeUsecase {
	t.Helper()

	u := NewAnalyzeUsecase(r, r.load, r.git(), analyzer, time.Now)
	if err := u.RestoreStopped(); err != nil {
		t.Fatal(err)
	}

	return u
}

func listedStates(t *testing.T, r *repository, u *AnalyzeUsecase) []domain.ProjectState {
	t.Helper()

	summaries, err := NewProjectsUsecase(
		r,
		findGoModAtTop,
		ProjectGit{CheckRepository: inRepository},
		"",
		u,
	).List(t.Context())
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

func startedAgain(t *testing.T, u *AnalyzeUsecase, id string) AnalysisRun {
	t.Helper()

	run, err := u.Start(id)
	if err != nil {
		t.Fatal(err)
	}

	return run
}

var steps = []domain.Progress{
	{Stage: domain.StageReadFiles},
	{Stage: domain.StageFindFunctions, Files: 2},
	{Stage: domain.StageTraceCalls, Files: 2, Functions: 5},
	{Stage: domain.StageMatchTests, Files: 2, Functions: 5, Calls: 7},
}

type steppedLoad struct {
	r       *repository
	next    chan struct{}
	loads   int
	stopped bool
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
			s.stopped = true

			return nil, fmt.Errorf("load: %w", ctx.Err())
		}
	}

	return s.r.load(ctx, dir, skip, report)
}

func (s *steppedLoad) finish() {
	close(s.next)
}

func startWorking(t *testing.T, r *repository, load LoadFunc, failed func(id string, err error)) *AnalyzeUsecase {
	t.Helper()

	if failed == nil {
		failed = func(string, error) {}
	}

	u := NewAnalyzeUsecase(r, load, r.git(), analyzer, time.Now)
	work(t, u, failed)

	return u
}

// work は、u の Work を動かし、返す関数を呼ぶか、テストが終わると止めて、Work が戻るのを待つ。
func work(t *testing.T, u *AnalyzeUsecase, failed func(id string, err error)) func() {
	t.Helper()

	ctx, cancel := context.WithCancel(t.Context())

	var working sync.WaitGroup
	working.Go(func() { u.Work(ctx, failed) })

	stop := func() { cancel(); working.Wait() }
	t.Cleanup(stop)

	return stop
}
