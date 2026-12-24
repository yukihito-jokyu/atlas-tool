package usecase

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// ruleFileName は、ルールを書くファイル。リポジトリの一番上に置く（RUL-01）。
const ruleFileName = "atlas.yml"

// リンクをたどる数の上限。Linux の 40 に合わせ、超えたら輪になったリンクとみなす
const maxLinks = 40

// UnreadableReason は、atlas.yml があるのに読めない理由。
type UnreadableReason string

const (
	// UnreadableOutside は、atlas.yml が、プロジェクトのフォルダの外か、絶対パスを指すリンクであること。
	UnreadableOutside UnreadableReason = "outside"
	// UnreadableLoop は、atlas.yml のリンクが輪になっていて、指す先にたどり着けないこと。
	UnreadableLoop UnreadableReason = "loop"
	// UnreadableNotFile は、atlas.yml が、フォルダやサブモジュールのような、普通のファイルでないものであること。
	UnreadableNotFile UnreadableReason = "not-file"
	// UnreadableTooLarge は、atlas.yml が maxCodeSize より大きいこと。
	UnreadableTooLarge UnreadableReason = "too-large"
)

var (
	errLinkOutside = errors.New("link points outside the project")
	errLinkLoop    = errors.New("too many links")
)

// ParseRulesFunc は、atlas.yml の中身を読む。書き方が違えば、誤りを行の順に返し、RuleFile を空にする。
type ParseRulesFunc func(src []byte) (domain.RuleFile, []domain.RuleProblem)

// FormatRulesFunc は、層とルールを、ParseRulesFunc で読み戻せる atlas.yml の中身に書く。
type FormatRulesFunc func(file domain.RuleFile) ([]byte, error)

// Rules は、構造のルールの画面に出すもの（RUL-01〜RUL-04、RUL-08）。
type Rules struct {
	// Unreadable は、atlas.yml があるのに読めない理由。読めたら空にし、読めなければほかを空にする。
	Unreadable UnreadableReason
	// Source は、atlas.yml の中身。
	Source []byte
	// File は、atlas.yml に書いた層とルール。書き方が違えば空にする。
	File domain.RuleFile
	// Problems は、書き方の誤りで、行の順に並べる。1 つでもあれば、ルールを確かめず、Results を空にする。
	Problems []domain.RuleProblem
	// Results は、File の rules の順に並べた、ルールごとの結果。
	Results []domain.RuleResult
	// Example は、atlas.yml がないときに、解析結果から作った atlas.yml の例（RUL-07）。あれば空にする。
	Example []byte
}

// RulesUsecase は、保存した解析結果が、atlas.yml のルールを守っているかを確かめる。
type RulesUsecase struct {
	projects *ProjectsUsecase
	parse    ParseRulesFunc
	format   FormatRulesFunc
}

// NewRulesUsecase は、projects の保存した解析結果を、parse で読んだ atlas.yml で確かめる RulesUsecase を返す。
// atlas.yml がないときに出す例は、format で書く。
func NewRulesUsecase(projects *ProjectsUsecase, parse ParseRulesFunc, format FormatRulesFunc) *RulesUsecase {
	return &RulesUsecase{projects: projects, parse: parse, format: format}
}

// Rules は、id のプロジェクトの atlas.yml を読み、保存した解析結果がそのルールを守っているかを返す。
// atlas.yml は、コードと同じく、解析したのと同じ中身（プロジェクトのフォルダか、解析したコミット）から読み、呼ぶたびに読み直す。
// 登録していなければ ErrProjectNotFound を、使える解析結果がなければ ErrNotAnalyzed を、
// atlas.yml がなければ、Example に例を入れて、domain.ErrNoRuleFile を返す。あるのに読めなければ、Unreadable に理由を入れて返す。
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

	src, unreadable, err := readRuleFile(source)

	switch {
	case errors.Is(err, fs.ErrNotExist):
		return u.missing(id, analysis)
	case err != nil:
		return Rules{}, fmt.Errorf("check rules of %s: %w", id, err)
	case unreadable != "":
		return Rules{Unreadable: unreadable}, nil
	}

	file, problems := u.parse(src)
	if len(problems) > 0 {
		return Rules{Source: src, Problems: problems}, nil
	}

	return Rules{Source: src, File: file, Results: domain.CheckRules(analysis, file)}, nil
}

