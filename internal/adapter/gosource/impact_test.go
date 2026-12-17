package gosource

import (
	"fmt"
	"reflect"
	"slices"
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
		item := impactItem{Name: impact.File.Path, Depth: impact.Depth, Test: impact.File.IsTest()}
		for _, fn := range impact.Functions {
			item.Functions = append(item.Functions, fn.Target.FullName)
		}

		found = append(found, item)
	}

	return found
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
