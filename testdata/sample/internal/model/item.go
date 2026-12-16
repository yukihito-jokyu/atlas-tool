package model

type Item struct {
	Price int
	Qty   int
}

func (i Item) Subtotal() int {
	return i.Price * i.Qty
}
