package domain

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"
)

// ChangeReview は、変更で確かめる場所と、その数（DIF-07、DIF-08）。テストの関数は、Files のほかには入れない。
type ChangeReview struct {
	// Changed は、変更した関数の数。追加、削除、名前の変更も 1 つと数える。
	Changed int
	// Files は、差分のファイルごとの、変更した関数。テストの関数も、印を付けて入れる。
	Files []FileFunctions
	// Places は、影響する関数。変更した関数は入れない。並びは ImpactOfFunctions と同じ。
	Places []ReviewPlace
	// Deeper は、Places の段の上限より先で、影響を受ける関数の数。
	Deeper int
	// Entries は、変更した関数から届く入口。Places の段の上限より先にあるものも入れる。
	// 並びは ReachedEntries と同じで、前のコードにだけあるものを後ろに置く。
	Entries []ReviewEntry
	// Unread は、FunctionChanges の Unread。
	Unread []string
	// Unreadable は、読めなかったパッケージ。前のコードのもの、後のコードのもの、の順に並べる。
	Unreadable []UnreadableEnd
	// Missing は、前か後のコードで、取得できなかった依存のパッケージ。Path の順に並べる。
	Missing []string
	// ChangedFiles は、変わったファイルの数。GoFiles は、そのうち、前か後が Go のファイルの数。
	ChangedFiles int
	GoFiles      int
	// Tests は、流すテスト（DIF-12）。後のコードの、go test が名前で選べるテストの関数（IsTestEntry）のうち、
	// 変更したものと、変更した関数から届くもの。届くものは、段の上限で切らない。並びは、ファイル、行の順。
	Tests []Function
}

// UnreadableEnd は、変更の End の側のコードで、読めなかったパッケージ。
type UnreadableEnd struct {
	Unreadable

	End ChangeEnd
}

// ReviewPlace は、確かめる場所の 1 つの関数。
type ReviewPlace struct {
	Function

	Depth int
	// Tested は、名前でじかに呼ぶテストがあること（Tests）。
	Tested bool
	// Before は、ChangeImpact の Before。Calls が前のコードの行で、今は呼んでいないかもしれないこと。
	Before bool
	// Calls は、1 つ手前の段の関数を呼んでいる所。行の順に並べ、同じ行の同じ相手は 1 つにする。
	Calls []ReviewCall
	// Callees は、Calls で呼ぶ関数の番号を、小さい順に 1 つずつ並べたもの。Depth が 1 なら変更した関数の ID、ほかなら ChangeReview の Places の番号。
	// どれも Depth はこの関数より小さい。本体からテストのファイルへ移した関数は、前のコードの本体から呼んでいれば入る。
	Callees []int
	// Entries は、この関数が受け付ける入口の、ChangeReview の Entries の番号。
	Entries []int
	// Digest は、この関数と、前か後のコードで呼ぶ関数をたどって届く関数の、前と後の中身の指紋（DIF-11）。段に関係なくたどる。
	// どれかの中身が変わると変わり、届かない関数の変更と、行のずれでは変わらない。FullName が同じ関数は、同じ値にする。
	Digest string
}

// ReviewCall は、File の Line 行目で、Callee を呼ぶこと。Callee は ShortName。
type ReviewCall struct {
	File   string
	Line   int
	Callee string
}

// ReviewEntry は、届く入口。Before は、前のコードにだけある登録であること。
type ReviewEntry struct {
	Entry

	Before bool
}

// UnreadableAt は、変更の end の側の a で、読めなかったパッケージを返す。
func UnreadableAt(end ChangeEnd, a *Analysis) []UnreadableEnd {
	found := make([]UnreadableEnd, 0, len(a.Unreadable))
	for _, u := range a.Unreadable {
		found = append(found, UnreadableEnd{u, end})
	}

	return found
}

// Untested は、Places のうち、テストがない関数の数。
func (r ChangeReview) Untested() int {
	count := 0

	for _, place := range r.Places {
		if !place.Tested {
			count++
		}
	}

	return count
}

// HasGo は、変わったファイルに、前か後が Go のファイルがあるかを返す。なければ、ReviewOf はいつも 0 件になる。
func (c Changes) HasGo() bool {
	return c.goFiles() > 0
}

func (c Changes) goFiles() int {
	count := 0

	for _, file := range c.Files {
		if oldPath, newPath := goPaths(file); oldPath != "" || newPath != "" {
			count++
		}
	}

	return count
}

