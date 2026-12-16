package order

import (
	"crypto/rand"
	"errors"

	"shop-api/internal/model"
)

type Input struct {
	UserID string
	Items  []model.Item
}

func Validate(in Input) error {
	if in.UserID == "" {
		return errors.New("user id is required")
	}
	if len(in.Items) == 0 {
		return errors.New("items are required")
	}
	return nil
}

func newOrder(in Input) *model.Order {
	return &model.Order{
		ID:     rand.Text(),
		UserID: in.UserID,
		Items:  in.Items,
		Status: "pending",
	}
}
