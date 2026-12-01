package repository

import (
	"context"
	"fmt"

	"github.com/halyph/bun-txmanager-demo/pkg/db"
	"github.com/halyph/bun-txmanager-demo/pkg/db/bundb"
	"github.com/halyph/bun-txmanager-demo/pkg/entity"
)

type StockRepository struct{}

func NewStockRepository() *StockRepository {
	return &StockRepository{}
}

// Upsert sets the stock quantity for each book, inserting missing rows.
func (r *StockRepository) Upsert(ctx context.Context, conn db.Conn, items []entity.Stock) error {
	if len(items) == 0 {
		return nil
	}

	idb := bundb.Extract(conn)

	_, err := idb.NewInsert().
		Model(&items).
		On("CONFLICT (book_id) DO UPDATE").
		Set("quantity = EXCLUDED.quantity").
		Set("updated_at = now()").
		Exec(ctx)
	if err != nil {
		return fmt.Errorf("upsert stock: %w", err)
	}

	return nil
}

// Decrement subtracts qty from the book's stock. The CHECK (quantity >= 0)
// constraint turns overselling into ErrInsufficientStock.
func (r *StockRepository) Decrement(ctx context.Context, conn db.Conn, bookID int64, qty int) error {
	idb := bundb.Extract(conn)

	res, err := idb.NewUpdate().
		Model((*entity.Stock)(nil)).
		Set("quantity = quantity - ?", qty).
		Set("updated_at = now()").
		Where("book_id = ?", bookID).
		Exec(ctx)
	if err != nil {
		if pgCode(err) == sqlStateCheckViolation {
			return fmt.Errorf("decrement stock for book %d: %w", bookID, ErrInsufficientStock)
		}
		return fmt.Errorf("decrement stock for book %d: %w", bookID, err)
	}

	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("decrement stock for book %d: %w", bookID, err)
	}
	if affected == 0 {
		return fmt.Errorf("decrement stock for book %d: %w", bookID, ErrStockNotFound)
	}

	return nil
}

// Get returns the stock row of the book.
func (r *StockRepository) Get(ctx context.Context, conn db.Conn, bookID int64) (entity.Stock, error) {
	idb := bundb.Extract(conn)

	var stock entity.Stock
	err := idb.NewSelect().
		Model(&stock).
		Where("book_id = ?", bookID).
		Scan(ctx)
	if err != nil {
		return entity.Stock{}, fmt.Errorf("get stock: %w", err)
	}

	return stock, nil
}
