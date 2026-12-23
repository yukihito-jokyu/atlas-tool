package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/yukihito-jokyu/atlas-tool/internal/adapter/git"
	"github.com/yukihito-jokyu/atlas-tool/internal/adapter/gosource"
	"github.com/yukihito-jokyu/atlas-tool/internal/adapter/store"
	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
	"github.com/yukihito-jokyu/atlas-tool/internal/usecase"
)

// ANA-15: 作業の途中のリポジトリで、今いるブランチも、ほかのブランチも、リポジトリを変えずに解析する。
func TestAnalyzeKeepsTheWorkInProgress(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	write(t, dir, "go.mod", "module example.com/app\n\ngo 1.23\n")
	write(t, dir, "main.go", "package main\n\nfunc main() {}\n")
	runGit(t, dir, "init", "-q", "-b", "main")
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-q", "-m", "first")
	runGit(t, dir, "switch", "-q", "-c", "feature")
	write(t, dir, "feature.go", "package main\n\nfunc OnlyInFeature() {}\n")
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-q", "-m", "feature")
	runGit(t, dir, "switch", "-q", "main")
	write(t, dir, "main.go", "package main\n\nfunc main() {}\n\nfunc Stashed() {}\n")
	runGit(t, dir, "stash", "-q")
	write(t, dir, "main.go", "package main\n\nfunc main() {}\n\nfunc Uncommitted() {}\n")
	write(t, dir, "new.go", "package main\n\nfunc Untracked() {}\n")

	saved := store.New(t.TempDir())
	u := usecase.NewAnalyzeUsecase(
		saved,
		gosource.LoadWithProgress,
		usecase.Git{
			Commit: git.Commit,
			Branch: git.BranchCommit,
			Export: git.Export,
			Update: git.Update,
		},
		"test",
		time.Now,
	)

	for _, c := range []struct {
		branch string
		want   []string
		absent string
	}{
		{"", []string{"Uncommitted", "Untracked"}, "OnlyInFeature"},
		{"main", []string{"Uncommitted", "Untracked"}, "OnlyInFeature"},
		{"feature", []string{"OnlyInFeature"}, "Uncommitted"},
	} {
		before := repositoryState(t, dir)

		project := domain.Project{ID: "app-" + c.branch, Dir: dir, Branch: c.branch}

		analysis, err := u.Open(t.Context(), project, func(domain.Progress) {})
		if err != nil {
			t.Fatalf("branch %q: %v", c.branch, err)
		}

		if after := repositoryState(t, dir); after != before {
			t.Errorf("branch %q changed the repository\nbefore:\n%s\nafter:\n%s", c.branch, before, after)
		}

		names := functionNames(analysis)
		if slices.ContainsFunc(c.want, func(n string) bool { return !slices.Contains(names, n) }) ||
			slices.Contains(names, c.absent) || slices.Contains(names, "Stashed") {
			t.Errorf("branch %q: functions = %v, want %v and no %s or Stashed", c.branch, names, c.want, c.absent)
		}
	}

	if entries, err := os.ReadDir(saved.TempDir()); err != nil || len(entries) != 0 {
		t.Errorf("temporary folders = %v, %v, want them removed", entries, err)
	}
}

// ANA-24、ANA-17。git の外のフォルダは、git があってもなくても解析でき、コミットがないので、開くたびに解析し直す。
// 一時のフォルダがどこかのリポジトリの下にあっても、その外と見るよう、探すのを一時のフォルダで止める。
func TestAnalyzeFolderOutsideGit(t *testing.T) {
	goCommand, err := exec.LookPath("go")
	if err != nil {
		t.Fatal(err)
	}

	onlyGo := t.TempDir()
	if err := os.Symlink(goCommand, filepath.Join(onlyGo, "go")); err != nil {
		t.Fatal(err)
	}

	for name, path := range map[string]string{"with git": os.Getenv("PATH"), "without git": onlyGo} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			write(t, dir, "go.mod", "module example.com/app\n\ngo 1.23\n")
			write(t, dir, "main.go", "package main\n\nfunc main() {}\n")
			t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(dir))
			t.Setenv("PATH", path)

			if loads := openTwice(t, dir); loads != 2 {
				t.Errorf("analyzed %d times, want every time", loads)
			}
		})
	}
}

