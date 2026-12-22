package domain

import "slices"

// MarkScope は、確認した印をまとめる単位（DIF-11）。作業中の変更（DIF-02）は、どんな名前のブランチとも取り違えないよう、Worktree で分ける。
type MarkScope struct {
	// Branch は、確かめたブランチ。作業中の変更では今いるブランチで、ブランチにいなければ空。
	Branch   string
	Worktree bool
}

// Mark は、Scope の変更で、FullName の関数を確認したこと（DIF-10）。
type Mark struct {
	Scope    MarkScope
	FullName string
}

// MarkedIn は、scope で確認した関数の FullName を、付けた順に返す。
func MarkedIn(marks []Mark, scope MarkScope) []string {
	found := []string{}

	for _, m := range marks {
		if m.Scope == scope {
			found = append(found, m.FullName)
		}
	}

	return found
}

// WithMark は、marks に mark を付けるか外したものを返す。同じものを何度渡しても、同じ結果になる。付いている印を付け直しても、並びは変えない。marks は変えない。
func WithMark(marks []Mark, mark Mark, checked bool) []Mark {
	if checked && slices.Contains(marks, mark) {
		return slices.Clone(marks)
	}

	rest := slices.DeleteFunc(slices.Clone(marks), func(m Mark) bool { return m == mark })
	if checked {
		rest = append(rest, mark)
	}

	return rest
}
