package handler

import (
	"encoding/json"
	"net/http"
	"shop-api/internal/order"
)

type QuoteHandler struct{}

// Get は GET /quotes を受け付ける。
func (h *QuoteHandler) Get(w http.ResponseWriter, r *http.Request) {
	lines, err := order.ParseLines(r.URL.Query())
	if err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if len(lines) == 0 {
		http.Error(w, "no items", http.StatusBadRequest)
		return
	}
	q := order.Quote(lines)
	json.NewEncoder(w).Encode(q)
}
