package order

import "shop-api/internal/model"

// CalcTotal は明細の合計金額を返す(税込み)。
func CalcTotal(items []model.Item) int {
	sum := 0
	for _, it := range items {
		sum += it.Subtotal()
	}
	sum = applyDiscount(sum, len(items))
	return sum * 110 / 100
}

// applyDiscount は5点以上で5%引きにする。
func applyDiscount(sum, n int) int {
	if n >= 5 {
		return sum * 95 / 100
	}
	return sum
}
