package payment_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"shop-api/internal/payment"
)

func TestCharge(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL.Path + " " + r.FormValue("order_id") + " " + r.FormValue("amount")
	}))
	defer srv.Close()
	c := payment.NewClient(srv.URL)

	if err := c.Charge(t.Context(), "o1", 0); err == nil {
		t.Error("Charge() with amount 0 = nil, want error")
	}
	if err := c.Charge(t.Context(), "o1", 110); err != nil {
		t.Fatal(err)
	}
	if want := "/charges o1 110"; got != want {
		t.Errorf("request = %q, want %q", got, want)
	}
}
