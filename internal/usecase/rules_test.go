package usecase

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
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

	got, err := NewRulesUsecase(newProjects(saved, home), parse.parse, formatRules).Rules(t.Context(), "shop-api")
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

	got, err := NewRulesUsecase(newProjects(saved, home), parse.parse, formatRules).Rules(t.Context(), "shop-api")
	if err != nil {
		t.Fatal(err)
	}

	if want := (Rules{Source: []byte("rule:\n"), Problems: problems}); !reflect.DeepEqual(got, want) {
		t.Errorf("Rules() = %+v, want %+v", got, want)
	}
}

// RUL-07。atlas.yml がないことは、書き方の誤りにせず、解析結果のパッケージから作った例を返す
func TestRulesTellsThereIsNoRuleFile(t *testing.T) {
	t.Parallel()

	saved, _ := rulesSaved(t)

	var written domain.RuleFile

	format := func(file domain.RuleFile) ([]byte, error) {
		written = file

		return []byte("example\n"), nil
	}

	got, err := NewRulesUsecase(newProjects(saved, home), (&fakeParse{}).parse, format).Rules(t.Context(), "shop-api")
	if !errors.Is(err, domain.ErrNoRuleFile) {
		t.Errorf("Rules() error = %v, want %v", err, domain.ErrNoRuleFile)
	}

	if want := (Rules{Example: []byte("example\n")}); !reflect.DeepEqual(got, want) {
		t.Errorf("Rules() = %+v, want %+v", got, want)
	}

	// 並べ方は domain の ExampleRuleFile で確かめる
	if want := domain.ExampleRuleFile(saved.analyses["shop-api"]); !reflect.DeepEqual(written, want) {
		t.Errorf("wrote %+v, want the example of the saved analysis %+v", written, want)
	}
}

// 例を書けなければ、atlas.yml がないことではなく、そのエラーを返す
func TestRulesFailsWhenTheExampleCannotBeWritten(t *testing.T) {
	t.Parallel()

	saved, _ := rulesSaved(t)
	broken := errors.New("broken")

	format := func(domain.RuleFile) ([]byte, error) { return nil, broken }

	_, err := NewRulesUsecase(newProjects(saved, home), (&fakeParse{}).parse, format).Rules(t.Context(), "shop-api")
	if !errors.Is(err, broken) || errors.Is(err, domain.ErrNoRuleFile) {
		t.Errorf("Rules() error = %v, want %v", err, broken)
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

				return fakeCommit{files: tc.files}, nil
			}}
			projects := NewProjectsUsecase(saved, findGoModAtTop, git, home, fakeRuns(nil))

			got, err := NewRulesUsecase(projects, (&fakeParse{}).parse, formatRules).Rules(t.Context(), "shop-api")
			if !errors.Is(err, tc.err) || string(got.Source) != tc.source {
				t.Errorf("Rules() = %q, %v, want %q, %v", got.Source, err, tc.source, tc.err)
			}
		})
	}
}

// ruleLinks は、リンクをたどる確かめの 1 つ。files の普通のファイルと、links のリンクを置いて、atlas.yml を読む。
type ruleLinks struct {
	name       string
	files      map[string]string
	links      map[string]string
	source     string
	unreadable UnreadableReason
	err        error
}

