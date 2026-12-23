package usecase

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/synctest"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// DIF-07、DIF-08。読むだけでは解析を始めず、頼むと、分かれた時点と今のコミットを書き出して解析し、結果を出す。
func TestComparisonAnalyzesBothEndsOnceAndKeepsThem(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		c := newComparing(t)
		c.dirty = true
		u := startComparing(t, c, c.load, nil)

		got := comparison(t, u)
		if got.State != domain.ProjectNotAnalyzed || got.Branch != "work" || got.Base != "main" {
			t.Errorf("Read() before Start() = %+v, want work against main not analyzed", got)
		}

		// 2 回目は、保存した結果を使う
		for range 2 {
			startedComparison(t, u)
			synctest.Wait()

			got := comparison(t, u)
			if got.State != domain.ProjectAnalyzed || !got.Uncommitted || got.Review.Changed != 1 ||
				len(got.Review.Places) != 1 || got.Review.Places[0].FullName != "app.A" {
				t.Errorf("Read() = %+v, want A reached from the changed B, and uncommitted changes", got)
			}
		}

		if want := []string{forked, tipWork}; !slices.Equal(c.loads, want) {
			t.Errorf("analyzed %q, want %q", c.loads, want)
		}

		if left, err := os.ReadDir(c.temp); err != nil || len(left) != 0 {
			t.Errorf("temporary folders = %v, %v, want none", left, err)
		}
	})
}

// プロジェクトの解析結果が、同じコミットと条件のものなら、解析し直さない。新しいコミットを足すと、後のコードだけを解析する。
func TestComparisonReusesAnalysesOfTheSameCommit(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		c := newComparing(t)
		saved := codeOf(nil)
		saved.Commit = tipWork
		saved.Condition = domain.Condition{Skip: []string{"vendor/"}, Analyzer: analyzer}

		if err := c.SaveAnalysis("p1", saved); err != nil {
			t.Fatal(err)
		}

		u := startComparing(t, c, c.load, nil)

		startedComparison(t, u)
		synctest.Wait()

		// プロジェクトの解析結果が新しいものに替わっても、変更の確認は解析し直さない
		if err := c.SaveAnalysis("p1", codeOf(nil)); err != nil {
			t.Fatal(err)
		}

		if got := comparison(t, u); got.State != domain.ProjectAnalyzed {
			t.Errorf("Read() = %+v, want analyzed", got)
		}

		c.head = "next"

		if got := comparison(t, u); got.State != domain.ProjectNotAnalyzed {
			t.Errorf("Read() after a new commit = %+v, want not analyzed", got)
		}

		startedComparison(t, u)
		synctest.Wait()

		if want := []string{forked, "next"}; !slices.Equal(c.loads, want) {
			t.Errorf("analyzed %q, want %q", c.loads, want)
		}
	})
}

func TestComparisonIsNotAnalyzedWhenTheSkippedFoldersChange(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		c := newComparing(t)
		u := startComparing(t, c, c.load, nil)

		startedComparison(t, u)
		synctest.Wait()

		c.projects[0].Skip = []string{"internal/"}

		if got := comparison(t, u); got.State != domain.ProjectNotAnalyzed {
			t.Errorf("Read() = %+v, want not analyzed", got)
		}
	})
}

// 依存を取得できなかった結果も出す。もう一度頼んだときは、依存を取得した後かもしれないので、解析し直す（ANA-17）。
func TestComparisonWithMissingModulesIsShownAndAnalyzedAgainOnRequest(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		c := newComparing(t)
		c.missing = []domain.Missing{{Package: "example.com/lib"}}
		u := startComparing(t, c, c.load, nil)

		startedComparison(t, u)
		synctest.Wait()

		got := comparison(t, u)
		if got.State != domain.ProjectAnalyzed || !slices.Equal(got.Review.Missing, []string{"example.com/lib"}) {
			t.Errorf("Read() = %+v, want analyzed without example.com/lib", got)
		}

		c.missing = nil

		startedComparison(t, u)
		synctest.Wait()

		if got := comparison(t, u); len(c.loads) != 4 || len(got.Review.Missing) != 0 {
			t.Errorf("Read() after %q = %+v, want both ends analyzed again", c.loads, got)
		}
	})
}

