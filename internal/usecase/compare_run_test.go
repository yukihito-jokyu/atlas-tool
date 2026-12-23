package usecase

import (
	"context"
	"errors"
	"os"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

func TestStartingTheSameComparisonAgainDoesNotRestartIt(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		c, stuck := newStuck(t)
		u := startComparing(t, c, stuck.load, nil)

		startedComparison(t, u)
		synctest.Wait()
		startedComparison(t, u)

		if got := comparison(t, u); got.State != domain.ProjectAnalyzing {
			t.Errorf("Read() = %+v, want analyzing", got)
		}

		close(stuck.next)
		synctest.Wait()

		if want := []string{forked, tipWork}; !slices.Equal(stuck.started, want) {
			t.Errorf("started %q, want %q", stuck.started, want)
		}
	})
}

// 解析の間にブランチが動いたら、前のコミットの解析をやめて、新しいコミットの解析を始める。
func TestStartingAfterTheBranchMovedStopsTheOldComparison(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		c, stuck := newStuck(t)
		u := startComparing(t, c, stuck.load, nil)

		startedComparison(t, u)

		stuck.next <- struct{}{}

		synctest.Wait()

		c.head = "next"

		if got := comparison(t, u); got.State != domain.ProjectNotAnalyzed {
			t.Errorf("Read() after the branch moved = %+v, want not analyzed", got)
		}

		startedComparison(t, u)
		time.Sleep(time.Minute)
		close(stuck.next)
		synctest.Wait()

		if got := comparison(t, u); got.State != domain.ProjectAnalyzed {
			t.Errorf("Read() = %+v, want analyzed", got)
		}

		if want := []string{forked, tipWork, "next"}; !slices.Equal(stuck.started, want) ||
			!slices.Equal(stuck.stopped, want[1:2]) {
			t.Errorf("started %q, stopped %q, want %q and the old one stopped", stuck.started, stuck.stopped, want)
		}
	})
}

// PRJ-12。外すときは、解析をやめ、後片付けが終わるまで待つ。待っているだけの解析は始めない。
func TestForgettingAComparisonWaitsForItToStop(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		c, stuck := newStuck(t)
		c.projects = append(c.projects, domain.Project{ID: "p2", Dir: t.TempDir()})
		u := startComparing(t, c, stuck.load, nil)

		startedComparison(t, u)
		synctest.Wait()

		if _, err := u.Start(t.Context(), "p2", Selection{}); err != nil {
			t.Fatal(err)
		}

		for _, id := range []string{"p2", "p1"} {
			if err := (ProjectRuns{Comparisons: u, AnalysisRuns: fakeRuns(nil)}).Forget(id); err != nil {
				t.Fatal(err)
			}
		}

		if left, err := os.ReadDir(c.temp); err != nil || len(left) != 0 || len(stuck.stopped) != 1 {
			t.Errorf("stopped %q with %v, %v left, want stopped and cleaned", stuck.stopped, left, err)
		}

		time.Sleep(time.Minute)

		if len(stuck.started) != 1 || c.compared[domain.EndBefore] != nil {
			t.Errorf("started %q, saved %v, want only the first one and nothing saved", stuck.started, c.compared)
		}

		if got := comparison(t, u); got.State != domain.ProjectNotAnalyzed {
			t.Errorf("Read() = %+v, want not analyzed", got)
		}
	})
}

// PRJ-16。止めると、書き出したファイルを消してから Work が戻り、失敗とは知らせない。
func TestStoppingAComparisonCleansUpBeforeWorkReturns(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		c, stuck := newStuck(t)
		u := NewCompareUsecase(c, stuck.load, c.comparisonGit(), analyzer, time.Now)
		startedComparison(t, u)

		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()

		u.Work(ctx, func(id string, err error) { t.Errorf("reported %s: %v, want no failure for stopping", id, err) })

		if left, err := os.ReadDir(c.temp); err != nil || len(left) != 0 || len(stuck.stopped) != 1 {
			t.Errorf("stopped %q with %v, %v left, want stopped and cleaned", stuck.stopped, left, err)
		}
	})
}