// atlas.yml のリンクは、作業中のフォルダでもコミットでも、同じ決まりでプロジェクトのフォルダの中だけをたどる。
// 読めなければ、理由を返す
func TestRulesFollowLinksTheSameWayInTheFolderAndTheCommit(t *testing.T) {
	t.Parallel()

	const rules = "rules: tests\n"

	conf := map[string]string{"conf/rules.yml": rules}

	tests := []ruleLinks{
		{"ファイルを指すリンク", conf, map[string]string{"atlas.yml": "conf/rules.yml"}, rules, "", nil},
		{
			"リンクのリンクと、途中のフォルダのリンクと ..", conf,
			map[string]string{"atlas.yml": "next.yml", "next.yml": "link/rules.yml", "link": "conf/../conf"},
			rules, "", nil,
		},
		{"フォルダの外を指すリンク", nil, map[string]string{"atlas.yml": "../atlas.yml"}, "", UnreadableOutside, nil},
		{"下へ入ってから外へ出るリンク", conf, map[string]string{"atlas.yml": "conf/../../atlas.yml"}, "", UnreadableOutside, nil},
		{"絶対パスを指すリンク", nil, map[string]string{"atlas.yml": "/etc/atlas.yml"}, "", UnreadableOutside, nil},
		{"輪になったリンク", nil, map[string]string{"atlas.yml": "a.yml", "a.yml": "atlas.yml"}, "", UnreadableLoop, nil},
		{"フォルダ", map[string]string{"atlas.yml/rules.yml": rules}, nil, "", UnreadableNotFile, nil},
		{"フォルダを指すリンク", conf, map[string]string{"atlas.yml": "conf"}, "", UnreadableNotFile, nil},
		{
			"大きすぎる",
			map[string]string{"atlas.yml": strings.Repeat("#", maxCodeSize+1)},
			nil,
			"", UnreadableTooLarge, nil,
		},
		{"指す先のないリンク", nil, map[string]string{"atlas.yml": "none.yml"}, "", "", domain.ErrNoRuleFile},
		// macOS の既定のように大文字と小文字を区別しないファイルシステムでも、コミットと同じく区別する
		{"名前の大文字と小文字が違う", map[string]string{"Atlas.yml": rules}, nil, "", "", domain.ErrNoRuleFile},
		{
			"ファイルの下を指すリンク",
			map[string]string{"rules.yml": rules},
			map[string]string{"atlas.yml": "rules.yml/atlas.yml"},
			"", "", domain.ErrNoRuleFile,
		},
	}
	for _, tc := range tests {
		for _, fromCommit := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s（コミットから: %v）", tc.name, fromCommit), func(t *testing.T) {
				t.Parallel()

				got, err := readLinkedRules(t, tc, fromCommit)
				if !errors.Is(err, tc.err) || string(got.Source) != tc.source || got.Unreadable != tc.unreadable {
					t.Errorf("Rules() = %q %q, %v, want %q %q, %v",
						got.Source, got.Unreadable, err, tc.source, tc.unreadable, tc.err)
				}
			})
		}
	}
}

func TestRulesNeedsASavedAnalysis(t *testing.T) {
	t.Parallel()

	saved, _ := rulesSaved(t)

	_, err := NewRulesUsecase(newProjects(saved, home), (&fakeParse{}).parse, formatRules).Rules(t.Context(), "new-api")
	if !errors.Is(err, ErrNotAnalyzed) {
		t.Errorf("Rules() error = %v, want %v", err, ErrNotAnalyzed)
	}
}

// readLinkedRules は、tc のファイルとリンクを、作業中のフォルダか、コミットに置いて、ルールを読む。
func readLinkedRules(t *testing.T, tc ruleLinks, fromCommit bool) (Rules, error) {
	t.Helper()

	saved, dir := rulesSaved(t)
	saved.analyses["shop-api"].FromCommit = fromCommit

	for name, content := range tc.files {
		writeFile(t, filepath.Join(dir, filepath.FromSlash(name)), content)
	}

	for name, target := range tc.links {
		if err := os.Symlink(filepath.FromSlash(target), filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}

	git := ProjectGit{OpenCommit: func(context.Context, string, string) (CommitFiles, error) {
		return fakeCommit{files: tc.files, links: tc.links}, nil
	}}
	projects := NewProjectsUsecase(saved, findGoModAtTop, git, home, fakeRuns(nil))

	return NewRulesUsecase(projects, (&fakeParse{}).parse, formatRules).Rules(t.Context(), "shop-api")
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

// formatRules は、atlasyml.Format の代わりに、決めた中身を返す。書き方は atlasyml で確かめる
func formatRules(domain.RuleFile) ([]byte, error) {
	return []byte("example\n"), nil
}

// fakeCommit は、コミットの代わりに、files の普通のファイルと、links のリンクを持つ。下にファイルのあるパスをフォルダとする
type fakeCommit struct {
	files map[string]string
	links map[string]string
}

func (c fakeCommit) Size(path string) (int64, bool) {
	content, ok := c.files[path]

	return int64(len(content)), ok
}

func (c fakeCommit) Read(path string) ([]byte, error) { return []byte(c.files[path]), nil }

func (c fakeCommit) Type(path string) (fs.FileMode, error) {
	if _, ok := c.files[path]; ok {
		return 0, nil
	}

	if _, ok := c.links[path]; ok {
		return fs.ModeSymlink, nil
	}

	for p := range c.files {
		if strings.HasPrefix(p, path+"/") {
			return fs.ModeDir, nil
		}
	}

	return 0, fs.ErrNotExist
}

func (c fakeCommit) Readlink(path string) (string, error) { return c.links[path], nil }

func (fakeCommit) Close() error { return nil }
