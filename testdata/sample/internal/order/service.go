package order

import (
	"context"
	"fmt"

	"shop-api/internal/model"
	"shop-api/internal/payment"
)

// Service は注文の受付をまとめる。
type Service struct {
	repo    Repository
	payment *payment.Client
}

// PlaceOrder は注文を検証し、保存して決済する。
func (s *Service) PlaceOrder(ctx context.Context, in Input) (*model.Order, error) {
	if err := Validate(in); err != nil {
		return nil, fmt.Errorf("validate: %w", err)
	}
	o := newOrder(in)
	o.Total = CalcTotal(o.Items)
	if err := s.repo.Save(ctx, o); err != nil {
		return nil, err
	}
	if err := s.payment.Charge(ctx, o.ID, o.Total); err != nil {
		return nil, err
	}
	return o, nil
}
