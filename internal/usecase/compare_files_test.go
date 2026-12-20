package usecase

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// DIF-04。変更したファイルは解析しなくても読めるので、比べる 2 つのコミットは、解析する前から返す。
func TestComparisonTellsTheCommitsItCompares(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		c, stuck := newStuck(t)
		u := startComparing(t, c, stuck.load, func(string, error) {})
		want := CommitPair{Base: tipMain, Head: tipWork}

		check := func(state domain.ProjectState, want CommitPair) {
			t.Helper()

			if got := comparison(t, u); got.State != state || got.Compared != want {
				t.Errorf("Read() = %s comparing %+v, want %s comparing %+v", got.State, got.Compared, state, want)
			}
		}

		check(domain.ProjectNotAnalyzed, want)

		if got, err := u.Start(t.Context(), "p1", Selection{}); err != nil || got.Compared != want {
			t.Errorf("Start() = %+v, %v, want it to compare %+v", got, err, want)
		}

		synctest.Wait()
		check(domain.ProjectAnalyzing, want)

		// 解析できなくても、ファイルの変更は読める
		c.loadErrs[forked] = domain.ErrNoGo

		stuck.next <- struct{}{}

		synctest.Wait()
		check(domain.ProjectFailed, want)

		// 比べられなければ、ファイルの変更もわからない
		c.gitErr = domain.ErrNoMergeBase
		c.head = "next"

		check(domain.ProjectFailed, CommitPair{})

		if _, err := u.Start(t.Context(), "p1", Selection{}); err != nil {
			t.Fatal(err)
		}

		synctest.Wait()
		check(domain.ProjectFailed, CommitPair{})
	})
}

func TestChangedFilesAndDiffAreReadFromTheCommits(t *testing.T) {
	t.Parallel()

	c := newComparing(t)
	u := NewCompareUsecase(c, c.load, c.comparisonGit(), analyzer, time.Now)
	pair := CommitPair{Base: strings.Repeat("a", 40), Head: strings.Repeat("b", 64)}

	files, err := u.Files(t.Context(), "p1", pair)
	if err != nil || files.Err != nil || !reflect.DeepEqual(files.Files, c.files) {
		t.Errorf("Files() = %+v, %v, want %+v", files, err, c.files)
	}

	diff, err := u.Diff(t.Context(), "p1", pair, "b.go")
	if err != nil || diff.File.Path != "b.go" || diff.Hunks[0].Old != 40 || diff.Hunks[0].New != 64 {
		t.Errorf("Diff() = %+v, %v, want the diff of b.go between the commits", diff, err)
	}

	if _, err := u.Diff(t.Context(), "p1", pair, "a.go"); !errors.Is(err, domain.ErrNotChanged) {
		t.Errorf("Diff() of an unchanged file = %v, want %v", err, domain.ErrNotChanged)
	}

	for _, bad := range []CommitPair{
		{},
		{Base: "main", Head: pair.Head},
		{Base: pair.Base, Head: "--output=x"},
		{Base: pair.Base, Head: strings.Repeat("g", 40)},
		{Base: pair.Base[:38], Head: pair.Head},
	} {
		_, filesErr := u.Files(t.Context(), "p1", bad)
		_, diffErr := u.Diff(t.Context(), "p1", bad, "b.go")

		if !errors.Is(filesErr, ErrBadCommit) || !errors.Is(diffErr, ErrBadCommit) {
			t.Errorf("Files(%+v), Diff() = %v, %v, want %v", bad, filesErr, diffErr, ErrBadCommit)
		}
	}

	_, filesErr := u.Files(t.Context(), "gone", pair)
	_, diffErr := u.Diff(t.Context(), "gone", pair, "b.go")

	if !errors.Is(filesErr, ErrProjectNotFound) || !errors.Is(diffErr, ErrProjectNotFound) {
		t.Errorf("Files(), Diff() of an unknown project = %v, %v, want %v", filesErr, diffErr, ErrProjectNotFound)
	}

	c.gitErr = domain.ErrNoMergeBase

	if got, err := u.Files(t.Context(), "p1", pair); err != nil || !errors.Is(got.Err, domain.ErrNoMergeBase) {
		t.Errorf("Files() without a common ancestor = %+v, %v, want the reason", got, err)
	}

	c.gitErr = errors.New("git broke")

	if _, err := u.Files(t.Context(), "p1", pair); !errors.Is(err, c.gitErr) {
		t.Errorf("Files() = %v, want %v", err, c.gitErr)
	}
}