// SET-03。設定で解析しないフォルダとテストを変えて解析し直すと、同じコミットでも、結果から消える
func TestAnalyzeAgainFollowsTheProjectSettings(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	write(t, dir, "go.mod", "module example.com/app\n\ngo 1.23\n")
	write(t, dir, "main.go", "package main\n\nimport \"example.com/app/internal/db\"\n\nfunc main() { db.Open() }\n")
	write(t, dir, "main_test.go", "package main\n\nimport \"testing\"\n\nfunc TestMain(t *testing.T) { main() }\n")

	if err := os.MkdirAll(filepath.Join(dir, "internal", "db"), 0o700); err != nil {
		t.Fatal(err)
	}

	write(t, dir, filepath.Join("internal", "db", "db.go"), "package db\n\nfunc Open() {}\n")
	runGit(t, dir, "init", "-q", "-b", "main")
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-q", "-m", "first")

	saved := store.New(t.TempDir())

	project := domain.Project{ID: "app", Dir: dir, Skip: domain.DefaultSkippedFolders()}
	if err := saved.SaveProjects([]domain.Project{project}); err != nil {
		t.Fatal(err)
	}

	analyses := usecase.NewAnalyzeUsecase(saved, gosource.LoadWithProgress, usecase.Git{
		Commit: git.Commit, Branch: git.BranchCommit, Export: git.Export, Update: git.Update,
	}, "test", time.Now)
	projects := usecase.NewProjectsUsecase(saved, gosource.FindGoMod, usecase.ProjectGit{}, "", analyses)

	open := func() []string {
		t.Helper()

		list, err := saved.Projects()
		if err != nil {
			t.Fatal(err)
		}

		analysis, err := analyses.Open(t.Context(), list[0], func(domain.Progress) {})
		if err != nil {
			t.Fatal(err)
		}

		var files []string
		for _, f := range analysis.Files {
			files = append(files, f.Path)
		}

		return files
	}

	if got, want := open(), []string{"internal/db/db.go", "main.go", "main_test.go"}; !slices.Equal(got, want) {
		t.Fatalf("files before = %v, want %v", got, want)
	}

	settings := usecase.ProjectSettings{Skip: []string{"vendor/", "testdata/", "internal/db/"}, SkipTests: true}
	if err := projects.SaveSettings("app", settings); err != nil {
		t.Fatal(err)
	}

	if got, want := open(), []string{"main.go"}; !slices.Equal(got, want) {
		t.Errorf("files after = %v, want %v", got, want)
	}
}

// PRJ-18。設定でブランチを変えて解析し直すと、そのブランチの結果になる。HEAD がブランチでなくても、名前を入れたブランチを読む
func TestAnalyzeAgainFollowsTheBranchSetting(t *testing.T) {
	t.Parallel()

	repo := branchProject(t, "feature", "feature.go", "package main\n\nfunc OnlyInFeature() {}\n")

	analyzeOn := func(branch string, detach bool) ([]string, error) {
		t.Helper()

		if detach {
			runGit(t, repo.dir, "switch", "-q", "--detach", "main")
		}

		return repo.analyzeOn(t, branch)
	}

	mainFiles, featureFiles := []string{"main.go"}, []string{"feature.go", "main.go"}

	for _, c := range []struct {
		name, branch string
		detach       bool
		want         []string
	}{
		{"空なら作業中のフォルダ", "", false, mainFiles},
		{"ほかのブランチ", "feature", false, featureFiles},
		{"今いるブランチ", "main", false, mainFiles},
		{"HEAD がブランチでなく、空", "", true, mainFiles},
		{"HEAD がブランチでなく、ほかのブランチ", "feature", true, featureFiles},
	} {
		got, err := analyzeOn(c.branch, c.detach)
		if err != nil || !slices.Equal(got, c.want) {
			t.Errorf("%s: files = %v, %v, want %v", c.name, got, err, c.want)
		}

		// 作業中のフォルダは main なので、ほかのブランチのコードは、解析したコミットから読む
		if slices.Contains(c.want, "feature.go") {
			checkFeatureCode(t, c.name, repo.projects)
		}
	}

	if _, err := analyzeOn("gone", false); !errors.Is(err, domain.ErrBranchNotFound) {
		t.Errorf("missing branch: error = %v, want ErrBranchNotFound", err)
	}
}

