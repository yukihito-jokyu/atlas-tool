package handler

import (
	"encoding/json"
	"net/http"
	"shop-api/internal/order"
)

type OrderHandler struct {
	svc *order.Service
}

// Create は POST /orders を受け付ける。
func (h *OrderHandler) Create(w http.ResponseWriter, r *http.Request) {
	var in order.Input
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	o, err := h.svc.PlaceOrder(r.Context(), in)
	if err != nil {
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		return
	}
	json.NewEncoder(w).Encode(o)
}