// 既定のブランチにいるときや、Go のファイルを変えていないときは、解析しなくても 0 件とわかる。
func TestComparisonWithoutGoChangesNeedsNoAnalysis(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		c := newComparing(t)
		c.files = []domain.ChangedFile{{Path: "README.md", Status: domain.ChangeModified}}
		u := startComparing(t, c, c.load, nil)

		if got := comparison(t, u); got.State != domain.ProjectAnalyzed || got.Review.Changed != 0 {
			t.Errorf("Read() = %+v, want analyzed without changes", got)
		}

		startedComparison(t, u)
		synctest.Wait()

		if len(c.loads) != 0 {
			t.Errorf("loaded %q, want nothing", c.loads)
		}
	})
}

func TestComparisonTellsWhyItCannotCompare(t *testing.T) {
	t.Parallel()

	for _, want := range cannotCompare {
		c := newComparing(t)
		c.gitErr = fmt.Errorf("changes: %w", want)
		u := startComparing(t, c, c.load, nil)

		got := comparison(t, u)
		if got.State != domain.ProjectFailed || !errors.Is(got.Err, want) || got.Branch != "work" ||
			got.Base != "main" {
			t.Errorf("Read() = %+v, want failed because %v", got, want)
		}
	}

	c := newComparing(t)
	c.gitErr = errors.New("git broke")
	u := startComparing(t, c, c.load, nil)

	if got, err := u.Read(t.Context(), "p1", Selection{}, 0); !errors.Is(err, c.gitErr) {
		t.Errorf("Read() = %+v, %v, want the error itself", got, err)
	}

	if _, err := u.Start(t.Context(), "p2", Selection{}); !errors.Is(err, ErrProjectNotFound) {
		t.Errorf("Start(p2) error = %v, want %v", err, ErrProjectNotFound)
	}

	if _, err := u.Read(t.Context(), "p2", Selection{}, 0); !errors.Is(err, ErrProjectNotFound) {
		t.Errorf("Read(p2) error = %v, want %v", err, ErrProjectNotFound)
	}
}

// 失敗は、同じコミットの間だけ出し、もう一度頼むと解析し直す。
func TestFailedComparisonKeepsTheReasonUntilStartedAgain(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		c := newComparing(t)
		c.loadErrs[tipWork] = domain.ErrNoGo

		var reported []error

		u := startComparing(t, c, c.load, func(_ string, err error) { reported = append(reported, err) })

		startedComparison(t, u)
		synctest.Wait()

		if got := comparison(t, u); got.State != domain.ProjectFailed || !errors.Is(got.Err, domain.ErrNoGo) {
			t.Errorf("Read() = %+v, want failed because %v", got, domain.ErrNoGo)
		}

		if len(reported) != 1 || !errors.Is(reported[0], domain.ErrNoGo) {
			t.Errorf("reported %v, want %v once", reported, domain.ErrNoGo)
		}

		c.head = "next"

		if got := comparison(t, u); got.State != domain.ProjectNotAnalyzed {
			t.Errorf("Read() after a new commit = %+v, want not analyzed", got)
		}

		c.head = tipWork
		delete(c.loadErrs, tipWork)

		startedComparison(t, u)
		synctest.Wait()

		if got := comparison(t, u); got.State != domain.ProjectAnalyzed {
			t.Errorf("Read() after starting again = %+v, want analyzed", got)
		}
	})
}

// 失敗は、その時の解析しないフォルダとテストの設定のもの。設定を変えたら出さず、頼めば今の設定で解析し直す（ANA-17）。
func TestFailedComparisonIsForgottenWhenSettingsChange(t *testing.T) {
	t.Parallel()

	for name, change := range map[string]func(*domain.Project){
		"skip":       func(p *domain.Project) { p.Skip = nil },
		"skip tests": func(p *domain.Project) { p.SkipTests = true },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				c := newComparing(t)
				u := startComparing(t, c, failingWith(c, c.projects[0]), func(string, error) {})

				startedComparison(t, u)
				synctest.Wait()

				if got := comparison(t, u); got.State != domain.ProjectFailed {
					t.Fatalf("Read() = %+v, want failed", got)
				}

				change(&c.projects[0])

				if got := comparison(t, u); got.State != domain.ProjectNotAnalyzed {
					t.Errorf("Read() after changing the settings = %+v, want not analyzed", got)
				}

				startedComparison(t, u)
				synctest.Wait()

				if got := comparison(t, u); got.State != domain.ProjectAnalyzed {
					t.Errorf("Read() after starting with the new settings = %+v, want analyzed", got)
				}
			})
		})
	}
}

