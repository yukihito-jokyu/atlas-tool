package order

import (
	"context"

	"shop-api/internal/db"
	"shop-api/internal/model"
	"shop-api/internal/payment"
)

type Repository interface {
	Save(ctx context.Context, o *model.Order) error
}

type dbRepository struct {
	conn *db.DB
}

func (r *dbRepository) Save(ctx context.Context, o *model.Order) error {
	return db.InsertOrder(ctx, r.conn, o.ID, o.UserID, o.Total)
}

func NewService() *Service {
	return &Service{
		repo:    &dbRepository{conn: &db.DB{}},
		payment: payment.NewClient("http://localhost:9090"),
	}
}
