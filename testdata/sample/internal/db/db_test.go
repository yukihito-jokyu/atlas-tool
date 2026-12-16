package db_test

import (
	"testing"

	"shop-api/internal/db"
)

func TestInsertOrder(t *testing.T) {
	d := &db.DB{}
	if err := db.InsertOrder(t.Context(), d, "o1", "u1", 110); err != nil {
		t.Fatal(err)
	}
	if err := db.InsertOrder(t.Context(), d, "o1", "u1", 110); err == nil {
		t.Error("InsertOrder() with the same id = nil, want error")
	}
}
