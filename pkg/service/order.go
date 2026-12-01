package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/halyph/bun-txmanager-demo/pkg/db"
	"github.com/halyph/bun-txmanager-demo/pkg/entity"
)

var (
	ErrEmptyOrder   = errors.New("order has no lines")
	ErrBookNotFound = errors.New("book not found")
)

type OrderLine struct {
	BookID   int64
	Quantity int
}

type OrderService struct {
	connManager db.ConnManager
	books       BookRepository
	stock       StockRepository
	orders      OrderRepository
}

func NewOrderService(cm db.ConnManager, books BookRepository, stock StockRepository, orders OrderRepository) *OrderService {
	return &OrderService{connManager: cm, books: books, stock: stock, orders: orders}
}

// PlaceOrder is the "many writes" scenario. In one transaction it reads the
// prices, inserts the order and its lines, and decrements stock once per line,
// across three repositories. If any line oversells, the CHECK constraint fails
// and nothing is persisted: no order, no lines, no stock change.
func (s *OrderService) PlaceOrder(ctx context.Context, customerEmail string, lines []OrderLine) (entity.Order, error) {
	if len(lines) == 0 {
		return entity.Order{}, fmt.Errorf("place order: %w", ErrEmptyOrder)
	}

	var order entity.Order

	err := s.connManager.RunTx(ctx, func(ctx context.Context, tx db.Tx) error {
		ids := make([]int64, 0, len(lines))
		for _, l := range lines {
			ids = append(ids, l.BookID)
		}

		books, err := s.books.ListByIDs(ctx, tx, ids)
		if err != nil {
			return err
		}

		prices := make(map[int64]int64, len(books))
		for _, b := range books {
			prices[b.ID] = b.PriceCents
		}

		items := make([]entity.OrderItem, 0, len(lines))
		var total int64
		for _, l := range lines {
			price, ok := prices[l.BookID]
			if !ok {
				return fmt.Errorf("book %d: %w", l.BookID, ErrBookNotFound)
			}
			total += price * int64(l.Quantity)
			items = append(items, entity.OrderItem{BookID: l.BookID, Quantity: l.Quantity, PriceCents: price})
		}

		order = entity.Order{CustomerEmail: customerEmail, TotalCents: total}
		if err := s.orders.Insert(ctx, tx, &order); err != nil {
			return err
		}

		for i := range items {
			items[i].OrderID = order.ID
		}
		if err := s.orders.InsertItems(ctx, tx, items); err != nil {
			return err
		}

		for _, l := range lines {
			if err := s.stock.Decrement(ctx, tx, l.BookID, l.Quantity); err != nil {
				return err
			}
		}

		order.Items = items
		return nil
	})
	if err != nil {
		return entity.Order{}, fmt.Errorf("place order: %w", err)
	}

	return order, nil
}

// GetOrder reads an order with its lines on the pool.
func (s *OrderService) GetOrder(ctx context.Context, id int64) (entity.Order, error) {
	var order entity.Order

	err := s.connManager.Run(ctx, func(ctx context.Context, conn db.Conn) error {
		var err error
		order, err = s.orders.GetWithItems(ctx, conn, id)
		return err
	})
	if err != nil {
		return entity.Order{}, fmt.Errorf("get order: %w", err)
	}

	return order, nil
}
