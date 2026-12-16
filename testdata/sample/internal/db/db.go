package db

import (
	"context"
	"fmt"
	"sync"
)

type DB struct {
	orders sync.Map
}

type orderRow struct {
	userID string
	total  int
}

func InsertOrder(ctx context.Context, d *DB, id, userID string, total int) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, exists := d.orders.LoadOrStore(id, orderRow{userID, total}); exists {
		return fmt.Errorf("order %s already exists", id)
	}
	return nil
}
