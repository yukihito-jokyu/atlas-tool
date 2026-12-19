package gosource

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

type impactCase struct {
	From    []string
	Limit   int
	Impacts []impactItem
}

type impactItem struct {
	Name      string
	Depth     int
	Test      bool
	Links     []string
	Functions []string
}

func assertImpacts(t *testing.T, want []impactCase, impactsOf func(from []string, limit int) []impactItem) {
	t.Helper()

	if len(want) == 0 {
		t.Error("impacts: nothing to check")
	}

	for _, tc := range want {
		if got := impactsOf(tc.From, tc.Limit); !reflect.DeepEqual(got, tc.Impacts) {
			t.Errorf("impacts of %v within %d = %+v, want %+v", tc.From, tc.Limit, got, tc.Impacts)
		}
	}
}

func functionImpactsOf(a *domain.Analysis, names []string, limit int) []impactItem {
	var (
		from  []domain.Function
		found []impactItem
	)

	for _, fn := range a.Functions {
		if slices.Contains(names, fn.FullName) {
			from = append(from, fn)
		}
	}

	for _, impact := range domain.ImpactOfFunctions(a, from, limit) {
		item := impactItem{Name: impact.Target.FullName, Depth: impact.Depth, Test: impact.Target.IsTest()}
		for _, call := range impact.Links {
			item.Links = append(item.Links, fmt.Sprintf("%s:%d", call.File, call.Line))
		}

		found = append(found, item)
	}

	return found
}

func fileImpactsOf(a *domain.Analysis, paths []string, limit int) []impactItem {
	var found []impactItem

	for _, impact := range domain.ImpactOfFiles(a, paths, limit) {
		item := impactItem{Name: impact.File.Path, Depth: impact.Depth, Test: impact.File.IsTest(), Links: impact.Links}
		for _, fn := range impact.Functions {
			item.Functions = append(item.Functions, fn.Target.FullName)
		}

		found = append(found, item)
	}

	return found
}

// MAP-06。どのファイルでも、図の右に出すのは、名前を使っているファイルのうち、影響を受けるファイルと自分を除いたもの
func assertFileMaps(t *testing.T, a *domain.Analysis, files []string, uses []domain.Use) {
	t.Helper()

	for _, path := range files {
		fileMap := domain.FileMapOf(a, path)
		drawn := []string{path}

		var used, want []string

		for _, impact := range fileMap.Users {
			drawn = append(drawn, impact.File.Path)
		}

		for _, file := range fileMap.Used {
			used = append(used, file.Path)
		}

		for _, use := range uses {
			if use.File == path && !slices.Contains(drawn, use.UsedFile) {
				want = append(want, use.UsedFile)
			}
		}

		if !reflect.DeepEqual(used, want) {
			t.Errorf("FileMapOf(%s).Used = %v, want %v", path, used, want)
		}
	}
}

type functionMapCase struct {
	From                    string
	Limit                   int
	Callers, Tests, Callees int
	Functions               []mapFunction
	Links                   []string
}

type mapFunction struct {
	Name  string
	Depth int
}

// FUN-01、FUN-06、MAP-14。選んだ関数の前後と、コードの下に出す数と、初めに選ぶ関数。
func assertFunctionMaps(t *testing.T, a *domain.Analysis, want []functionMapCase, first string) {
	t.Helper()

	if len(want) == 0 {
		t.Error("function maps: nothing to check")
	}

	for _, tc := range want {
		i := slices.IndexFunc(a.Functions, func(fn domain.Function) bool { return fn.FullName == tc.From })
		if i < 0 {
			t.Fatalf("function maps: no function %s", tc.From)
		}

		drawn := domain.FunctionMapOf(a, a.Functions[i], tc.Limit)
		counts := drawn.Counts()
		got := functionMapCase{
			From: tc.From, Limit: tc.Limit,
			Callers: counts.Callers, Tests: counts.Tests, Callees: counts.Callees,
		}

		for _, fn := range drawn.Functions {
			got.Functions = append(got.Functions, mapFunction{fn.FullName, fn.Depth})
		}

		got.Links = drawnLinks(drawn, domain.ReachedEntries(a, []domain.Function{a.Functions[i]}))

		if !reflect.DeepEqual(got, tc) {
			t.Errorf("FunctionMapOf(%s, %d) = %+v, want %+v", tc.From, tc.Limit, got, tc)
		}
	}

	if fn, _ := domain.MostCalledFunction(a, ""); fn.FullName != first {
		t.Errorf("MostCalledFunction() = %s, want %s", fn.FullName, first)
	}
}

// drawnLinks は、線を、呼び出しを書いた行と、その線で登録する入口を添えて、文字の順に返す。
func drawnLinks(m domain.FunctionMap, entries []domain.Entry) []string {
	registered := map[int]string{}

	for _, entry := range entries {
		for _, number := range m.LinksTo(entry) {
			registered[number] += " " + entry.Method + " " + entry.Path
		}
	}

	var links []string

	for number, link := range m.Links {
		lines := strings.Trim(strings.ReplaceAll(fmt.Sprint(link.Lines), " ", ","), "[]")
		links = append(links, fmt.Sprintf("%s > %s %s%s",
			m.Functions[link.From].FullName, m.Functions[link.To].FullName, lines, registered[number]))
	}

	slices.Sort(links)

	return links
}

func packageImpactsOf(a *domain.Analysis, paths []string, limit int) []impactItem {
	var found []impactItem

	for _, impact := range domain.ImpactOfPackages(a, paths, limit) {
		item := impactItem{Name: impact.Target.Path, Depth: impact.Depth}
		for _, imp := range impact.Links {
			item.Links = append(item.Links, fmt.Sprintf("%s:%d", imp.File, imp.Line))
		}

		found = append(found, item)
	}

	return found
}

type totalsCase struct {
	Packages  int
	Files     int
	Functions int
	Cycles    [][]string
}

type wideCase struct {
	Name     string
	Direct   []string
	Indirect []string
}

// DIR-03、DIR-04。全体の数と、直すと影響が広いパッケージのすべて。
func assertOverview(t *testing.T, a *domain.Analysis, totals totalsCase, wide []wideCase) {
	t.Helper()

	got := domain.TotalsOf(a)
	want := domain.Totals{Packages: totals.Packages, Files: totals.Files, Functions: totals.Functions}

	if got != want {
		t.Errorf("TotalsOf() = %+v, want %+v", got, want)
	}

	cycles := domain.FolderCycles(a)
	if len(cycles)+len(totals.Cycles) > 0 && !reflect.DeepEqual(cycles, totals.Cycles) {
		t.Errorf("FolderCycles() = %v, want %v", cycles, totals.Cycles)
	}

	var found []wideCase

	for _, w := range domain.WidePackagesOf(a, 0) {
		item := wideCase{Name: w.Package.Path, Direct: []string{}, Indirect: []string{}}
		for _, impact := range w.Impacts {
			if impact.Depth == 1 {
				item.Direct = append(item.Direct, impact.Target.Path)
			} else {
				item.Indirect = append(item.Indirect, impact.Target.Path)
			}
		}

		found = append(found, item)
	}

	if !reflect.DeepEqual(found, wide) {
		t.Errorf("WidePackagesOf() = %+v, want %+v", found, wide)
	}
}