// ReviewOf は、changes で確かめる場所を返す。Places は limit の段までにし、0 ならすべてにする。
// before と after は、changes の From と To のコミットを、同じフォルダで解析したもの。
func ReviewOf(changes Changes, before, after *Analysis, limit int) ChangeReview {
	// 先にいくつあるかを数えるために、最後までたどってから limit で切る
	found := FunctionChangesOf(changes, before, after, 0)
	review := ChangeReview{
		Files:        functionsByFile(changes, found.Functions),
		Entries:      reviewEntries(before, after, found.Functions),
		Unread:       found.Unread,
		Unreadable:   slices.Concat(UnreadableAt(EndBefore, before), UnreadableAt(EndAfter, after)),
		ChangedFiles: len(changes.Files),
		GoFiles:      changes.goFiles(),
		Missing: pathsOf(
			slices.Concat(before.Missing, after.Missing),
			func(m Missing) string { return m.Package },
		),
	}

	for _, change := range found.Functions {
		if !cmp.Or(change.After, change.Before).IsTest() {
			review.Changed++
		}
	}

	handled := map[string][]int{}
	for i, entry := range review.Entries {
		handled[entry.Handler] = append(handled[entry.Handler], i)
	}

	olds, news := newReviewSide(before), newReviewSide(after)
	numbers := newReviewNumbers(found)

	for _, impact := range found.Impacts {
		switch {
		case impact.Target.IsTest():
		case limit > 0 && impact.Depth > limit:
			review.Deeper++
		default:
			side, tested := news, news
			if impact.Before {
				side = olds
			}

			if news.functions[impact.Target.FullName] == nil {
				tested = olds
			}

			numbers.places[impact.Target] = len(review.Places)
			review.Places = append(review.Places, ReviewPlace{
				Function: impact.Target,
				Depth:    impact.Depth,
				Tested:   tested.tests[impact.Target.FullName] != nil,
				Before:   impact.Before,
				Calls:    side.callsOf(impact.Links),
				// 呼ぶ関数は段が小さいので、もう places に入っている
				Callees: numbers.calleesOf(impact.Links, side),
				Entries: handled[impact.Target.FullName],
			})
		}
	}

	review.Tests = reviewTests(found, news)

	digests := newDigests(before, after)
	for i := range review.Places {
		review.Places[i].Digest = digests.of(review.Places[i].FullName)
	}

	return review
}

// digests は、ReviewPlace の Digest を、FullName ごとに求めるもの。
// 前と後のコードの呼び出しを合わせて、FullName をつなぐグラフにする。互いに呼び合う関数（強連結成分）は 1 つにまとめ、
// 呼ばれる側から順に、まとめた関数の中身と、呼ぶ先の Digest を重ねる。どの関数も 1 度ずつしか重ねない。
type digests struct {
	// before と after は、FullName ごとの関数の中身の指紋。init のように、同じ FullName の関数がいくつもある。
	before, after map[string][]string
	// callees は、FullName ごとの、前か後のコードで呼ぶ関数の FullName。ImpactOfFunctions がたどらない呼び出しは入れない。
	callees map[string][]string
	found   map[string]string
	// order、low、stack は、Tarjan の方法でたどるためのもの。order にあって found にない関数は、stack にある
	order, low map[string]int
	stack      []string
}

func newDigests(before, after *Analysis) *digests {
	d := &digests{
		before:  map[string][]string{},
		after:   map[string][]string{},
		callees: map[string][]string{},
		found:   map[string]string{},
		order:   map[string]int{},
		low:     map[string]int{},
	}

	d.add(before, d.before)
	d.add(after, d.after)

	return d
}

// add は、a の関数の中身の指紋を contents に、呼び出しを callees に足す。
func (d *digests) add(a *Analysis, contents map[string][]string) {
	functions := map[string][]Function{}
	for _, fn := range a.Functions {
		functions[fn.FullName] = append(functions[fn.FullName], fn)
		contents[fn.FullName] = append(contents[fn.FullName], fn.Digest)
	}

	for _, call := range a.Calls {
		followed := func(callee Function) bool { return isFollowed(call, callee) }
		if functions[call.Caller] != nil && slices.ContainsFunc(functions[call.Callee], followed) {
			d.callees[call.Caller] = append(d.callees[call.Caller], call.Callee)
		}
	}
}

// of は、name の Digest を返す。
func (d *digests) of(name string) string {
	if _, seen := d.order[name]; !seen {
		d.visit(name)
	}

	return d.found[name]
}

func (d *digests) visit(name string) {
	d.order[name], d.low[name] = len(d.order), len(d.order)
	d.stack = append(d.stack, name)

	for _, callee := range d.callees[name] {
		if _, seen := d.order[callee]; !seen {
			d.visit(callee)

			d.low[name] = min(d.low[name], d.low[callee])
		} else if _, done := d.found[callee]; !done {
			d.low[name] = min(d.low[name], d.order[callee])
		}
	}

	if d.low[name] == d.order[name] {
		d.seal(name)
	}
}

