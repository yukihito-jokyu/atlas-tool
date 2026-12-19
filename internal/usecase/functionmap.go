package usecase

import (
	"fmt"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// FunctionChoice は、関数の図で選ぶもの。Function が空なら、File の中で最も多くの関数から呼ばれている関数を選ぶ。
// File も空なら、プロジェクトの全体から選ぶ（MAP-14）。
type FunctionChoice struct {
	File string
	// Function は、関数の FullName。
	Function string
	// Line は、関数の始まる行。同じファイルの init のように、名前だけで決まらないものを見分ける。
	Line int
}

// FunctionView は、関数の図に描く、選んだ関数の前後（FUN-01）。
type FunctionView struct {
	// Map の Functions の初めが、選んだ関数。選んだものが解析結果になければ、空にする。
	Map domain.FunctionMap
	// Entries は、選んだ関数から届く入口（FUN-04）。Map に入れた段の先にあるものも入る。
	Entries []domain.Entry
}

// FunctionMap は、id のプロジェクトの保存した解析結果から、choice の関数の前後を返す。
// limit は、呼んでいる側をたどる段の上限で、0 ならすべてたどる（FUN-03）。
// 登録していなければ ErrProjectNotFound を、使える解析結果がなければ ErrNotAnalyzed を返す。
func (u *ProjectsUsecase) FunctionMap(id string, choice FunctionChoice, limit int) (FunctionView, error) {
	analysis, err := u.savedAnalysis(id)
	if err != nil {
		return FunctionView{}, fmt.Errorf("read function map of %s: %w", id, err)
	}

	selected, ok := choice.find(analysis)
	if !ok {
		return FunctionView{}, nil
	}

	return FunctionView{
		Map:     domain.FunctionMapOf(analysis, selected, limit),
		Entries: domain.ReachedEntries(analysis, []domain.Function{selected}),
	}, nil
}

func (c FunctionChoice) find(a *domain.Analysis) (domain.Function, bool) {
	if c.Function == "" {
		return domain.MostCalledFunction(a, c.File)
	}

	return domain.FindFunction(a, c.File, c.Function, c.Line)
}
