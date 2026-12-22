package usecase

import (
	"errors"
	"fmt"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// DIF-01。選んだブランチと比べる先の結果を出す。比べる先だけを変えても、同じコミットのブランチの側は解析し直さない。
func TestComparisonOfSelectedBranches(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		c := newComparing(t)
		c.dirty = true
		u := startComparing(t, c, c.load, nil)

		for selected, base := range map[Selection]string{
			{Branch: "other"}:                  "main",
			{Branch: "other", Base: "develop"}: "develop",
		} {
			got := analyzedComparison(t, u, selected)
			if changed := got.Review.Changed; changed != 1 {
				t.Errorf("Read(%+v) changed %d functions, want 1", selected, changed)
			}

			// 未コミットの変更は、今いるブランチのものなので、ほかのブランチの結果には付けない
			got.Review = domain.ChangeReview{}

			want := Comparison{
				State: domain.ProjectAnalyzed, Branch: "other", Base: base, Commits: 3, Last: lastCommit,
				Compared: CommitPair{Base: base + "-tip", Head: tipOther}, Dir: c.projects[0].Dir,
			}
			if fmt.Sprint(got) != fmt.Sprint(want) {
				t.Errorf("Read(%+v) = %+v, want %+v", selected, got, want)
			}
		}

		slices.Sort(c.loads)

		if want := []string{forked, "fork of develop-tip", tipOther}; !slices.Equal(c.loads, want) {
			t.Errorf("analyzed %q, want each of %q once", c.loads, want)
		}
	})
}

// 今いるブランチは、名前で選んでも、選ばないときと同じに扱う。
func TestSelectingTheCurrentBranchIsTheSameAsNotSelecting(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		c := newComparing(t)
		c.dirty = true
		c.head = "only local"
		u := startComparing(t, c, c.load, nil)

		startedComparison(t, u)
		synctest.Wait()

		got := comparisonOf(t, u, Selection{Branch: "work", Base: "main"})
		if got.State != domain.ProjectAnalyzed || !got.Current || !got.Uncommitted ||
			fmt.Sprint(got) != fmt.Sprint(comparison(t, u)) {
			t.Errorf("Read() of the selected current branch = %+v, want the same as without a selection", got)
		}
	})
}

// 選んだものがなければ、どちらがないのかを見分ける。選んでいれば、今いるブランチも既定のブランチも要らない。
func TestComparisonTellsWhichSelectedBranchIsGone(t *testing.T) {
	t.Parallel()

	other := Selection{Branch: "other"}

	for name, tc := range map[string]struct {
		selected   Selection
		currentErr error
		defaultErr error
		want       error
	}{
		"no branch":          {selected: Selection{Branch: "gone"}, want: domain.ErrBranchGone},
		"no base":            {selected: Selection{Branch: "other", Base: "gone"}, want: domain.ErrBaseGone},
		"detached":           {currentErr: domain.ErrDetachedHead, want: domain.ErrDetachedHead},
		"no default":         {selected: other, defaultErr: domain.ErrNoDefaultBranch, want: domain.ErrNoDefaultBranch},
		"git broke":          {selected: other, currentErr: domain.ErrNoGit, want: domain.ErrNoGit},
		"selected, detached": {selected: Selection{Branch: "work"}, currentErr: domain.ErrDetachedHead},
		"selected both": {
			selected: Selection{Branch: "other", Base: "develop"}, defaultErr: domain.ErrNoDefaultBranch,
		},
	} {
		c := newComparing(t)
		c.currentErr, c.defaultErr = tc.currentErr, tc.defaultErr
		u := NewCompareUsecase(c, c.load, c.comparisonGit(), analyzer, time.Now)

		got := comparisonOf(t, u, tc.selected)
		if !errors.Is(got.Err, tc.want) || (tc.want == nil) != (got.State == domain.ProjectNotAnalyzed) || got.Current {
			t.Errorf("%s: Read(%+v) = %+v, want error %v", name, tc.selected, got, tc.want)
		}

		// 選び直せるように、選んだ名前は失敗しても返す
		if got.Branch != tc.selected.Branch || (tc.selected.Base != "" && got.Base != tc.selected.Base) {
			t.Errorf("%s: Read(%+v) = %s against %s, want the selected names", name, tc.selected, got.Branch, got.Base)
		}
	}
}

