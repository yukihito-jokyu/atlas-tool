package usecase

import (
	"context"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// pacedLoad は、コミットを読むのに read、つながりを調べ始めてから終わるまでに trace をかける。
// 関数がないので、つながりを調べる時間は、どれも 2 秒と見込む。
type pacedLoad struct {
	c           *comparing
	read, trace time.Duration
}

func (p pacedLoad) load(
	ctx context.Context, dir string, scope domain.Scope, report func(domain.Progress),
) (*domain.Analysis, error) {
	if p.c.loadErrs[filepath.Base(dir)] != nil {
		return p.c.load(ctx, dir, scope, report)
	}

	for _, step := range []struct {
		stage domain.Stage
		takes time.Duration
	}{
		{domain.StageReadFiles, p.read}, {domain.StageTraceCalls, p.trace},
	} {
		report(domain.Progress{Stage: step.stage})

		select {
		case <-time.After(step.takes):
		case <-ctx.Done():
		}
	}

	return p.c.load(ctx, dir, scope, report)
}

// DIF-16。前と後の解析を合わせて 1 つの割合にし、残り時間は、後のつながりを調べ始めてから出す。
func TestComparisonShowsOneProgressForBothEnds(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		c := newComparing(t)
		u := startComparing(t, c, pacedLoad{c, 2 * time.Second, 2 * time.Second}.load, nil)

		startedComparison(t, u)

		before, after := domain.EndBefore, domain.EndAfter
		read, trace := domain.StageReadFiles, domain.StageTraceCalls

		for i, want := range []ComparisonProgress{
			{End: before, Stage: read},
			{End: before, Stage: trace, Percent: 37},
			{End: after, Last: true, Stage: read, Percent: 50},
			{
				End: after, Last: true, Stage: trace,
				Percent: 87, Remaining: time.Second,
			},
		} {
			wait := 2 * time.Second
			if i == 0 {
				wait = time.Second
			}

			if got := progressAfter(t, u, wait); got != want {
				t.Errorf("progress %d = %+v, want %+v", i, got, want)
			}
		}

		if got := progressAfter(t, u, 2*time.Second); got != (ComparisonProgress{}) {
			t.Errorf("progress after the analysis = %+v, want none", got)
		}
	})
}

// 見込んだ時刻を過ぎても、残り時間がわからないときとは分ける。見込みを大きく過ぎたら、割合も出さない。
func TestComparisonProgressPastTheExpectedEnd(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		c := newComparing(t)
		u := startComparing(t, c, pacedLoad{c, time.Second, 10 * time.Second}.load, nil)

		startedComparison(t, u)

		if got := progressAfter(t, u, 10*time.Second); got.Percent != 0 || got.End != domain.EndBefore {
			t.Errorf("progress long after the expected end = %+v, want no percent", got)
		}

		if got := progressAfter(t, u, 5*time.Second); got.Percent != 99 || got.Remaining != time.Second {
			t.Errorf("progress after the expected end = %+v, want 99%% and almost done", got)
		}

		if got := progressAfter(t, u, 5*time.Second); got.Percent != 0 || got.Remaining != 0 ||
			got.End != domain.EndAfter {
			t.Errorf("progress long after the expected end = %+v, want no percent", got)
		}
	})
}

// ANA-17。解析しなくてよい側は、割合に数えない。
func TestComparisonProgressSkipsTheEndItDoesNotAnalyze(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		saved domain.ChangeEnd
		want  domain.ChangeEnd
		gone  bool
	}{
		"before is saved":         {saved: domain.EndBefore, want: domain.EndAfter},
		"after is saved":          {saved: domain.EndAfter, want: domain.EndBefore},
		"before has no go module": {gone: true, want: domain.EndAfter},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				c := newComparing(t)

				if tc.gone {
					c.loadErrs[forked] = domain.ErrNoGoMod
				} else {
					saved := codeOf(nil)
					saved.Commit = map[domain.ChangeEnd]string{
						domain.EndBefore: forked, domain.EndAfter: tipWork,
					}[tc.saved]
					saved.Condition = domain.Condition{Skip: []string{"vendor/"}, Analyzer: analyzer}
					c.compared[tc.saved] = saved
				}

				u := startComparing(t, c, pacedLoad{c, 2 * time.Second, 2 * time.Second}.load, nil)

				startedComparison(t, u)

				want := ComparisonProgress{
					End: tc.want, Last: true, Stage: domain.StageTraceCalls,
					Percent: 75, Remaining: time.Second,
				}
				if got := progressAfter(t, u, 3*time.Second); got != want {
					t.Errorf("progress = %+v, want %+v", got, want)
				}
			})
		})
	}
}

