package auth_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"shop-api/internal/auth"
	"shop-api/internal/model"
)

func TestVerify(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/quotes", nil)
	if err := auth.Verify(r); err == nil {
		t.Error("Verify() without the header = nil, want error")
	}
	r.Header.Set("Authorization", "Bearer token")
	if err := auth.Verify(r); err != nil {
		t.Error(err)
	}
}

func TestCanCancel(t *testing.T) {
	if !auth.CanCancel("u1", &model.Order{UserID: "u1", Status: "pending"}) {
		t.Error("CanCancel() for the unpaid order = false, want true")
	}
	if auth.CanCancel("u1", &model.Order{UserID: "u1", Status: "paid"}) {
		t.Error("CanCancel() for the paid order = true, want false")
	}
}
