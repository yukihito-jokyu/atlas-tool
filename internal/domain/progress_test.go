package domain

import (
	"testing"
	"time"
)

// ANA-19。
func TestEstimate(t *testing.T) {
	t.Parallel()

	began := time.Date(2026, time.December, 7, 14, 31, 0, 0, time.UTC)
	tracing := began.Add(6 * time.Second)
	at := began.Add

	tests := []struct {
		name     string
		progress Progress
		tracing  time.Time
		now      time.Time
		want     Estimate
	}{
		{"待っている", Progress{Stage: StageWaiting}, time.Time{}, at(0), Estimate{}},
		{"読んでいる", Progress{Stage: StageReadFiles}, time.Time{}, at(5 * time.Second), Estimate{}},
		{"関数を見つけている", Progress{Stage: StageFindFunctions, Files: 900}, time.Time{}, at(6 * time.Second), Estimate{}},
		{
			"調べ始めた",
			Progress{Stage: StageTraceCalls, Files: 900, Functions: 10000},
			tracing, at(6 * time.Second),
			Estimate{Percent: 63, Remaining: 3500 * time.Millisecond},
		},
		{
			"調べている",
			Progress{Stage: StageTraceCalls, Files: 900, Functions: 10000},
			tracing, at(8 * time.Second),
			Estimate{Percent: 84, Remaining: 1500 * time.Millisecond},
		},
		{
			"対応づけている",
			Progress{Stage: StageMatchTests, Files: 900, Functions: 10000, Calls: 30000},
			tracing, at(9 * time.Second),
			Estimate{Percent: 94, Remaining: 500 * time.Millisecond},
		},
		{
			"見込んだ時刻を過ぎた",
			Progress{Stage: StageMatchTests, Files: 900, Functions: 10000, Calls: 30000},
			tracing, at(12 * time.Second),
			Estimate{Percent: 99, Remaining: 0},
		},
		{
			"見込んだ時間の倍かかった",
			Progress{Stage: StageMatchTests, Files: 900, Functions: 10000, Calls: 30000},
			tracing, at(14 * time.Second),
			Estimate{},
		},
		{
			"読むのが一瞬だった",
			Progress{Stage: StageTraceCalls, Files: 1},
			began, began,
			Estimate{Percent: 1, Remaining: 2 * time.Second},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := tt.progress.Estimate(began, tt.tracing, tt.now); got != tt.want {
				t.Errorf("Estimate() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestEstimateCountsDown(t *testing.T) {
	t.Parallel()

	began := time.Date(2026, time.December, 7, 14, 31, 0, 0, time.UTC)
	tracing := began.Add(10 * time.Second)
	progress := Progress{Stage: StageTraceCalls, Files: 2000, Functions: 25000}

	last := progress.Estimate(began, tracing, tracing)
	// 関数が 25000 なら 7.6 秒と見込むので、15 秒までは見積もりを出す
	for now := tracing; now.Before(tracing.Add(15 * time.Second)); now = now.Add(time.Second) {
		if now.Equal(tracing.Add(5 * time.Second)) {
			progress.Stage = StageMatchTests
		}

		got := progress.Estimate(began, tracing, now)
		if got.Remaining > last.Remaining || got.Percent < last.Percent {
			t.Fatalf("Estimate() at %v = %+v after %+v, want less time left and more done", now.Sub(began), got, last)
		}

		last = got
	}

	if last.Remaining != 0 || last.Percent != 99 {
		t.Errorf("Estimate() after the expected end = %+v, want 99%% and no time left", last)
	}

	if got := progress.Estimate(began, tracing, tracing.Add(time.Minute)); got != (Estimate{}) {
		t.Errorf("Estimate() long after the expected end = %+v, want none", got)
	}
}
