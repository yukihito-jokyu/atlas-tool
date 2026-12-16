package main

import (
	"log"
	"net/http"

	"shop-api/internal/handler"
)

func main() {
	mux := http.NewServeMux()
	RegisterRoutes(mux, handler.Default())
	log.Fatal(http.ListenAndServe(":8080", mux))
}

// RegisterRoutes は入口を登録する。
func RegisterRoutes(mux *http.ServeMux, h *handler.Set) {
	mux.Handle("POST /orders", h.Middleware(h.Order.Create))
	mux.Handle("GET /quotes", h.Middleware(h.Quote.Get))
	mux.HandleFunc("GET /health", handler.Health)
}
