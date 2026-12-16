package handler

import (
	"net/http"

	"shop-api/internal/auth"
	"shop-api/internal/order"
)

type Set struct {
	Order *OrderHandler
	Quote *QuoteHandler
}

func Default() *Set {
	return &Set{
		Order: &OrderHandler{svc: order.NewService()},
		Quote: &QuoteHandler{},
	}
}

func (s *Set) Middleware(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := auth.Verify(r); err != nil {
			http.Error(w, err.Error(), http.StatusUnauthorized)
			return
		}
		next(w, r)
	})
}
