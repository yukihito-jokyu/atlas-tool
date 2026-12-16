package model

// Order は1件の注文。
type Order struct {
	ID     string
	UserID string
	Items  []Item
	Total  int
	Status string
}

// ItemCount は明細の点数を返す。
func (o *Order) ItemCount() int {
	n := 0
	for _, it := range o.Items {
		n += it.Qty
	}
	return n
}

// IsPaid は決済済みかを返す。
func (o *Order) IsPaid() bool {
	return o.Status == "paid"
}