// 大文字と小文字を区別しないファイルシステムでも、名前がちょうど同じブランチだけを解析する
func TestAnalyzeTakesOnlyTheExactBranchName(t *testing.T) {
	t.Parallel()

	repo := branchProject(t, "Release", "release.go", "package main\n\nfunc ReleaseMarker() {}\n")

	if files, err := repo.analyzeOn(t, "release"); !errors.Is(err, domain.ErrBranchNotFound) {
		t.Errorf("release: files = %v, %v, want ErrBranchNotFound", files, err)
	}
}

// プロジェクトのフォルダが、解析したブランチでは大文字と小文字だけが違う名前でも、コードと変更の回数を、解析したファイルと同じ場所から読む
func TestCodeOfTheCommitFindsTheRenamedFolder(t *testing.T) {
	t.Parallel()

	repo := branchProject(t, "feature", "feature.go", "package main\n")

	sub := filepath.Join(repo.dir, "Service")
	if err := os.Mkdir(sub, 0o700); err != nil {
		t.Fatal(err)
	}

	write(t, sub, "go.mod", "module example.com/service\n\ngo 1.23\n")
	write(t, sub, "service.go", "package service\n\nfunc OnMain() {}\n")
	runGit(t, repo.dir, "add", ".")
	runGit(t, repo.dir, "commit", "-q", "-m", "add Service")
	runGit(t, repo.dir, "switch", "-q", "-C", "feature", "main")
	runGit(t, repo.dir, "mv", "Service", "renaming")
	runGit(t, repo.dir, "mv", "renaming", "service")
	write(t, filepath.Join(repo.dir, "service"), "service.go", "package service\n\nfunc OnFeature() {}\n")
	runGit(t, repo.dir, "add", ".")
	runGit(t, repo.dir, "commit", "-q", "-m", "rename Service to service")
	runGit(t, repo.dir, "switch", "-q", "main")

	if err := repo.saved.SaveProjects([]domain.Project{{ID: "app", Dir: sub}}); err != nil {
		t.Fatal(err)
	}

	if files, err := repo.analyzeOn(t, "feature"); err != nil || !slices.Equal(files, []string{"service.go"}) {
		t.Fatalf("files = %v, %v, want service.go", files, err)
	}

	code, err := repo.projects.Code(t.Context(), "app", "service.go")
	if err != nil || len(code.Lines) != 3 {
		t.Errorf("Code(service.go) = %d lines, %v, want 3 lines", len(code.Lines), err)
	}

	found, err := repo.projects.SearchCode(t.Context(), "app", []string{"OnFeature"})
	if err != nil || found.Count != 1 || found.Unread != 0 {
		t.Errorf("SearchCode() = %+v, %v, want 1 hit", found, err)
	}

	since := time.Now().AddDate(-1, 0, 0)
	tip := strings.TrimSpace(runGit(t, repo.dir, "rev-parse", "feature"))

	atRoot, err := git.ChangeCounts(t.Context(), repo.dir, tip, since)
	if err != nil || atRoot["service/service.go"] == 0 {
		t.Fatalf("ChangeCounts() at the root = %v, %v, want service/service.go", atRoot, err)
	}

	hotspots, err := repo.projects.Hotspots(t.Context(), "app", since)
	if err != nil || len(hotspots) != 1 || hotspots[0].Changes != atRoot["service/service.go"] {
		t.Errorf("Hotspots() = %+v, %v, want service.go changed %d times", hotspots, err, atRoot["service/service.go"])
	}
}

