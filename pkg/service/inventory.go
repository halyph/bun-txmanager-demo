package service

import (
	"context"
	"fmt"

	"github.com/halyph/bun-txmanager-demo/pkg/db"
	"github.com/halyph/bun-txmanager-demo/pkg/entity"
)

type InventoryService struct {
	connManager db.ConnManager
	stock       StockRepository
}

func NewInventoryService(cm db.ConnManager, stock StockRepository) *InventoryService {
	return &InventoryService{connManager: cm, stock: stock}
}

// Restock is the "write repo calls" scenario: one batch write in a transaction.
func (s *InventoryService) Restock(ctx context.Context, levels map[int64]int) error {
	items := make([]entity.Stock, 0, len(levels))
	for bookID, qty := range levels {
		items = append(items, entity.Stock{BookID: bookID, Quantity: qty})
	}

	err := s.connManager.RunTx(ctx, func(ctx context.Context, tx db.Tx) error {
		return s.stock.Upsert(ctx, tx, items)
	})
	if err != nil {
		return fmt.Errorf("restock: %w", err)
	}

	return nil
}

// Stock reads the stock of one book on the pool.
func (s *InventoryService) Stock(ctx context.Context, bookID int64) (entity.Stock, error) {
	var stock entity.Stock

	err := s.connManager.Run(ctx, func(ctx context.Context, conn db.Conn) error {
		var err error
		stock, err = s.stock.Get(ctx, conn, bookID)
		return err
	})
	if err != nil {
		return entity.Stock{}, fmt.Errorf("stock: %w", err)
	}

	return stock, nil
}
