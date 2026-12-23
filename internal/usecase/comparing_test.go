package usecase

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

const (
	tipMain  = "main-tip"
	tipWork  = "work-tip"
	tipOther = "other-tip"
	forked   = "fork"
	// treeEdited は、コミットしていない変更を入れた中身
	treeEdited = "edited-tree"
)

var lastCommit = time.Date(2026, time.December, 7, 14, 32, 0, 0, time.UTC)

// comparing は、main から分かれて b.go の B を変えた、work と other のブランチがあるリポジトリ。今いるのは work。
type comparing struct {
	*repository

	mu       sync.Mutex
	compared map[domain.ChangeEnd]*domain.Analysis
	branch   string
	head     string
	// currentErr は、今いるブランチがわからない理由。defaultErr は、既定のブランチがわからない理由。
	currentErr, defaultErr error
	// tips は、Tip が見つけるブランチのコミット。
	tips   map[string]string
	gitErr error
	files  []domain.ChangedFile
	// noFolder は、プロジェクトのフォルダがないコミット。
	noFolder string
	// loads は、解析したコミット。loadErrs は、コミットごとの解析の失敗。
	loads    []string
	loadErrs map[string]error
	missing  []domain.Missing
	dirty    bool
	// tree は、作業中の中身。forgotten は、写しを消したフォルダ。
	tree      string
	treeErr   error
	forgotten []string
}

// comparingTree は、comparing の作業中のフォルダ。
type comparingTree struct{ c *comparing }

func newComparing(t *testing.T) *comparing {
	t.Helper()

	r := newRepository(commitA)
	r.projects = []domain.Project{{ID: "p1", Dir: t.TempDir(), Skip: []string{"vendor/"}}}
	r.temp = t.TempDir()

	return &comparing{
		repository: r,
		compared:   map[domain.ChangeEnd]*domain.Analysis{domain.EndBefore: nil, domain.EndAfter: nil},
		branch:     "work",
		head:       tipWork,
		tree:       treeEdited,
		tips:       map[string]string{"main": tipMain, "develop": "develop-tip", "other": tipOther, "work": tipWork},
		loadErrs:   map[string]error{},
		files: []domain.ChangedFile{
			{
				Path:   "b.go",
				Status: domain.ChangeModified,
				Lines: []domain.LineChange{
					{Old: domain.LineRange{Start: 2, Count: 1}, New: domain.LineRange{Start: 2, Count: 1}},
				},
			},
		},
	}
}

func (c *comparing) Compared(_ string, end domain.ChangeEnd) (*domain.Analysis, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if a := c.compared[end]; a != nil {
		saved := *a

		return &saved, nil
	}

	return nil, fs.ErrNotExist
}

func (c *comparing) SaveCompared(_ string, end domain.ChangeEnd, analysis *domain.Analysis) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.compared[end] = analysis

	return nil
}

func (c *comparing) comparisonGit() ComparisonGit {
	return ComparisonGit{
		Current: func(context.Context, string) (string, error) {
			if c.currentErr != nil {
				return "", c.currentErr
			}

			return c.branch, nil
		},
		Default: func(context.Context, string) (string, error) {
			if c.defaultErr != nil {
				return "", c.defaultErr
			}

			return "main", nil
		},
		Head: func(context.Context, string, string) (string, error) { return c.head, nil },
		Tip: func(_ context.Context, _, branch string) (string, error) {
			if tip := c.tips[branch]; tip != "" {
				return tip, nil
			}

			return "", domain.ErrBranchNotFound
		},
		Branches: func(_ context.Context, _, base string) ([]domain.Branch, error) {
			return []domain.Branch{{Name: "counted against " + base}}, nil
		},
		Commits: func(context.Context, string, string, string) (int, time.Time, error) { return 3, lastCommit, nil },
		Changes: func(_ context.Context, _, base, head string) (domain.Changes, error) {
			from := forked
			if base != tipMain {
				from = "fork of " + base
			}

			return domain.Changes{From: from, To: head, Files: c.files}, c.gitErr
		},
		Diff: func(_ context.Context, _, base, head, path string) (domain.FileDiff, error) {
			if path != "b.go" {
				return domain.FileDiff{}, domain.ErrNotChanged
			}

			return domain.FileDiff{File: c.files[0], Hunks: []domain.DiffHunk{{Old: len(base), New: len(head)}}}, nil
		},
		Uncommitted: func(context.Context, string) (bool, error) { return c.dirty, nil },
		Export: func(_ context.Context, _, commit, into string) (string, error) {
			dir := filepath.Join(into, commit)
			if commit == c.noFolder {
				return dir, nil
			}

			return dir, os.Mkdir(dir, 0o700)
		},
		Worktree: comparingTree{c},
	}
}