// プロジェクトの解析と、変更の前と後の解析は、同時に動かさない。待つ間は待っていると出し、待った時間を見込みに入れない（ANA-19）。
func TestOneAtATimeShowsTheWaitingAnalysis(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		c, stuck := newStuck(t)
		steps := newSteppedLoad(c.repository)
		load := OneAtATime(func(
			ctx context.Context, dir string, scope domain.Scope, report func(domain.Progress),
		) (*domain.Analysis, error) {
			if dir == c.projects[0].Dir {
				return steps.load(ctx, dir, scope, report)
			}

			return stuck.load(ctx, dir, scope, report)
		})
		comparisons := startComparing(t, c, load, nil)
		analyses := startWorking(t, c.repository, load, nil)

		startedComparison(t, comparisons)
		synctest.Wait()

		if _, err := analyses.Start("p1"); err != nil {
			t.Fatal(err)
		}

		synctest.Wait()

		if got := progressOf(t, analyses, "p1"); got.Progress.Stage != domain.StageWaiting || steps.loads != 0 {
			t.Errorf("Progress() = %+v after %d loads, want waiting", got, steps.loads)
		}

		time.Sleep(time.Hour)

		waited := time.Now()

		// 変更の前の解析が終わると、変更の後より先に、待っていた解析が動く
		stuck.next <- struct{}{}

		synctest.Wait()

		got := progressOf(t, analyses, "p1")
		if got.Progress.Stage != domain.StageReadFiles || !got.began.Equal(waited) || len(stuck.started) != 1 {
			t.Errorf("Progress() = %+v with %q started, want reading since %v", got, stuck.started, waited)
		}
	})
}

func TestOneAtATimeStopsWaitingWhenCanceled(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		release := make(chan struct{})
		load := OneAtATime(
			func(context.Context, string, domain.Scope, func(domain.Progress)) (*domain.Analysis, error) {
				<-release

				return &domain.Analysis{}, nil
			},
		)

		go load(t.Context(), "", domain.Scope{}, func(domain.Progress) {}) //nolint:errcheck // 枠をふさぐだけ

		synctest.Wait()

		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()

		_, err := load(ctx, "", domain.Scope{}, func(domain.Progress) {})
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("load() = %v, want %v", err, context.DeadlineExceeded)
		}

		close(release)
	})
}

// PRJ-12。ブランチを読んでいる間に一覧から外したら、解析を始めない。
func TestComparisonRemovedWhileReadingBranchesIsNotStarted(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		c := newComparing(t)
		source := c.comparisonGit()
		u := NewCompareUsecase(c, c.load, source, analyzer, time.Now)
		u.git.Current = func(context.Context, string) (string, error) {
			u.Forget("p1")

			c.projects = nil

			return "work", nil
		}

		if got, err := u.Start(t.Context(), "p1", Selection{}); !errors.Is(err, ErrProjectNotFound) {
			t.Errorf("Start() = %+v, %v, want %v", got, err, ErrProjectNotFound)
		}

		if len(u.waiting) != 0 {
			t.Errorf("waiting %d, want none", len(u.waiting))
		}
	})
}

// 止めた後に待っていた解析が残っても、外すのを待たせない。
func TestForgettingAWaitingComparisonAfterStoppingReturns(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		c, stuck := newStuck(t)
		c.projects = append(c.projects, domain.Project{ID: "p2", Dir: t.TempDir()})
		u := NewCompareUsecase(c, stuck.load, c.comparisonGit(), analyzer, time.Now)
		ctx, cancel := context.WithCancel(t.Context())

		startedComparison(t, u)

		if _, err := u.Start(t.Context(), "p2", Selection{}); err != nil {
			t.Fatal(err)
		}

		time.AfterFunc(time.Minute, cancel)
		u.Work(ctx, func(id string, err error) { t.Errorf("reported %s: %v, want no failure", id, err) })

		u.mu.Lock()
		left := u.current
		u.mu.Unlock()

		if left != nil {
			t.Fatalf("%s is still running after Work returned, so Forget never returns", left.project.ID)
		}

		u.Forget("p2")
	})
}
