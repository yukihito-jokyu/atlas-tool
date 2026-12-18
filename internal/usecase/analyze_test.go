package usecase

import (
	"bytes"
	"context"
	"encoding/gob"
	"errors"
	"fmt"
	"io/fs"
	"reflect"
	"testing"
	"time"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

const (
	commitA  = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	commitB  = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	analyzer = "build-1"
)

func TestOpenUsesTheSavedAnalysisOfTheSameCommitAndCondition(t *testing.T) {
	t.Parallel()

	for name, skip := range map[string][]string{
		"skip":       {"vendor/", "testdata/"},
		"empty skip": {},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			r := newRepository(commitA)
			project := domain.Project{ID: "p1", Dir: "/src/app", Skip: skip}

			first := open(t, r, analyzer, project)
			second := open(t, r, analyzer, project)

			if r.loads != 1 {
				t.Errorf("analyzed %d times, want 1", r.loads)
			}

			if !reflect.DeepEqual(second.Functions, first.Functions) || second.Commit != commitA {
				t.Errorf("second Open() = %+v, want the saved %+v", second, first)
			}
		})
	}
}

func TestOpenAnalyzesAgainWhenTheCommitOrConditionChanges(t *testing.T) {
	t.Parallel()

	project := domain.Project{ID: "p1", Dir: "/src/app", Skip: []string{"vendor/"}}

	cases := map[string]func(r *repository, project domain.Project) (string, domain.Project){
		"commit": func(r *repository, project domain.Project) (string, domain.Project) {
			r.commits = []string{commitB}

			return analyzer, project
		},
		"skipped folders": func(_ *repository, project domain.Project) (string, domain.Project) {
			project.Skip = []string{"vendor/", "internal/db/"}

			return analyzer, project
		},
		"analyzer": func(_ *repository, project domain.Project) (string, domain.Project) {
			return "build-2", project
		},
		"uncommitted change": func(r *repository, project domain.Project) (string, domain.Project) {
			r.commits = []string{""}

			return analyzer, project
		},
		"unknown analyzer": func(_ *repository, project domain.Project) (string, domain.Project) {
			return "", project
		},
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			r := newRepository(commitA)
			open(t, r, analyzer, project)

			changedAnalyzer, changedProject := change(r, project)
			open(t, r, changedAnalyzer, changedProject)
			open(t, r, changedAnalyzer, changedProject)

			want := 2
			if r.commits[0] == "" || changedAnalyzer == "" {
				want = 3
			}

			if r.loads != want {
				t.Errorf("analyzed %d times, want %d", r.loads, want)
			}
		})
	}
}

func TestOpenDoesNotReuseAnAnalysisWhoseCommitChangedWhileAnalyzing(t *testing.T) {
	t.Parallel()

	r := newRepository(commitA, commitB)
	project := domain.Project{ID: "p1", Dir: "/src/app"}

	first := open(t, r, analyzer, project)
	if first.Commit != "" {
		t.Errorf("Commit = %q, want empty", first.Commit)
	}

	r.commits = []string{commitA}
	open(t, r, analyzer, project)

	if r.loads != 2 {
		t.Errorf("analyzed %d times, want 2", r.loads)
	}
}

func TestOpenAnalyzesAgainWhenTheResultMayDependOnTheMachine(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		missing    []domain.Missing
		unreadable []domain.Unreadable
		want       int
	}{
		"missing dependency": {
			missing: []domain.Missing{{Package: "example.com/lib", Command: "go mod download"}},
			want:    2,
		},
		"go list failed": {
			unreadable: []domain.Unreadable{{Package: "example.com/app/a", Reason: domain.ReasonList}},
			want:       2,
		},
		"type error": {
			unreadable: []domain.Unreadable{{Package: "example.com/app/a", Reason: domain.ReasonType}},
			want:       2,
		},
		"syntax error": {
			unreadable: []domain.Unreadable{{Package: "example.com/app/a", Reason: domain.ReasonSyntax}},
			want:       1,
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			r := newRepository(commitA)
			r.missing = c.missing
			r.unreadable = c.unreadable
			project := domain.Project{ID: "p1", Dir: "/src/app"}

			open(t, r, analyzer, project)
			open(t, r, analyzer, project)

			if r.loads != c.want {
				t.Errorf("analyzed %d times, want %d", r.loads, c.want)
			}
		})
	}
}