// missing は、atlas.yml がないときに出す例を、analysis から作り、domain.ErrNoRuleFile とともに返す。
func (u *RulesUsecase) missing(id string, analysis *domain.Analysis) (Rules, error) {
	example, err := u.format(domain.ExampleRuleFile(analysis))
	if err != nil {
		return Rules{}, fmt.Errorf("check rules of %s: %w", id, err)
	}

	return Rules{Example: example}, fmt.Errorf("check rules of %s: %w", id, domain.ErrNoRuleFile)
}

// readRuleFile は、atlas.yml を、リンクをプロジェクトのフォルダの中だけでたどって読む。
// 作業中のフォルダとコミットで、同じ決まりでたどる。なければ fs.ErrNotExist を返す。
func readRuleFile(source codeSource) ([]byte, UnreadableReason, error) {
	if source.root != nil {
		found, err := hasExactName(source.root, ruleFileName)
		if err != nil {
			return nil, "", err
		}

		if !found {
			return nil, "", fmt.Errorf("%s: %w", ruleFileName, fs.ErrNotExist)
		}
	}

	name, mode, err := resolveLinks(source, ruleFileName)

	switch {
	case errors.Is(err, errLinkOutside):
		return nil, UnreadableOutside, nil
	case errors.Is(err, errLinkLoop):
		return nil, UnreadableLoop, nil
	case err != nil:
		return nil, "", err
	case !mode.IsRegular():
		return nil, UnreadableNotFile, nil
	}

	src, _, err := source.read(name)
	if errors.Is(err, ErrCodeTooLarge) {
		return nil, UnreadableTooLarge, nil
	}

	return src, "", err
}

// hasExactName は、root の一番上に name があるかを、大文字と小文字を区別して返す。
// macOS の既定のファイルシステムは区別しないので、Lstat では Atlas.yml も atlas.yml として見つかるが、
// コミットからは区別して読むので、それにそろえる。
func hasExactName(root *os.Root, name string) (bool, error) {
	top, err := root.Open(".")
	if err != nil {
		return false, fmt.Errorf("open the project folder: %w", err)
	}
	defer top.Close()

	names, err := top.Readdirnames(-1)
	if err != nil {
		return false, fmt.Errorf("list the project folder: %w", err)
	}

	return slices.Contains(names, name), nil
}

// resolveLinks は、name の途中と最後のリンクをたどった先のパスと、その種類を返す。
// os.Root と同じく、.. や指す先でプロジェクトのフォルダの外へ出るもの（出て戻るものも）と、絶対パスを指すものはたどらない。
// 途中のファイルの下を指すときは、ないものとする。
func resolveLinks(source codeSource, name string) (string, fs.FileMode, error) {
	walk := linkWalk{source: source, mode: fs.ModeDir}

	for rest := strings.Split(name, "/"); len(rest) > 0; {
		part := rest[0]
		rest = rest[1:]

		switch part {
		case "", ".":
		case "..":
			if len(walk.done) == 0 {
				return "", 0, errLinkOutside
			}

			walk.done, walk.mode = walk.done[:len(walk.done)-1], fs.ModeDir

		default:
			target, err := walk.enter(part, len(rest) > 0)
			if err != nil {
				return "", 0, err
			}

			rest = append(target, rest...)
		}
	}

	return path.Join(walk.done...), walk.mode, nil
}

// linkWalk は、resolveLinks がたどった、リンクでないフォルダと、最後の種類と、たどったリンクの数。
type linkWalk struct {
	source codeSource
	done   []string
	mode   fs.FileMode
	links  int
}

// enter は、part へ進む。part がリンクなら進まず、指す先を / で区切って返す。more は、part の下へさらに進むこと。
func (w *linkWalk) enter(part string, more bool) ([]string, error) {
	current := path.Join(path.Join(w.done...), part)

	found, err := w.source.typeOf(current)
	if err != nil {
		return nil, err
	}

	if found == fs.ModeSymlink {
		w.links++

		return linkTarget(w.source, current, w.links)
	}

	if found != fs.ModeDir && more {
		return nil, fmt.Errorf("%s is not a folder: %w", current, fs.ErrNotExist)
	}

	w.done, w.mode = append(w.done, part), found

	return nil, nil
}

// linkTarget は、links 個目にたどるリンク link の指す先を、/ で区切って返す。
func linkTarget(source codeSource, link string, links int) ([]string, error) {
	if links > maxLinks {
		return nil, errLinkLoop
	}

	target, err := source.readlink(link)
	if err != nil {
		return nil, err
	}

	if path.IsAbs(target) || filepath.IsAbs(filepath.FromSlash(target)) {
		return nil, errLinkOutside
	}

	return strings.Split(target, "/"), nil
}