// 前のコードに Go のモジュールがなければ、空のコードから変えたものとする。後のコードにないときは、確かめるものがない。
func TestComparisonOfAnEndWithoutGo(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		noFolder string
		loadErrs map[string]error
		want     error
	}{
		"no module before": {loadErrs: map[string]error{forked: domain.ErrNoGoMod}},
		"no folder before": {noFolder: forked},
		"no module after":  {loadErrs: map[string]error{tipWork: domain.ErrNoGoMod}, want: domain.ErrNoGoMod},
		"no folder after":  {noFolder: tipWork, want: domain.ErrNoGoMod},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				c := newComparing(t)
				c.files = []domain.ChangedFile{
					{Path: "a.go", Status: domain.ChangeAdded},
					{Path: "b.go", Status: domain.ChangeAdded},
				}
				c.noFolder, c.loadErrs = tc.noFolder, tc.loadErrs
				u := startComparing(t, c, c.load, func(string, error) {})

				startedComparison(t, u)
				synctest.Wait()

				got := comparison(t, u)
				if !errors.Is(got.Err, tc.want) || (tc.want == nil) != (got.Review.Changed == 2) {
					t.Errorf("Read() = %+v, want error %v, or both functions added", got, tc.want)
				}
			})
		})
	}
}

// 1 つも読めなかった後のコードの結果を、0 件と出さない。
func TestComparisonFailsWhenNothingAfterIsReadable(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		c := newComparing(t)
		broken := domain.Unreadable{Package: "app", Reason: domain.ReasonSyntax, File: "a.go", Line: 3}
		empty := func(context.Context, string, domain.Scope, func(domain.Progress)) (*domain.Analysis, error) {
			return &domain.Analysis{Unreadable: []domain.Unreadable{broken}}, nil
		}
		u := startComparing(t, c, empty, func(string, error) {})

		startedComparison(t, u)
		synctest.Wait()

		want := []domain.UnreadableEnd{{Unreadable: broken, End: domain.EndAfter}}
		if got := comparison(t, u); !errors.Is(got.Err, domain.ErrNothingReadable) ||
			!slices.Equal(got.Review.Unreadable, want) {
			t.Errorf("Read() = %+v, want failed because %v with %+v", got, domain.ErrNothingReadable, want)
		}
	})
}

// 変える前のコードだけが読めないのは、ブランチで誤りを直したとき。失敗にせず、変えた後のコードで求める。
func TestComparisonUsesTheCodeAfterWhenNothingBeforeIsReadable(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		c := newComparing(t)
		broken := domain.Unreadable{Package: "app", Reason: domain.ReasonType}
		load := func(
			ctx context.Context, dir string, scope domain.Scope, report func(domain.Progress),
		) (*domain.Analysis, error) {
			if filepath.Base(dir) == forked {
				return &domain.Analysis{Unreadable: []domain.Unreadable{broken}}, nil
			}

			return c.load(ctx, dir, scope, report)
		}
		u := startComparing(t, c, load, nil)

		startedComparison(t, u)
		synctest.Wait()

		want := []domain.UnreadableEnd{{Unreadable: broken, End: domain.EndBefore}}
		if got := comparison(t, u); got.State != domain.ProjectAnalyzed || got.Review.Changed != 1 ||
			len(got.Review.Places) != 1 || !slices.Equal(got.Review.Unreadable, want) {
			t.Errorf("Read() = %+v, want A reached from the changed B, and %+v", got, want)
		}
	})
}

// failingWith は、project の今の条件で頼まれたときだけ失敗する LoadFunc を返す。
func failingWith(c *comparing, project domain.Project) LoadFunc {
	return func(
		ctx context.Context, dir string, scope domain.Scope, report func(domain.Progress),
	) (*domain.Analysis, error) {
		if slices.Equal(scope.Skip, project.Skip) && scope.SkipTests == project.SkipTests {
			return nil, domain.ErrNoGo
		}

		return c.load(ctx, dir, scope, report)
	}
}
