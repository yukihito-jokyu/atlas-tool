package usecase

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// RUL-01、RUL-02。atlas.yml を読み、保存した解析結果を、読んだルールで確かめる
func TestRulesChecksTheSavedAnalysis(t *testing.T) {
	t.Parallel()

	saved, dir := rulesSaved(t)
	writeFile(t, filepath.Join(dir, "atlas.yml"), "rules: tests\n")

	rule := domain.Rule{Name: "tests", Kind: domain.RuleHasTest}
	parse := &fakeParse{file: domain.RuleFile{Rules: []domain.Rule{rule}}}

	got, err := NewRulesUsecase(newProjects(saved, home), parse.parse).Rules(t.Context(), "shop-api")
	if err != nil {
		t.Fatal(err)
	}

	want := Rules{
		Source: []byte("rules: tests\n"),
		File:   parse.file,
		Results: []domain.RuleResult{{
			Rule:       rule,
			Checked:    1,
			Violations: []domain.RuleViolation{{Package: domain.Package{Path: "m/order", Dir: "order"}}},
		}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Rules() = %+v, want %+v", got, want)
	}

	if string(parse.src) != "rules: tests\n" {
		t.Errorf("parsed %q, want the atlas.yml", parse.src)
	}
}

// RUL-08。書き方が違えば、誤りと中身を返し、ルールを確かめない
func TestRulesReturnsTheProblemsWithoutChecking(t *testing.T) {
	t.Parallel()

	saved, dir := rulesSaved(t)
	writeFile(t, filepath.Join(dir, "atlas.yml"), "rule:\n")

	problems := []domain.RuleProblem{{Line: 1, Reason: domain.RuleReasonUnknownKey, Key: "rule"}}
	parse := &fakeParse{problems: problems}

	got, err := NewRulesUsecase(newProjects(saved, home), parse.parse).Rules(t.Context(), "shop-api")
	if err != nil {
		t.Fatal(err)
	}

	if want := (Rules{Source: []byte("rule:\n"), Problems: problems}); !reflect.DeepEqual(got, want) {
		t.Errorf("Rules() = %+v, want %+v", got, want)
	}
}

// RUL-07。atlas.yml がないことは、書き方の誤りにしない
func TestRulesTellsThereIsNoRuleFile(t *testing.T) {
	t.Parallel()

	saved, _ := rulesSaved(t)
	parse := &fakeParse{}

	_, err := NewRulesUsecase(newProjects(saved, home), parse.parse).Rules(t.Context(), "shop-api")
	if !errors.Is(err, domain.ErrNoRuleFile) {
		t.Errorf("Rules() error = %v, want %v", err, domain.ErrNoRuleFile)
	}
}

// ブランチを書き出して解析した結果は、作業中のフォルダが別のブランチなので、atlas.yml もそのコミットから読む
func TestRulesReadsTheAnalyzedCommit(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		files  map[string]string
		source string
		err    error
	}{
		{"コミットの atlas.yml", map[string]string{"atlas.yml": "rules: commit\n"}, "rules: commit\n", nil},
		{"コミットにない", map[string]string{}, "", domain.ErrNoRuleFile},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			saved, dir := rulesSaved(t)
			writeFile(t, filepath.Join(dir, "atlas.yml"), "rules: folder\n")

			saved.analyses["shop-api"].FromCommit = true
			saved.analyses["shop-api"].Commit = "c1"

			git := ProjectGit{OpenCommit: func(_ context.Context, opened, commit string) (CommitFiles, error) {
				if opened != dir || commit != "c1" {
					t.Errorf("OpenCommit(%s, %s), want %s at c1", opened, commit, dir)
				}

				return fakeCommit(tc.files), nil
			}}
			projects := NewProjectsUsecase(saved, findGoModAtTop, git, home, fakeRuns(nil))

			got, err := NewRulesUsecase(projects, (&fakeParse{}).parse).Rules(t.Context(), "shop-api")
			if !errors.Is(err, tc.err) || string(got.Source) != tc.source {
				t.Errorf("Rules() = %q, %v, want %q, %v", got.Source, err, tc.source, tc.err)
			}
		})
	}
}

func TestRulesNeedsASavedAnalysis(t *testing.T) {
	t.Parallel()

	saved, _ := rulesSaved(t)

	_, err := NewRulesUsecase(newProjects(saved, home), (&fakeParse{}).parse).Rules(t.Context(), "new-api")
	if !errors.Is(err, ErrNotAnalyzed) {
		t.Errorf("Rules() error = %v, want %v", err, ErrNotAnalyzed)
	}
}

func rulesSaved(t *testing.T) (*savedProjects, string) {
	t.Helper()

	dir := t.TempDir()

	return &savedProjects{
		projects: []domain.Project{{ID: "shop-api", Dir: dir}, {ID: "new-api", Dir: dir}},
		analyses: map[string]*domain.Analysis{
			"shop-api": {
				Packages: []domain.Package{{Path: "m/order", Dir: "order"}},
				Files:    []domain.File{{Path: "order/order.go", Package: "m/order"}},
			},
		},
	}, dir
}

// fakeParse は、atlasyml.Parse の代わりに、読んだ中身を覚え、決めた答えを返す。読み方は atlasyml で確かめる
type fakeParse struct {
	file     domain.RuleFile
	problems []domain.RuleProblem
	src      []byte
}

func (p *fakeParse) parse(src []byte) (domain.RuleFile, []domain.RuleProblem) {
	p.src = src

	return p.file, p.problems
}

type fakeCommit map[string]string

func (c fakeCommit) Size(path string) (int64, bool) {
	content, ok := c[path]

	return int64(len(content)), ok
}

func (c fakeCommit) Read(path string) ([]byte, error) { return []byte(c[path]), nil }

func (fakeCommit) Close() error { return nil }