// ほかの解析を待つ間は、待っていると出し、割合は戻さない。待った時間は、見込みに入れない。
func TestComparisonProgressWhileWaitingForAnotherAnalysis(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		c := newComparing(t)
		load := OneAtATime(pacedLoad{c, 2 * time.Second, 2 * time.Second}.load)
		other := func() {
			if _, err := load(t.Context(), t.TempDir(), domain.Scope{}, func(domain.Progress) {}); err != nil {
				t.Error(err)
			}
		}

		go other()

		synctest.Wait()

		u := startComparing(t, c, load, nil)
		startedComparison(t, u)

		if got := progressAfter(t, u, time.Second); got !=
			(ComparisonProgress{End: domain.EndBefore, Stage: domain.StageWaiting}) {
			t.Errorf("progress = %+v, want waiting", got)
		}

		time.Sleep(4 * time.Second)

		go other()

		// 前の側は 4 秒から 8 秒まで動き、その次に other が 12 秒まで動く
		want := ComparisonProgress{
			End: domain.EndAfter, Last: true, Stage: domain.StageWaiting, Percent: 50,
		}
		if got := progressAfter(t, u, 5*time.Second); got != want {
			t.Errorf("progress = %+v, want %+v", got, want)
		}

		want = ComparisonProgress{
			End: domain.EndAfter, Last: true, Stage: domain.StageTraceCalls,
			Percent: 87, Remaining: time.Second,
		}
		if got := progressAfter(t, u, 5*time.Second); got != want {
			t.Errorf("progress after waiting = %+v, want %+v", got, want)
		}
	})
}

// やめた解析の後片付けを待つ間も、待っていると出し、順番が来たら、差分を読む間も待っているとは出さない。
func TestComparisonProgressUntilItsTurn(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		c, stuck := newStuck(t)
		u := startComparing(t, c, stuck.load, nil)

		read := u.git.Changes
		u.git.Changes = func(ctx context.Context, dir, base, head string) (domain.Changes, error) {
			time.Sleep(2 * time.Second)

			return read(ctx, dir, base, head)
		}

		startedComparison(t, u)
		time.Sleep(3 * time.Second)

		started, err := u.Start(t.Context(), "p1", Selection{Branch: "other"})
		if err != nil || started.Progress.Stage != domain.StageWaiting {
			t.Errorf("Start() while the stopped one cleans up = %+v, %v, want waiting", started.Progress, err)
		}

		// 後片付けは 1 秒、差分は 2 秒かかる
		time.Sleep(2 * time.Second)

		want := ComparisonProgress{End: domain.EndBefore, Stage: domain.StageReadFiles}
		if got := comparisonOf(t, u, Selection{Branch: "other"}).Progress; got != want {
			t.Errorf("progress on its turn = %+v, want %+v", got, want)
		}
	})
}

// 前に動いているか待っている比較があるときだけ、待っていると出す。やめた解析の進み具合は、次の解析に残さない。
func TestComparisonProgressStartsOver(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		c := newComparing(t)
		c.projects = append(c.projects, domain.Project{ID: "p2", Dir: t.TempDir()})
		u := startComparing(t, c, pacedLoad{c, 2 * time.Second, 2 * time.Second}.load, nil)

		startedComparison(t, u)

		if got := progressAfter(t, u, 3*time.Second); got.Percent == 0 {
			t.Errorf("progress = %+v, want a percent", got)
		}

		behind, err := u.Start(t.Context(), "p2", Selection{})
		if err != nil || behind.Progress.Stage != domain.StageWaiting {
			t.Errorf("Start() behind another project = %+v, %v, want waiting", behind, err)
		}

		u.Forget("p2")

		started, err := u.Start(t.Context(), "p1", Selection{Branch: "other"})

		want := ComparisonProgress{End: domain.EndBefore, Stage: domain.StageWaiting}
		if err != nil || started.Progress != want {
			t.Errorf("Start() of another branch = %+v, %v, want %+v", started.Progress, err, want)
		}

		if got := comparison(t, u); got.State != domain.ProjectNotAnalyzed || got.Progress != (ComparisonProgress{}) {
			t.Errorf("Read() of the stopped branch = %+v, want no progress", got)
		}

		synctest.Wait()

		want.Stage = domain.StageReadFiles
		if got := comparisonOf(t, u, Selection{Branch: "other"}); got.Progress != want {
			t.Errorf("progress of another branch = %+v, want %+v", got.Progress, want)
		}
	})
}

// progressAfter は、wait だけ経った後の進み具合を、終わっていれば空を返す。
func progressAfter(t *testing.T, u *CompareUsecase, wait time.Duration) ComparisonProgress {
	t.Helper()

	time.Sleep(wait)
	synctest.Wait()

	return comparison(t, u).Progress
}