// git replace で置き換えても、コードと検索は、解析したときと同じコミットの中身を読む
func TestCodeOfTheCommitIgnoresReplacements(t *testing.T) {
	t.Parallel()

	repo := branchProject(t, "feature", "feature.go", "package main\n\nfunc OnlyInFeature() {}\n")
	if _, err := repo.analyzeOn(t, "feature"); err != nil {
		t.Fatal(err)
	}

	runGit(t, repo.dir, "switch", "-q", "-c", "other")
	write(t, repo.dir, "feature.go", "package main\n\nfunc Replaced() {}\n")
	runGit(t, repo.dir, "add", ".")
	runGit(t, repo.dir, "commit", "-q", "-m", "replacement")
	runGit(t, repo.dir, "switch", "-q", "main")
	runGit(t, repo.dir, "replace", "feature", "other")

	checkFeatureCode(t, "replaced after the analysis", repo.projects)

	// 解析し直すときも、置き換えた先でなく、ブランチのコミットを書き出す
	if _, err := repo.analyzeOn(t, ""); err != nil {
		t.Fatal(err)
	}

	if _, err := repo.analyzeOn(t, "feature"); err != nil {
		t.Fatal(err)
	}

	result, err := repo.saved.Analysis("app")
	if err != nil {
		t.Fatal(err)
	}

	if names := functionNames(result); !slices.Contains(names, "OnlyInFeature") {
		t.Errorf("replaced before the analysis: functions = %v, want OnlyInFeature", names)
	}

	checkFeatureCode(t, "replaced before the analysis", repo.projects)
}

// コミットを開くところで取り消されたら、読めなかったとせず、取り消しのエラーを返す
func TestCodeOfTheCommitReturnsCancellation(t *testing.T) {
	t.Parallel()

	repo := branchProject(t, "feature", "feature.go", "package main\n\nfunc OnlyInFeature() {}\n")
	if _, err := repo.analyzeOn(t, "feature"); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	found, err := repo.projects.SearchCode(ctx, "app", []string{"OnlyInFeature"})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("SearchCode() = %+v, %v, want context.Canceled", found, err)
	}

	if _, err = repo.projects.Code(ctx, "app", "feature.go"); !errors.Is(err, context.Canceled) ||
		errors.Is(err, usecase.ErrCodeUnreadable) {
		t.Errorf("Code() error = %v, want context.Canceled only", err)
	}

	if _, err = repo.projects.Hotspots(ctx, "app", time.Now().AddDate(-1, 0, 0)); !errors.Is(err, context.Canceled) {
		t.Errorf("Hotspots() error = %v, want context.Canceled", err)
	}
}

// branchProject は、main と、main から file を足した branch があり、main にいるリポジトリを、app として登録する。
func branchProject(t *testing.T, branch, file, content string) branchRepo {
	t.Helper()

	dir := t.TempDir()
	write(t, dir, "go.mod", "module example.com/app\n\ngo 1.23\n")
	write(t, dir, "main.go", "package main\n\nfunc main() {}\n")
	runGit(t, dir, "init", "-q", "-b", "main")
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-q", "-m", "first")
	runGit(t, dir, "switch", "-q", "-c", branch)
	write(t, dir, file, content)
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-q", "-m", branch)
	runGit(t, dir, "switch", "-q", "main")

	saved := store.New(t.TempDir())
	if err := saved.SaveProjects([]domain.Project{{ID: "app", Dir: dir}}); err != nil {
		t.Fatal(err)
	}

	analyses := usecase.NewAnalyzeUsecase(saved, gosource.LoadWithProgress, usecase.Git{
		Commit: git.Commit, Branch: git.BranchCommit, Export: git.Export, Update: git.Update,
	}, "test", time.Now)
	projects := usecase.NewProjectsUsecase(
		saved, gosource.FindGoMod, usecase.ProjectGit{
			ChangeCounts: git.ChangeCounts,
			OpenCommit: func(ctx context.Context, dir, commit string) (usecase.CommitFiles, error) {
				return git.OpenCommit(ctx, dir, commit)
			},
		}, "", analyses,
	)

	return branchRepo{dir: dir, saved: saved, projects: projects, analyses: analyses}
}

type branchRepo struct {
	dir      string
	saved    *store.Store
	projects *usecase.ProjectsUsecase
	analyses *usecase.AnalyzeUsecase
}

