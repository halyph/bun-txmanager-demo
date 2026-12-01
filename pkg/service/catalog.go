package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/halyph/bun-txmanager-demo/pkg/db"
	"github.com/halyph/bun-txmanager-demo/pkg/entity"
)

type CatalogService struct {
	connManager db.ConnManager
	authors     AuthorRepository
	books       BookRepository
	stock       StockRepository
}

func NewCatalogService(cm db.ConnManager, authors AuthorRepository, books BookRepository, stock StockRepository) *CatalogService {
	return &CatalogService{connManager: cm, authors: authors, books: books, stock: stock}
}

// BooksByAuthor is the "read repo calls" scenario: two reads on the pool via Run, no transaction.
func (s *CatalogService) BooksByAuthor(ctx context.Context, authorName string) ([]entity.Book, error) {
	var books []entity.Book

	err := s.connManager.Run(ctx, func(ctx context.Context, conn db.Conn) error {
		author, err := s.authors.GetByName(ctx, conn, authorName)
		if err != nil {
			return err
		}

		books, err = s.books.ListByAuthor(ctx, conn, author.ID)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("books by author: %w", err)
	}

	return books, nil
}

type AddBookInput struct {
	AuthorName string
	ISBN       string
	Title      string
	PriceCents int64
	Quantity   int
}

// AddBook is the "write then read" scenario. In one transaction it finds or
// creates the author, inserts the book and its stock, then reads the book
// back (with author and stock) on the same tx: it sees its own uncommitted writes.
func (s *CatalogService) AddBook(ctx context.Context, in AddBookInput) (entity.Book, error) {
	var book entity.Book

	err := s.connManager.RunTx(ctx, func(ctx context.Context, tx db.Tx) error {
		author, err := s.authors.GetByName(ctx, tx, in.AuthorName)
		if errors.Is(err, sql.ErrNoRows) {
			author = entity.Author{Name: in.AuthorName}
			err = s.authors.Insert(ctx, tx, &author)
		}
		if err != nil {
			return err
		}

		newBook := entity.Book{ISBN: in.ISBN, Title: in.Title, AuthorID: author.ID, PriceCents: in.PriceCents}
		if err := s.books.Insert(ctx, tx, &newBook); err != nil {
			return err
		}

		if err := s.stock.Upsert(ctx, tx, []entity.Stock{{BookID: newBook.ID, Quantity: in.Quantity}}); err != nil {
			return err
		}

		book, err = s.books.GetByISBN(ctx, tx, in.ISBN)
		return err
	})
	if err != nil {
		return entity.Book{}, fmt.Errorf("add book: %w", err)
	}

	return book, nil
}
