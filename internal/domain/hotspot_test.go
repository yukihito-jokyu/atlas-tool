package domain

import (
	"reflect"
	"testing"
)

func TestHotspotsOf(t *testing.T) {
	t.Parallel()

	a := &Analysis{
		Files: []File{
			{Path: "m/order.go"},
			{Path: "m/order_test.go"},
			{Path: "m/price.go"},
			{Path: "u/a.go"},
			{Path: "u/b.go"},
			{Path: "u/c.go"},
			{Path: "u/d.go"},
		},
		Functions: []Function{
			{FullName: "m.Total", File: "m/order.go"},
			{FullName: "m.Price", File: "m/price.go"},
			{FullName: "m.TestPrice", File: "m/order_test.go"},
		},
		Uses: []Use{
			{File: "u/a.go", UsedFile: "m/order.go"},
			{File: "u/b.go", UsedFile: "m/order.go"},
			{File: "u/c.go", UsedFile: "m/order.go"},
			{File: "u/d.go", UsedFile: "m/order.go"},
			{File: "m/order_test.go", UsedFile: "m/order.go"},
			{File: "m/order.go", UsedFile: "m/order.go"},
			{File: "u/a.go", UsedFile: "m/price.go"},
			{File: "m/order_test.go", UsedFile: "m/price.go"},
		},
		Calls: []Call{
			{Caller: "m.TestPrice", Callee: "m.Price", File: "m/order_test.go", Kind: CallDirect},
		},
	}

	changes := map[string]int{"m/order.go": 9, "m/order_test.go": 5, "m/price.go": 7, "u/a.go": 1, "README.md": 3}

	// テストのファイルは行にせず、使っているファイルの数にも入れない（HOT-02）。changes にないファイルは 0 回
	want := []Hotspot{
		{Path: "m/order.go", Users: 4, Changes: 9},
		{Path: "m/price.go", Users: 1, Changes: 7, Tested: true},
		{Path: "u/a.go", Changes: 1},
		{Path: "u/b.go"},
		{Path: "u/c.go"},
		{Path: "u/d.go"},
	}

	got := HotspotsOf(a, changes)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("HotspotsOf() = %+v, want %+v", got, want)
	}

	if score := got[0].Score(); score != 54 {
		t.Errorf("score of m/order.go = %v, want 54", score)
	}

	if score := got[1].Score(); score != 7 {
		t.Errorf("score of m/price.go = %v, want 7", score)
	}
}

// HOT-01。1.5 倍で半端になる値は丸めない
func TestHotspotScore(t *testing.T) {
	t.Parallel()

	cases := []struct {
		hotspot Hotspot
		want    float64
	}{
		{Hotspot{Users: 4, Changes: 9}, 54},
		{Hotspot{Users: 4, Changes: 9, Tested: true}, 36},
		{Hotspot{Users: 1, Changes: 7}, 10.5},
		{Hotspot{Users: 3}, 0},
	}

	for _, c := range cases {
		if got := c.hotspot.Score(); got != c.want {
			t.Errorf("%+v.Score() = %v, want %v", c.hotspot, got, c.want)
		}
	}
}
