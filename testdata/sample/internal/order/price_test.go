package order

import (
	"testing"

	"shop-api/internal/model"
)

func TestCalcTotal(t *testing.T) {
	one := model.Item{Price: 100, Qty: 1}
	tests := []struct {
		name  string
		items []model.Item
		want  int
	}{
		{"明細なし", nil, 0},
		{"1点", []model.Item{one}, 110},
		{"同じ商品を3つ", []model.Item{{Price: 100, Qty: 3}}, 330},
		{"税の端数を切り捨てる", []model.Item{{Price: 99, Qty: 1}}, 108},
		{"明細4件は割引なし", []model.Item{one, one, one, one}, 440},
		{"明細5件で5%引き", []model.Item{one, one, one, one, one}, 522},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := CalcTotal(tc.items); got != tc.want {
				t.Errorf("got %d, want %d", got, tc.want)
			}
		})
	}
}
