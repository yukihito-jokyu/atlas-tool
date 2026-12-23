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
	// Digest は、確認したときの、ReviewPlace の Digest。今の Digest と違えば、確認した後に中身が変わっている（DIF-11）。
	Digest string
}

// MarkedIn は、scope で確認した印を、付けた順に返す。
func MarkedIn(marks []Mark, scope MarkScope) []Mark {
	found := []Mark{}

	for _, m := range marks {
		if m.Scope == scope {
			found = append(found, m)
		}
	}

	return found
}

// WithMark は、marks に mark を付けるか外したものを返す。印は Scope と FullName で見分け、外すときは Digest を見ない。
// 同じものを何度渡しても、同じ結果になる。付いている印を付け直しても、並びは変えない。marks は変えない。
func WithMark(marks []Mark, mark Mark, checked bool) []Mark {
	rest := slices.Clone(marks)
	i := slices.IndexFunc(rest, func(m Mark) bool { return m.Scope == mark.Scope && m.FullName == mark.FullName })

	switch {
	case !checked && i >= 0:
		return slices.Delete(rest, i, i+1)
	case checked && i >= 0:
		rest[i] = mark
	case checked:
		rest = append(rest, mark)
	}

	return rest
}
