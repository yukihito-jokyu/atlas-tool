package order

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"shop-api/internal/model"
)

type QuoteResult struct {
	Items []model.Item
	Total int
}

func ParseLines(q url.Values) ([]model.Item, error) {
	var lines []model.Item
	for _, v := range q["item"] {
		left, right, ok := strings.Cut(v, "x")
		if !ok {
			return nil, errors.New("item must be <price>x<qty>")
		}
		price, err := strconv.Atoi(left)
		if err != nil {
			return nil, fmt.Errorf("price: %w", err)
		}
		qty, err := strconv.Atoi(right)
		if err != nil {
			return nil, fmt.Errorf("qty: %w", err)
		}
		lines = append(lines, model.Item{Price: price, Qty: qty})
	}
	return lines, nil
}

func Quote(lines []model.Item) QuoteResult {
	return QuoteResult{
		Items: lines,
		Total: CalcTotal(lines),
	}
}
