package main

import (
	"slices"
	"testing"
	"time"

	"github.com/yukihito-jokyu/atlas-tool/internal/adapter/git"
	"github.com/yukihito-jokyu/atlas-tool/internal/adapter/gosource"
	"github.com/yukihito-jokyu/atlas-tool/internal/adapter/store"
	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
	"github.com/yukihito-jokyu/atlas-tool/internal/usecase"
)

// コミットがまだないリポジトリでも、変更を 0 回として注意するファイルを出す。
func TestHotspotsOfARepositoryWithNoCommits(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	write(t, dir, "go.mod", "module example.com/app\n\ngo 1.23\n")
	write(t, dir, "main.go", "package main\n\nfunc main() {}\n")
	runGit(t, dir, "init", "-q", "-b", "main")

	saved := store.New(t.TempDir())
	projects := usecase.NewProjectsUsecase(
		saved,
		gosource.FindGoMod,
		usecase.ProjectGit{
			Clone:           git.Clone,
			CheckRepository: git.CheckRepository,
			ChangeCounts:    git.ChangeCounts,
		},
		"",
		usecase.ProjectRuns{},
	)

	id, err := projects.Add(t.Context(), dir, "", nil)
	if err != nil {
		t.Fatalf("Add() error = %v", err)
	}

	analyze := usecase.NewAnalyzeUsecase(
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
	if _, err := analyze.Open(t.Context(), domain.Project{ID: id, Dir: dir}, func(domain.Progress) {}); err != nil {
		t.Fatalf("Open() error = %v", err)
	}

	got, err := projects.Hotspots(t.Context(), id, time.Now().AddDate(0, 0, -90))
	if err != nil {
		t.Fatalf("Hotspots() error = %v", err)
	}

	want := []domain.Hotspot{{Path: "main.go"}}
	if !slices.Equal(got, want) {
		t.Errorf("Hotspots() = %+v, want %+v", got, want)
	}
}
