package order

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"shop-api/internal/db"
	"shop-api/internal/model"
	"shop-api/internal/payment"
)

func TestPlaceOrder(t *testing.T) {
	valid := Input{UserID: "u1", Items: []model.Item{{Price: 100, Qty: 2}}}
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	tests := []struct {
		name        string
		ctx         context.Context
		in          Input
		status      int
		wantErr     bool
		wantCharged bool
	}{
		{"注文できる", t.Context(), valid, http.StatusOK, false, true},
		{"入力が足りない", t.Context(), Input{}, http.StatusOK, true, false},
		{"保存できなければ決済しない", canceled, valid, http.StatusOK, true, false},
		{"決済できない", t.Context(), valid, http.StatusInternalServerError, true, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			charged := false
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				charged = true
				w.WriteHeader(tc.status)
			}))
			defer srv.Close()
			s := &Service{repo: &dbRepository{conn: &db.DB{}}, payment: payment.NewClient(srv.URL)}

			o, err := s.PlaceOrder(tc.ctx, tc.in)

			if (err != nil) != tc.wantErr {
				t.Fatalf("PlaceOrder() error = %v, wantErr %v", err, tc.wantErr)
			}
			if charged != tc.wantCharged {
				t.Errorf("charged = %v, want %v", charged, tc.wantCharged)
			}
			if err == nil && o.Total != 220 {
				t.Errorf("Total = %d, want 220", o.Total)
			}
		})
	}
}