func TestOpenRecordsWhenTheAnalysisFinished(t *testing.T) {
	t.Parallel()

	r := newRepository(commitA)
	project := domain.Project{ID: "p1", Dir: "/src/app"}
	analyzed := r.clock

	if got := open(t, r, analyzer, project); !got.Finished.Equal(analyzed) {
		t.Errorf("Finished = %v, want %v", got.Finished, analyzed)
	}

	r.clock = analyzed.Add(time.Hour)
	if got := open(t, r, analyzer, project); !got.Finished.Equal(analyzed) {
		t.Errorf("Finished of the reused analysis = %v, want the first %v", got.Finished, analyzed)
	}

	r.commits = []string{commitB}
	if got := open(t, r, analyzer, project); !got.Finished.Equal(r.clock) {
		t.Errorf("Finished after analyzing again = %v, want %v", got.Finished, r.clock)
	}
}

func TestOpenKeepsTheSavedAnalysisWhenAnalysisFails(t *testing.T) {
	t.Parallel()

	r := newRepository(commitA)
	project := domain.Project{ID: "p1", Dir: "/src/app"}
	saved := open(t, r, analyzer, project)

	r.commits = []string{commitB}
	r.loadErr = errors.New("go list failed")

	u := NewAnalyzeUsecase(r, r.load, r.commit, analyzer, r.now)
	if _, err := u.Open(t.Context(), project); !errors.Is(err, r.loadErr) {
		t.Fatalf("Open() error = %v, want %v", err, r.loadErr)
	}

	got, err := r.Analysis(project.ID)
	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(got, saved) {
		t.Errorf("saved analysis = %+v, want the previous %+v", got, saved)
	}
}

func open(t *testing.T, r *repository, analyzer string, project domain.Project) *domain.Analysis {
	t.Helper()

	got, err := NewAnalyzeUsecase(r, r.load, r.commit, analyzer, r.now).Open(t.Context(), project)
	if err != nil {
		t.Fatal(err)
	}

	return got
}

// repository は、git、解析、保存の代わり。保存は gob を通し、本物と同じく空の slice を nil で読み戻す。
type repository struct {
	commits    []string
	missing    []domain.Missing
	unreadable []domain.Unreadable
	loadErr    error
	loads      int
	saved      map[string][]byte
	clock      time.Time
}

func newRepository(commits ...string) *repository {
	return &repository{
		commits: commits,
		saved:   map[string][]byte{},
		clock:   time.Date(2026, time.December, 7, 14, 32, 0, 0, time.UTC),
	}
}

func (r *repository) SaveAnalysis(id string, analysis *domain.Analysis) error {
	var b bytes.Buffer
	if err := gob.NewEncoder(&b).Encode(analysis); err != nil {
		return fmt.Errorf("encode: %w", err)
	}

	r.saved[id] = b.Bytes()

	return nil
}

func (r *repository) Analysis(id string) (*domain.Analysis, error) {
	b, ok := r.saved[id]
	if !ok {
		return nil, fs.ErrNotExist
	}

	var analysis domain.Analysis
	if err := gob.NewDecoder(bytes.NewReader(b)).Decode(&analysis); err != nil {
		return nil, fmt.Errorf("decode: %w", err)
	}

	return &analysis, nil
}

func (r *repository) commit(context.Context, string) string {
	c := r.commits[0]
	if len(r.commits) > 1 {
		r.commits = r.commits[1:]
	}

	return c
}

func (r *repository) load(_ context.Context, dir string, _ []string) (*domain.Analysis, error) {
	if r.loadErr != nil {
		return nil, r.loadErr
	}

	r.loads++

	return &domain.Analysis{
		Functions:  []domain.Function{{FullName: fmt.Sprintf("%s.main%d", dir, r.loads), Name: "main"}},
		Missing:    r.missing,
		Unreadable: r.unreadable,
	}, nil
}

func (r *repository) now() time.Time {
	return r.clock
}