// 2 つのタブが別のブランチを見ていても、読むだけでは、相手の解析をやめない。
func TestReadingAnotherBranchDoesNotStopTheComparison(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		c, stuck := newStuck(t)
		u := startComparing(t, c, stuck.load, nil)

		startedComparison(t, u)
		synctest.Wait()

		if got := comparisonOf(t, u, Selection{Branch: "other"}); got.State != domain.ProjectNotAnalyzed {
			t.Errorf("Read() of another branch = %+v, want not analyzed", got)
		}

		// 名前が違っても、比べるコミットが同じなら、同じ解析を使う
		c.tips["same"], c.tips["trunk"] = tipWork, tipMain

		same := Selection{Branch: "same", Base: "trunk"}
		if got, err := u.Start(t.Context(), "p1", same); err != nil || got.State != domain.ProjectAnalyzing {
			t.Errorf("Start() of the same commits = %+v, %v, want analyzing", got, err)
		}

		close(stuck.next)
		synctest.Wait()

		if want := []string{forked, tipWork}; !slices.Equal(stuck.started, want) || len(stuck.stopped) != 0 {
			t.Errorf("started %q, stopped %q, want %q and none stopped", stuck.started, stuck.stopped, want)
		}
	})
}

// 今いるブランチや比べる先が見つからなくても、選び直せるように、候補を返す。
func TestBranchesToSelect(t *testing.T) {
	t.Parallel()

	list := func(current, base, baseHead string) BranchList {
		return BranchList{current, base, true, []domain.Branch{{Name: "counted against " + baseHead}}}
	}

	for name, tc := range map[string]struct {
		base       string
		currentErr error
		defaultErr error
		want       BranchList
	}{
		"default base":  {want: list("work", "main", tipMain)},
		"selected base": {base: "other", want: list("work", "other", tipOther)},
		"base is gone":  {base: "gone", want: list("work", "", "")},
		"no default":    {defaultErr: domain.ErrNoDefaultBranch, want: list("work", "", "")},
		"detached":      {currentErr: domain.ErrDetachedHead, want: list("", "main", tipMain)},
	} {
		c := newComparing(t)
		c.currentErr, c.defaultErr = tc.currentErr, tc.defaultErr
		u := NewCompareUsecase(c, c.load, c.comparisonGit(), analyzer, time.Now)

		if got, err := u.Branches(t.Context(), "p1", tc.base); err != nil || fmt.Sprint(got) != fmt.Sprint(tc.want) {
			t.Errorf("%s: Branches() = %+v, %v, want %+v", name, got, err, tc.want)
		}
	}

	c := newComparing(t)
	u := NewCompareUsecase(c, c.load, c.comparisonGit(), analyzer, time.Now)

	// GitHub から取得したフォルダは atlas だけが使うので、作業中の変更は選べない
	c.projects[0].URL = "https://github.com/example/app"

	if got, err := u.Branches(t.Context(), "p1", ""); err != nil || got.Worktree {
		t.Errorf("Branches() of a fetched project = %+v, %v, want no working tree", got, err)
	}

	if _, err := u.Branches(t.Context(), "p2", ""); !errors.Is(err, ErrProjectNotFound) {
		t.Errorf("Branches(p2) error = %v, want %v", err, ErrProjectNotFound)
	}

	c.currentErr = domain.ErrNoGit
	if _, err := u.Branches(t.Context(), "p1", ""); !errors.Is(err, domain.ErrNoGit) {
		t.Errorf("Branches() without git error = %v, want %v", err, domain.ErrNoGit)
	}
}

// analyzedComparison は、selected の解析を頼み、終わるのを待って、結果を返す。
func analyzedComparison(t *testing.T, u *CompareUsecase, selected Selection) Comparison {
	t.Helper()

	if got := comparisonOf(t, u, selected); got.State != domain.ProjectNotAnalyzed {
		t.Errorf("Read(%+v) before Start() = %+v, want not analyzed", selected, got)
	}

	if _, err := u.Start(t.Context(), "p1", selected); err != nil {
		t.Fatal(err)
	}

	synctest.Wait()

	return comparisonOf(t, u, selected)
}