func (w comparingTree) Take(context.Context, string) (domain.Snapshot, error) {
	if w.c.treeErr != nil {
		return domain.Snapshot{}, w.c.treeErr
	}

	return domain.Snapshot{Head: w.c.head, Tree: w.c.tree}, nil
}

func (w comparingTree) ChangesNow(context.Context, string) (domain.Changes, error) {
	return domain.Changes{From: w.c.head, To: w.c.tree, Files: w.c.files}, w.c.treeErr
}

func (w comparingTree) Changes(_ context.Context, _ string, taken domain.Snapshot) (domain.Changes, error) {
	return domain.Changes{From: taken.Head, To: taken.Tree, Files: w.c.files}, w.c.gitErr
}

func (comparingTree) Diff(_ context.Context, _ string, taken domain.Snapshot, _ string) (domain.FileDiff, error) {
	return domain.FileDiff{File: domain.ChangedFile{Path: taken.Head + ".." + taken.Tree}}, nil
}

func (comparingTree) Export(_ context.Context, _, tree, into string) (string, error) {
	dir := filepath.Join(into, "working "+tree)

	return dir, os.MkdirAll(dir, 0o700) //nolint:wrapcheck // テストの中だけで使う
}

func (w comparingTree) Forget(dir string) { w.c.forgotten = append(w.c.forgotten, dir) }

// load は、A が B を呼ぶコードの解析結果を返す。
func (c *comparing) load(
	ctx context.Context, dir string, _ domain.Scope, _ func(domain.Progress),
) (*domain.Analysis, error) {
	if ctx.Err() != nil {
		return nil, fmt.Errorf("load: %w", ctx.Err())
	}

	commit := filepath.Base(dir)
	c.loads = append(c.loads, commit)

	if err := c.loadErrs[commit]; err != nil {
		return nil, err
	}

	return codeOf(c.missing), nil
}

func codeOf(missing []domain.Missing) *domain.Analysis {
	return &domain.Analysis{
		Files: []domain.File{{Path: "a.go"}, {Path: "b.go"}},
		Functions: []domain.Function{
			{FullName: "app.A", Name: "A", File: "a.go", StartLine: 1, EndLine: 9},
			{FullName: "app.B", Name: "B", File: "b.go", StartLine: 1, EndLine: 9},
		},
		Calls:   []domain.Call{{Caller: "app.A", Callee: "app.B", File: "a.go", Line: 5, Kind: domain.CallDirect}},
		Missing: missing,
	}
}

func startComparing(t *testing.T, c *comparing, load LoadFunc, failed func(id string, err error)) *CompareUsecase {
	t.Helper()

	if failed == nil {
		failed = func(id string, err error) { t.Errorf("reported %s: %v, want no failure", id, err) }
	}

	u := NewCompareUsecase(c, load, c.comparisonGit(), analyzer, time.Now)
	ctx, cancel := context.WithCancel(t.Context())

	var working sync.WaitGroup
	working.Go(func() { u.Work(ctx, failed) })
	t.Cleanup(func() { cancel(); working.Wait() })

	return u
}

func startedComparison(t *testing.T, u *CompareUsecase) {
	t.Helper()

	got, err := u.Start(t.Context(), "p1", Selection{})
	if err != nil || got.State != domain.ProjectAnalyzing || got.Branch != "work" || got.Base != "main" {
		t.Fatalf("Start() = %+v, %v, want analyzing work against main", got, err)
	}
}

func comparison(t *testing.T, u *CompareUsecase) Comparison {
	t.Helper()

	return comparisonOf(t, u, Selection{})
}

func comparisonOf(t *testing.T, u *CompareUsecase, selected Selection) Comparison {
	t.Helper()

	got, err := u.Read(t.Context(), "p1", selected, 0)
	if err != nil {
		t.Fatal(err)
	}

	return got
}

// stuckLoad は、next を受け取るか止められるまで、解析を終えない。
type stuckLoad struct {
	c       *comparing
	next    chan struct{}
	started []string
	stopped []string
}

func (s *stuckLoad) load(
	ctx context.Context, dir string, scope domain.Scope, report func(domain.Progress),
) (*domain.Analysis, error) {
	commit := filepath.Base(dir)
	s.started = append(s.started, commit)

	select {
	case <-s.next:
		return s.c.load(ctx, dir, scope, report)
	case <-ctx.Done():
		// 止めても、後片付けに時間がかかることがある
		time.Sleep(time.Second)

		s.stopped = append(s.stopped, commit)

		return nil, fmt.Errorf("load: %w", ctx.Err())
	}
}

func newStuck(t *testing.T) (*comparing, *stuckLoad) {
	t.Helper()

	c := newComparing(t)

	return c, &stuckLoad{c: c, next: make(chan struct{})}
}