// analyzeOn は、設定でブランチを branch にしてから解析し、結果のファイルを返す。
func (r branchRepo) analyzeOn(t *testing.T, branch string) ([]string, error) {
	t.Helper()

	settings := usecase.ProjectSettings{Branch: branch, Skip: domain.DefaultSkippedFolders()}
	if err := r.projects.SaveSettings("app", settings); err != nil {
		t.Fatal(err)
	}

	list, err := r.saved.Projects()
	if err != nil {
		t.Fatal(err)
	}

	analysis, err := r.analyses.Open(t.Context(), list[0], func(domain.Progress) {})
	if err != nil {
		return nil, err
	}

	files := make([]string, 0, len(analysis.Files))
	for _, f := range analysis.Files {
		files = append(files, f.Path)
	}

	return files, nil
}

func checkFeatureCode(t *testing.T, name string, projects *usecase.ProjectsUsecase) {
	t.Helper()

	code, err := projects.Code(t.Context(), "app", "feature.go")
	if err != nil || len(code.Lines) != 3 || code.Changed {
		t.Errorf(
			"%s: Code(feature.go) = %d lines, changed %v, %v, want 3 lines",
			name,
			len(code.Lines),
			code.Changed,
			err,
		)
	}

	found, err := projects.SearchCode(t.Context(), "app", []string{"OnlyInFeature"})
	if err != nil || found.Count != 1 || found.Unread != 0 {
		t.Errorf("%s: SearchCode() = %+v, %v, want 1 hit", name, found, err)
	}

	// 変更の回数も、作業中のフォルダの HEAD でなく、解析したコミットまでの履歴で数える
	hotspots, err := projects.Hotspots(t.Context(), "app", time.Now().AddDate(-1, 0, 0))
	if i := slices.IndexFunc(hotspots, func(h domain.Hotspot) bool { return h.Path == "feature.go" }); err != nil ||
		i < 0 || hotspots[i].Changes != 1 {
		t.Errorf("%s: Hotspots() = %+v, %v, want feature.go changed once", name, hotspots, err)
	}
}

// openTwice は、dir のプロジェクトを 2 回開き、解析した回数を返す。
func openTwice(t *testing.T, dir string) int {
	t.Helper()

	loads := 0
	load := func(
		ctx context.Context, dir string, scope domain.Scope, report func(domain.Progress),
	) (*domain.Analysis, error) {
		loads++

		return gosource.LoadWithProgress(ctx, dir, scope, report)
	}
	u := usecase.NewAnalyzeUsecase(store.New(t.TempDir()), load, usecase.Git{
		Commit: git.Commit, Branch: git.BranchCommit, Export: git.Export, Update: git.Update,
	}, "test", time.Now)

	for range 2 {
		analysis, err := u.Open(t.Context(), domain.Project{ID: "app", Dir: dir}, func(domain.Progress) {})
		if err != nil {
			t.Fatal(err)
		}

		if names := functionNames(analysis); !slices.Contains(names, "main") || analysis.Commit != "" {
			t.Errorf("Open() = functions %v, commit %q, want main and no commit", names, analysis.Commit)
		}
	}

	return loads
}

func functionNames(analysis *domain.Analysis) []string {
	names := make([]string, 0, len(analysis.Functions))
	for _, f := range analysis.Functions {
		names = append(names, f.Name)
	}

	return names
}

func repositoryState(t *testing.T, dir string) string {
	t.Helper()

	var b strings.Builder

	b.WriteString(
		runGit(t, dir, "--no-optional-locks", "status", "--porcelain=v2", "--branch", "--untracked-files=all"),
	)
	b.WriteString(runGit(t, dir, "rev-parse", "HEAD"))
	b.WriteString(runGit(t, dir, "stash", "list"))
	b.WriteString(runGit(t, dir, "--no-optional-locks", "diff"))

	return b.String()
}

func write(t *testing.T, dir, name, content string) {
	t.Helper()

	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()

	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = dir

	cmd.Env = append(os.Environ(),
		"GIT_CONFIG_GLOBAL="+os.DevNull,
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=atlas", "GIT_AUTHOR_EMAIL=atlas@example.com",
		"GIT_COMMITTER_NAME=atlas", "GIT_COMMITTER_EMAIL=atlas@example.com",
	)

	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}

	return string(out)
}
