package usecase

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// EntryChoice は、「入口から見る」で選ぶ入口。File が空なら、選んでいないとする。
type EntryChoice struct {
	Method string
	Path   string
	// File と Line は、登録を書いた場所。
	File string
	Line int
}

// EntryView は、「入口から見る」に出すもの（ENT-01〜ENT-07）。
type EntryView struct {
	// Entries は、メニューに出す入口。パス、メソッド、登録の場所の順に並べ、パスの決まらない入口は後ろに置く（ENT-01）。
	Entries []MenuEntry
	// Selected は、Entries の中の、選んだ入口の番号。選んだ入口が解析結果になければ -1 にする。
	Selected int
	Steps    []EntryStepView
	// Tests と Unsure は、選んだ入口を通しで確かめるテストと、確かめているかもしれないテスト（ENT-05）。
	Tests  []domain.Function
	Unsure []domain.Function
}

// MenuEntry は、メニューに出す入口と、受け付ける関数の宣言。宣言が解析結果になければ、HandlerFunction はゼロ値。
type MenuEntry struct {
	domain.Entry

	HandlerFunction domain.Function
}

// EntryStepView は、呼ばれる順の 1 行と、その関数の宣言。宣言が解析結果になければ、Function はゼロ値。
type EntryStepView struct {
	domain.EntryStep

	Function domain.Function
}

// Entry は、id のプロジェクトの保存した解析結果から、choice の入口から呼ばれる関数を、呼ばれる順に返す。
// choice を選んでいなければ、読む順番と同じく、呼ばれる関数のファイルが最も多い入口を選び、それもなければメニューの初めの入口を選ぶ。
// 登録していなければ ErrProjectNotFound を、使える解析結果がなければ ErrNotAnalyzed を返す。
func (u *ProjectsUsecase) Entry(id string, choice EntryChoice) (EntryView, error) {
	analysis, err := u.savedAnalysis(id)
	if err != nil {
		return EntryView{}, fmt.Errorf("read entry of %s: %w", id, err)
	}

	tests := domain.TestsOfEntries(analysis)
	slices.SortStableFunc(tests, func(x, y domain.EntryTests) int { return compareMenu(x.Entry, y.Entry) })

	byName := map[string]domain.Function{}
	for _, fn := range analysis.Functions {
		if _, ok := byName[fn.FullName]; !ok {
			byName[fn.FullName] = fn
		}
	}

	// 受け付ける関数は、呼ばれる順の行と同じく、登録の行で決める。init のリテラルで登録すれば、その init にする
	handlers := make([]domain.EntryStep, len(tests))
	for i, found := range tests {
		handlers[i] = domain.EntryStep{Function: found.Entry.Handler, File: found.Entry.File, Line: found.Entry.Line}
	}

	view := EntryView{Entries: make([]MenuEntry, 0, len(tests)), Selected: -1}
	for i, fn := range domain.FunctionsOfSteps(analysis, handlers) {
		view.Entries = append(view.Entries, MenuEntry{Entry: tests[i].Entry, HandlerFunction: fn})
	}

	if choice.File == "" {
		if widest, ok := domain.WidestEntry(analysis); ok {
			choice = EntryChoice{Method: widest.Method, Path: widest.Path, File: widest.File, Line: widest.Line}
		} else if len(view.Entries) > 0 {
			first := view.Entries[0]
			choice = EntryChoice{Method: first.Method, Path: first.Path, File: first.File, Line: first.Line}
		}
	}

	view.Selected = slices.IndexFunc(view.Entries, func(e MenuEntry) bool {
		return e.Method == choice.Method && e.Path == choice.Path && e.File == choice.File && e.Line == choice.Line
	})
	if view.Selected < 0 {
		return view, nil
	}

	steps := domain.EntrySteps(analysis, view.Entries[view.Selected].Entry)
	for i, fn := range domain.FunctionsOfSteps(analysis, steps) {
		view.Steps = append(view.Steps, EntryStepView{EntryStep: steps[i], Function: fn})
	}

	for _, name := range tests[view.Selected].Tests {
		view.Tests = append(view.Tests, byName[name])
	}

	for _, name := range tests[view.Selected].Unsure {
		view.Unsure = append(view.Unsure, byName[name])
	}

	return view, nil
}

func compareMenu(x, y domain.Entry) int {
	if isUnknown := x.Path == ""; isUnknown != (y.Path == "") {
		if isUnknown {
			return 1
		}

		return -1
	}

	return cmp.Or(
		cmp.Compare(x.Path, y.Path), cmp.Compare(x.Method, y.Method),
		cmp.Compare(x.File, y.File), cmp.Compare(x.Line, y.Line),
	)
}
