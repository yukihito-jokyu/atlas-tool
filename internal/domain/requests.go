package domain

import (
	"path"
	"slices"
	"strings"
)

// UnknownPart は、Entry と Request の Path で、コードを読むだけでは決まらない部分を表す。
const UnknownPart = "…"

// EntryTests は、入口と、それを通しで確かめるテスト。
// Tests も Unsure も空なら、テストはない。ただし、Unreadable にあるパッケージのテストは読めていないので、どちらにも入らない。
type EntryTests struct {
	Entry Entry
	// Tests は、入口を通しで確かめるテストの関数の FullName。文字の順に並べる。
	Tests []string
	// Unsure は、入口を確かめているかもしれないが、コードを読むだけでは決まらないテストの関数の FullName。文字の順に並べる。
	Unsure []string
}

type certainty int

const (
	never certainty = iota
	unsure
	// wide は、合うことは確かだが、決まらない部分を広く受けているので、より狭い入口に合うかもしれないもの。
	wide
	certain
)

// TestsOfEntries は、入口ごとに、通しで確かめるテストを返す。並びは a.Entries と同じ。
//
// 入口を登録する関数まで名前を書いてたどれ、入口のメソッドとパスに合う Request を送るテストの関数を、通しで確かめるテストとする。
// 合う入口がいくつもあれば、パスが最も狭い 1 つだけを確かめるとし、同じパスならメソッドのあるほうを選ぶ。1 つに決まらないか、決まらない部分しだいで、より狭い入口に合うなら、どれも Unsure に入れる。
func TestsOfEntries(a *Analysis) []EntryTests {
	found := make([]EntryTests, 0, len(a.Entries))
	for _, entry := range a.Entries {
		found = append(found, EntryTests{Entry: entry})
	}

	reaches := testsReachingEntries(a)

	for _, request := range a.Requests {
		sure, maybe := request.candidates(a.Entries, reaches)
		if len(sure) == 1 && len(maybe) == 0 {
			found[sure[0]].Tests = append(found[sure[0]].Tests, request.Test)

			continue
		}

		for _, i := range slices.Concat(sure, maybe) {
			found[i].Unsure = append(found[i].Unsure, request.Test)
		}
	}

	for i := range found {
		tests := found[i].Tests
		isSure := func(test string) bool { return slices.Contains(tests, test) }

		found[i].Unsure = sortedSet(slices.DeleteFunc(found[i].Unsure, isSure))
		found[i].Tests = sortedSet(tests)
	}

	return found
}

// candidates は、確かに合う入口のうち最も狭いものと、代わりに合うかもしれない入口を返す。
func (r Request) candidates(entries []Entry, reaches []map[string]certainty) ([]int, []int) {
	var sure, maybe []int

	isWide := map[int]bool{}

	for i, entry := range entries {
		switch found := min(reaches[i][r.Test], r.reaches(entry)); found {
		case wide, certain:
			sure = append(sure, i)
			isWide[i] = found == wide
		case unsure:
			maybe = append(maybe, i)
		case never:
		}
	}

	sure = narrowest(entries, sure)
	if len(sure) == 0 {
		return nil, maybe
	}

	return sure, slices.DeleteFunc(maybe, func(i int) bool {
		isOpen := isWide[sure[0]] || r.Method == "" && entries[i].Method != ""

		return !isOpen || compareWidth(entries[i].Path, entries[sure[0]].Path) > 0
	})
}

func sortedSet(names []string) []string {
	slices.Sort(names)

	return slices.Compact(names)
}

func testsReachingEntries(a *Analysis) []map[string]certainty {
	// interface 越しの呼び出しは、確かめていないサーバーにもつながるので、たどらない。
	named := *a
	named.Calls = slices.DeleteFunc(slices.Clone(a.Calls), func(call Call) bool { return call.Kind == CallInterface })

	byName := map[string][]int{}
	for i, fn := range a.Functions {
		byName[fn.FullName] = append(byName[fn.FullName], i)
	}

	users := callersOf(&named, byName)
	byRegistrar := map[int]map[string]certainty{}
	reaches := make([]map[string]certainty, 0, len(a.Entries))

	for _, entry := range a.Entries {
		registrar := slices.IndexFunc(a.Functions, func(fn Function) bool {
			return fn.contains(Call{File: entry.File, Line: entry.Line})
		})
		if registrar >= 0 && byRegistrar[registrar] == nil {
			byRegistrar[registrar] = testsAmong(a, climb(a.Functions, users, []int{registrar}, 0))
		}

		reaches = append(reaches, byRegistrar[registrar])
	}

	return reaches
}

func testsAmong(a *Analysis, impacts []Impact[Function, Call]) map[string]certainty {
	found := map[string]certainty{}
	prepared := map[string]certainty{}

	for _, impact := range impacts {
		fn := impact.Target
		if !fn.IsTest() {
			continue
		}

		found[fn.FullName] = certain

		switch {
		case fn.Receiver != "":
			// suite の SetupTest のように、同じ型のほかのメソッドが用意したサーバーを使うとみなす。
			prepared[fn.suite()] = certain
		case fn.Name == "TestMain":
			// TestMain が用意したサーバーを、どのテストが使うかはわからない。
			prepared[path.Dir(fn.File)] = unsure
		}
	}

	for _, fn := range a.Functions {
		if fn.IsTest() {
			found[fn.FullName] = max(found[fn.FullName], prepared[fn.suite()], prepared[path.Dir(fn.File)])
		}
	}

	return found
}

func (f Function) suite() string {
	return path.Dir(f.File) + " " + strings.TrimPrefix(f.Receiver, "*")
}

func (r Request) reaches(entry Entry) certainty {
	if entry.Path == "" {
		return unsure
	}

	// / で終わるパスは、net/http ではその下のすべてを受けるが、Gin では受けない。メソッドのない登録は、ほぼ net/http のもの。
	under := unsure
	if entry.Method == "" {
		under = certain
	}

	found := matchPath(r.Path, entry.Path, under)

	switch {
	case r.Method == entry.Method || entry.Method == "":
		return found
	case r.Method == "":
		return min(found, unsure)
	default:
		return never
	}
}
