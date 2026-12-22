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
	// Digest は、この関数と、呼ぶ関数をたどって届く、影響を受ける関数と変更した関数の、中身の指紋（DIF-11）。段に関係なくたどる。
	// どれかの中身か変わり方が変わると変わり、届かない関数の変更と、行のずれでは変わらない。FullName が同じ関数は、同じ値にする。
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

	digests := digestsOf(found, numbers, olds, news)
	for i := range review.Places {
		review.Places[i].Digest = digests[review.Places[i].FullName]
	}

	return review
}

// digestsOf は、found の Impacts の関数ごとに、Digest を FullName で返す。
// 段の上限で切る前のすべてを、段に関係なくたどるので、深さを変えても値は変わらない。
func digestsOf(found FunctionChanges, numbers reviewNumbers, olds, news reviewSide) map[string]string {
	// 番号は、Impacts の番号の後に、変更した関数の ID を続ける
	contents := make([]string, 0, len(found.Impacts)+len(found.Functions))
	for _, impact := range found.Impacts {
		contents = append(contents, impact.Target.Digest)
	}

	for _, change := range found.Functions {
		contents = append(
			contents,
			digestOf(string(change.Status), digestOfSide(change.Before), digestOfSide(change.After)),
		)
	}

	edges := numbers.edgesOf(found.Impacts, olds, news)
	byName := map[string][]string{}

	for i, impact := range found.Impacts {
		parts := []string{}
		for _, j := range reachedFrom(i, edges) {
			parts = append(parts, contents[j])
		}

		// 番号はファイルの並びで決まるので、ファイルの名前を変えただけで順が変わらないよう、指紋で並べる
		slices.Sort(parts)

		name := impact.Target.FullName
		byName[name] = append(byName[name], digestOf(append([]string{contents[i]}, parts...)...))
	}

	digests := make(map[string]string, len(byName))

	for name, found := range byName {
		slices.Sort(found)

		digests[name] = digestOf(found...)
	}

	return digests
}

// reachedFrom は、edges をたどって start から届く番号を、start を除いて返す。呼び合っていても、1 つずつにする。
func reachedFrom(start int, edges [][]int) []int {
	seen := map[int]bool{start: true}

	var reached []int

	for queue := []int{start}; len(queue) > 0; queue = queue[1:] {
		if queue[0] >= len(edges) {
			continue
		}

		for _, next := range edges[queue[0]] {
			if seen[next] {
				continue
			}

			seen[next] = true
			reached = append(reached, next)
			queue = append(queue, next)
		}
	}

	return reached
}

func digestOfSide(fn *Function) string {
	if fn == nil {
		return ""
	}

	return fn.Digest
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
	// calls は、Caller ごとの呼び出し。
	calls map[string][]Call
}

func newReviewSide(a *Analysis) reviewSide {
	functions := make(map[string]*Function, len(a.Functions))
	for i := range a.Functions {
		functions[a.Functions[i].FullName] = &a.Functions[i]
	}

	calls := map[string][]Call{}
	for _, call := range a.Calls {
		calls[call.Caller] = append(calls[call.Caller], call)
	}

	return reviewSide{functions, Tests(a), calls}
}

// calleesOf は、caller が呼ぶ、s のコードの関数を返す。ImpactOfFunctions がたどらない呼び出しは入れない。
func (s reviewSide) calleesOf(caller Function) []Function {
	var callees []Function

	for _, call := range s.calls[caller.FullName] {
		if callee := s.functions[call.Callee]; callee != nil && caller.contains(call) && isFollowed(call, *callee) {
			callees = append(callees, *callee)
		}
	}

	return callees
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
