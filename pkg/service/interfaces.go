// Package service holds the services. Services own the unit of work: they
// call ConnManager.Run for reads on the pool and ConnManager.RunTx for writes,
// then pass the conn/tx to the repositories.
package service

import (
	"context"

	"github.com/halyph/bun-txmanager-demo/pkg/db"
	"github.com/halyph/bun-txmanager-demo/pkg/entity"
)

type AuthorRepository interface {
	Insert(ctx context.Context, conn db.Conn, author *entity.Author) error
	GetByName(ctx context.Context, conn db.Conn, name string) (entity.Author, error)
}

type BookRepository interface {
	Insert(ctx context.Context, conn db.Conn, book *entity.Book) error
	GetByISBN(ctx context.Context, conn db.Conn, isbn string) (entity.Book, error)
	ListByAuthor(ctx context.Context, conn db.Conn, authorID int64) ([]entity.Book, error)
	ListByIDs(ctx context.Context, conn db.Conn, ids []int64) ([]entity.Book, error)
}

type StockRepository interface {
	Upsert(ctx context.Context, conn db.Conn, items []entity.Stock) error
	Decrement(ctx context.Context, conn db.Conn, bookID int64, qty int) error
	Get(ctx context.Context, conn db.Conn, bookID int64) (entity.Stock, error)
}

type OrderRepository interface {
	Insert(ctx context.Context, conn db.Conn, order *entity.Order) error
	InsertItems(ctx context.Context, conn db.Conn, items []entity.OrderItem) error
	GetWithItems(ctx context.Context, conn db.Conn, id int64) (entity.Order, error)
}
