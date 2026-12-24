package usecase

import (
	"context"
	"errors"
	"fmt"
	"io/fs"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// ruleFileName は、ルールを書くファイル。リポジトリの一番上に置く（RUL-01）。
const ruleFileName = "atlas.yml"

// ParseRulesFunc は、atlas.yml の中身を読む。書き方が違えば、誤りを行の順に返し、RuleFile を空にする。
type ParseRulesFunc func(src []byte) (domain.RuleFile, []domain.RuleProblem)

// Rules は、構造のルールの画面に出すもの（RUL-01〜RUL-04、RUL-08）。
type Rules struct {
	// Source は、atlas.yml の中身。
	Source []byte
	// File は、atlas.yml に書いた層とルール。書き方が違えば空にする。
	File domain.RuleFile
	// Problems は、書き方の誤りで、行の順に並べる。1 つでもあれば、ルールを確かめず、Results を空にする。
	Problems []domain.RuleProblem
	// Results は、File の rules の順に並べた、ルールごとの結果。
	Results []domain.RuleResult
}

// RulesUsecase は、保存した解析結果が、atlas.yml のルールを守っているかを確かめる。
type RulesUsecase struct {
	projects *ProjectsUsecase
	parse    ParseRulesFunc
}

// NewRulesUsecase は、projects の保存した解析結果を、parse で読んだ atlas.yml で確かめる RulesUsecase を返す。
func NewRulesUsecase(projects *ProjectsUsecase, parse ParseRulesFunc) *RulesUsecase {
	return &RulesUsecase{projects: projects, parse: parse}
}

// Rules は、id のプロジェクトの atlas.yml を読み、保存した解析結果がそのルールを守っているかを返す。
// atlas.yml は、コードと同じく、解析したのと同じ中身（プロジェクトのフォルダか、解析したコミット）から読み、呼ぶたびに読み直す。
// 登録していなければ ErrProjectNotFound を、使える解析結果がなければ ErrNotAnalyzed を、
// atlas.yml がなければ domain.ErrNoRuleFile を返す。
func (u *RulesUsecase) Rules(ctx context.Context, id string) (Rules, error) {
	project, analysis, err := u.projects.savedProject(id)
	if err != nil {
		return Rules{}, fmt.Errorf("check rules of %s: %w", id, err)
	}

	source, err := u.projects.openSource(ctx, project, analysis)
	if err != nil {
		return Rules{}, fmt.Errorf("check rules of %s: %w", id, err)
	}
	defer source.close()

	src, _, err := source.read(ruleFileName)
	if errors.Is(err, fs.ErrNotExist) {
		return Rules{}, fmt.Errorf("check rules of %s: %w", id, domain.ErrNoRuleFile)
	}

	if err != nil {
		return Rules{}, fmt.Errorf("check rules of %s: %w", id, err)
	}

	file, problems := u.parse(src)
	if len(problems) > 0 {
		return Rules{Source: src, Problems: problems}, nil
	}

	return Rules{Source: src, File: file, Results: domain.CheckRules(analysis, file)}, nil
}