// seal は、stack の name から上を、互いに呼び合う関数として 1 つにまとめ、その Digest を求める。
func (d *digests) seal(name string) {
	i := len(d.stack) - 1
	for d.stack[i] != name {
		i--
	}

	group := d.stack[i:]
	d.stack = d.stack[:i]

	var contents, callees []string

	for _, member := range group {
		contents = append(contents, d.contentOf(member))

		for _, callee := range d.callees[member] {
			if digest, done := d.found[callee]; done {
				callees = append(callees, digest)
			}
		}
	}

	// ファイルの並びで順が変わらないよう、指紋で並べる
	slices.Sort(contents)
	slices.Sort(callees)

	digest := digestOf(append([]string{digestOf(contents...)}, slices.Compact(callees)...)...)
	for _, member := range group {
		d.found[member] = digest
	}
}

// contentOf は、name の関数の、前と後の中身を合わせた指紋を返す。
func (d *digests) contentOf(name string) string {
	before, after := slices.Sorted(slices.Values(d.before[name])), slices.Sorted(slices.Values(d.after[name]))

	return digestOf(digestOf(before...), digestOf(after...))
}

func digestOf(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\n")))

	return hex.EncodeToString(sum[:])
}

// reviewTests は、found のうち、後のコードにある、テストの関数を返す。
func reviewTests(found FunctionChanges, news reviewSide) []Function {
	var tests []Function

	for _, change := range found.Functions {
		if change.After != nil && change.After.IsTestEntry() {
			tests = append(tests, *change.After)
		}
	}

	for _, impact := range found.Impacts {
		// 前のコードでだけ届くテストも、後のコードにあれば流す。消した関数を呼んだままで、通らないかもしれない
		if fn := news.functions[impact.Target.FullName]; fn != nil && fn.IsTestEntry() {
			tests = append(tests, *fn)
		}
	}

	slices.SortFunc(tests, func(x, y Function) int {
		return cmp.Or(
			cmp.Compare(x.File, y.File),
			cmp.Compare(x.StartLine, y.StartLine),
			cmp.Compare(x.FullName, y.FullName),
		)
	})

	return slices.CompactFunc(tests, func(x, y Function) bool { return x.FullName == y.FullName })
}

// reviewEntries は、後のコードで届く入口と、前のコードでだけ届く入口を返す。
// 前のコードの入口が後のコードにも登録してあれば、後のものにする。
func reviewEntries(before, after *Analysis, changed []FunctionChange) []ReviewEntry {
	var olds, news []Function

	for _, change := range changed {
		if change.Before != nil {
			olds = append(olds, *change.Before)
		}

		if change.After != nil {
			news = append(news, *change.After)
		}
	}

	current := ReachedEntries(after, news)

	var gone []ReviewEntry

	for _, old := range ReachedEntries(before, olds) {
		isSame := func(e Entry) bool { return isSameEntry(old, e) }
		if slices.ContainsFunc(current, isSame) {
			continue
		}

		if i := slices.IndexFunc(after.Entries, isSame); i >= 0 {
			current = append(current, after.Entries[i])
		} else {
			gone = append(gone, ReviewEntry{old, true})
		}
	}

	slices.SortStableFunc(current, compareEntries)

	entries := make([]ReviewEntry, 0, len(current)+len(gone))
	for _, entry := range current {
		entries = append(entries, ReviewEntry{entry, false})
	}

	return append(entries, gone...)
}

// isSameEntry は、x と y が、利用者から見て同じ入口かを返す。登録の行と受け付ける関数は、変えても同じ入口とする。
// パスを読み取れない入口どうしは、受け付ける関数で見分ける。
func isSameEntry(x, y Entry) bool {
	return x.Method == y.Method && x.Path == y.Path && (x.Path != "" || x.Handler == y.Handler)
}

// reviewSide は、前か後のコードから、名前で探すもの。
type reviewSide struct {
	functions map[string]*Function
	tests     map[string][]string
}

func newReviewSide(a *Analysis) reviewSide {
	functions := make(map[string]*Function, len(a.Functions))
	for i := range a.Functions {
		functions[a.Functions[i].FullName] = &a.Functions[i]
	}

	return reviewSide{functions, Tests(a)}
}

func (s reviewSide) callsOf(links []Call) []ReviewCall {
	calls := make([]ReviewCall, 0, len(links))
	for _, link := range links {
		calls = append(calls, ReviewCall{link.File, link.Line, s.functions[link.Callee].ShortName()})
	}

	slices.SortFunc(calls, func(x, y ReviewCall) int {
		return cmp.Or(cmp.Compare(x.Line, y.Line), cmp.Compare(x.Callee, y.Callee))
	})

	return slices.Compact(calls)
}

func pathsOf[T any](items []T, path func(T) string) []string {
	paths := make([]string, 0, len(items))
	for _, item := range items {
		paths = append(paths, path(item))
	}

	slices.Sort(paths)

	return slices.Compact(paths)
}
