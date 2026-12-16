package auth

import (
	"errors"
	"net/http"

	"shop-api/internal/model"
)

func Verify(r *http.Request) error {
	if r.Header.Get("Authorization") == "" {
		return errors.New("authorization header is required")
	}
	return nil
}

func CanCancel(userID string, o *model.Order) bool {
	return o.UserID == userID && !o.IsPaid()
}
