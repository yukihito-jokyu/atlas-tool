package payment

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

func NewClient(baseURL string) *Client {
	return &Client{baseURL: baseURL}
}

func (c *Client) post(ctx context.Context, path, orderID string, amount int) error {
	form := url.Values{"order_id": {orderID}, "amount": {strconv.Itoa(amount)}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("payment: %s", res.Status)
	}
	return nil
}
