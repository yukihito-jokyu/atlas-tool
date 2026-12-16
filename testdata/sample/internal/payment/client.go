package payment

import (
	"context"
	"fmt"
)

// Client は外の決済サービスとやり取りする。
type Client struct {
	baseURL string
}

// Charge は注文の金額を請求する。
func (c *Client) Charge(ctx context.Context, orderID string, amount int) error {
	if amount <= 0 {
		return fmt.Errorf("amount must be positive: %d", amount)
	}
	return c.post(ctx, "/charges", orderID, amount)
}
