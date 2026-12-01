package repository

import (
	"context"
	"fmt"

	"github.com/uptrace/bun"

	"github.com/halyph/bun-txmanager-demo/pkg/db"
	"github.com/halyph/bun-txmanager-demo/pkg/db/bundb"
	"github.com/halyph/bun-txmanager-demo/pkg/entity"
)

type BookRepository struct{}

func NewBookRepository() *BookRepository {
	return &BookRepository{}
}

// Insert inserts the book and sets its ID.
func (r *BookRepository) Insert(ctx context.Context, conn db.Conn, book *entity.Book) error {
	idb := bundb.Extract(conn)

	_, err := idb.NewInsert().
		Model(book).
		Returning("id").
		Exec(ctx)
	if err != nil {
		return fmt.Errorf("insert book: %w", err)
	}

	return nil
}

// GetByISBN returns the book with its author and stock.
func (r *BookRepository) GetByISBN(ctx context.Context, conn db.Conn, isbn string) (entity.Book, error) {
	idb := bundb.Extract(conn)

	var book entity.Book
	err := idb.NewSelect().
		Model(&book).
		Relation("Author").
		Relation("Stock").
		Where("book.isbn = ?", isbn).
		Scan(ctx)
	if err != nil {
		return entity.Book{}, fmt.Errorf("get book by isbn: %w", err)
	}

	return book, nil
}

// ListByAuthor returns the author's books ordered by title.
func (r *BookRepository) ListByAuthor(ctx context.Context, conn db.Conn, authorID int64) ([]entity.Book, error) {
	idb := bundb.Extract(conn)

	var books []entity.Book
	err := idb.NewSelect().
		Model(&books).
		Relation("Stock").
		Where("book.author_id = ?", authorID).
		Order("book.title ASC").
		Scan(ctx)
	if err != nil {
		return nil, fmt.Errorf("list books by author: %w", err)
	}

	return books, nil
}

// ListByIDs returns the books with the given IDs; missing IDs are skipped.
func (r *BookRepository) ListByIDs(ctx context.Context, conn db.Conn, ids []int64) ([]entity.Book, error) {
	idb := bundb.Extract(conn)

	var books []entity.Book
	err := idb.NewSelect().
		Model(&books).
		Where("book.id IN (?)", bun.In(ids)).
		Order("book.id ASC").
		Scan(ctx)
	if err != nil {
		return nil, fmt.Errorf("list books by ids: %w", err)
	}

	return books, nil
}
