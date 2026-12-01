package repository

import (
	"context"
	"fmt"

	"github.com/uptrace/bun"

	"github.com/halyph/bun-txmanager-demo/pkg/db"
	"github.com/halyph/bun-txmanager-demo/pkg/db/bundb"
	"github.com/halyph/bun-txmanager-demo/pkg/entity"
)

type OrderRepository struct{}

func NewOrderRepository() *OrderRepository {
	return &OrderRepository{}
}

// Insert inserts the order header and sets its ID and CreatedAt.
func (r *OrderRepository) Insert(ctx context.Context, conn db.Conn, order *entity.Order) error {
	idb := bundb.Extract(conn)

	_, err := idb.NewInsert().
		Model(order).
		Returning("id, created_at").
		Exec(ctx)
	if err != nil {
		return fmt.Errorf("insert order: %w", err)
	}

	return nil
}

// InsertItems inserts the order lines in one statement.
func (r *OrderRepository) InsertItems(ctx context.Context, conn db.Conn, items []entity.OrderItem) error {
	if len(items) == 0 {
		return nil
	}

	idb := bundb.Extract(conn)

	_, err := idb.NewInsert().
		Model(&items).
		Exec(ctx)
	if err != nil {
		return fmt.Errorf("insert order items: %w", err)
	}

	return nil
}

// GetWithItems returns the order with its lines ordered by book ID.
func (r *OrderRepository) GetWithItems(ctx context.Context, conn db.Conn, id int64) (entity.Order, error) {
	idb := bundb.Extract(conn)

	var order entity.Order
	err := idb.NewSelect().
		Model(&order).
		Relation("Items", func(q *bun.SelectQuery) *bun.SelectQuery {
			return q.Order("book_id ASC")
		}).
		Where("id = ?", id).
		Scan(ctx)
	if err != nil {
		return entity.Order{}, fmt.Errorf("get order: %w", err)
	}

	return order, nil
}

// Count returns the number of orders.
func (r *OrderRepository) Count(ctx context.Context, conn db.Conn) (int, error) {
	idb := bundb.Extract(conn)

	n, err := idb.NewSelect().
		Model((*entity.Order)(nil)).
		Count(ctx)
	if err != nil {
		return 0, fmt.Errorf("count orders: %w", err)
	}

	return n, nil
}
