package service_test

import (
	"context"
	"database/sql"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/halyph/bun-txmanager-demo/pkg/db"
	"github.com/halyph/bun-txmanager-demo/pkg/entity"
	"github.com/halyph/bun-txmanager-demo/pkg/repository"
	"github.com/halyph/bun-txmanager-demo/pkg/service"
)

// seedBooks adds two books by one author through the service and returns them.
func seedBooks(t *testing.T, s services) (entity.Book, entity.Book) {
	t.Helper()
	ctx := context.Background()

	dune, err := s.catalog.AddBook(ctx, service.AddBookInput{
		AuthorName: "Frank Herbert", ISBN: "978-0441013593", Title: "Dune", PriceCents: 1099, Quantity: 5,
	})
	require.NoError(t, err)

	messiah, err := s.catalog.AddBook(ctx, service.AddBookInput{
		AuthorName: "Frank Herbert", ISBN: "978-0593098233", Title: "Dune Messiah", PriceCents: 999, Quantity: 2,
	})
	require.NoError(t, err)

	return dune, messiah
}

// Scenario: read repo calls. Two repository reads on the pool through Run.
func TestCatalog_BooksByAuthor_ReadsOnPool(t *testing.T) {
	s := newServices(t)
	seedBooks(t, s)

	books, err := s.catalog.BooksByAuthor(context.Background(), "Frank Herbert")
	require.NoError(t, err)

	require.Len(t, books, 2)
	assert.Equal(t, "Dune", books[0].Title)
	assert.Equal(t, 5, books[0].Stock.Quantity)
	assert.Equal(t, "Dune Messiah", books[1].Title)

	_, err = s.catalog.BooksByAuthor(context.Background(), "Nobody")
	assert.ErrorIs(t, err, sql.ErrNoRows)
}

// Scenario: write repo calls. One batch upsert in RunTx, checked through a read on the pool.
func TestInventory_Restock_Writes(t *testing.T) {
	s := newServices(t)
	dune, messiah := seedBooks(t, s)
	ctx := context.Background()

	err := s.inventory.Restock(ctx, map[int64]int{dune.ID: 50, messiah.ID: 0})
	require.NoError(t, err)

	got, err := s.inventory.Stock(ctx, dune.ID)
	require.NoError(t, err)
	assert.Equal(t, 50, got.Quantity)

	got, err = s.inventory.Stock(ctx, messiah.ID)
	require.NoError(t, err)
	assert.Equal(t, 0, got.Quantity)
}

// Scenario: write then read. AddBook writes author, book and stock, then reads
// the book back on the same tx and sees its own uncommitted writes.
func TestCatalog_AddBook_WriteThenReadInOneTx(t *testing.T) {
	s := newServices(t)

	book, err := s.catalog.AddBook(context.Background(), service.AddBookInput{
		AuthorName: "Ursula K. Le Guin", ISBN: "978-0441478125", Title: "The Left Hand of Darkness",
		PriceCents: 1250, Quantity: 3,
	})
	require.NoError(t, err)

	require.NotNil(t, book.Author)
	require.NotNil(t, book.Stock)
	assert.NotZero(t, book.ID)
	assert.Equal(t, "Ursula K. Le Guin", book.Author.Name)
	assert.Equal(t, 3, book.Stock.Quantity)
}

// Scenario: write then read, failure path. The author is created in the same
// tx as a book whose ISBN already exists; the unique violation rolls back the author too.
func TestCatalog_AddBook_DuplicateISBN_RollsBackAuthor(t *testing.T) {
	s := newServices(t)
	seedBooks(t, s)
	ctx := context.Background()

	_, err := s.catalog.AddBook(ctx, service.AddBookInput{
		AuthorName: "Someone New", ISBN: "978-0441013593", Title: "Not Dune", PriceCents: 100, Quantity: 1,
	})
	require.Error(t, err)

	err = connManager.Run(ctx, func(ctx context.Context, conn db.Conn) error {
		_, err := s.authors.GetByName(ctx, conn, "Someone New")
		return err
	})
	assert.ErrorIs(t, err, sql.ErrNoRows, "author insert must be rolled back with the failed book insert")
}

// Scenario: many writes. One order touches three repositories: insert order,
// insert lines, decrement stock per line.
func TestOrder_PlaceOrder_ManyWrites(t *testing.T) {
	s := newServices(t)
	dune, messiah := seedBooks(t, s)
	ctx := context.Background()

	order, err := s.order.PlaceOrder(ctx, "reader@example.com", []service.OrderLine{
		{BookID: dune.ID, Quantity: 2},
		{BookID: messiah.ID, Quantity: 1},
	})
	require.NoError(t, err)
	assert.Equal(t, int64(2*1099+999), order.TotalCents)

	stored, err := s.order.GetOrder(ctx, order.ID)
	require.NoError(t, err)
	require.Len(t, stored.Items, 2)

	duneStock, err := s.inventory.Stock(ctx, dune.ID)
	require.NoError(t, err)
	assert.Equal(t, 3, duneStock.Quantity)

	messiahStock, err := s.inventory.Stock(ctx, messiah.ID)
	require.NoError(t, err)
	assert.Equal(t, 1, messiahStock.Quantity)
}

// Scenario: many writes, failure path. The second line oversells; the first
// line's stock decrement, the order and its lines are all rolled back.
func TestOrder_PlaceOrder_Oversell_RollsBackEverything(t *testing.T) {
	s := newServices(t)
	dune, messiah := seedBooks(t, s)
	ctx := context.Background()

	_, err := s.order.PlaceOrder(ctx, "reader@example.com", []service.OrderLine{
		{BookID: dune.ID, Quantity: 1},
		{BookID: messiah.ID, Quantity: 3}, // only 2 in stock
	})
	require.ErrorIs(t, err, repository.ErrInsufficientStock)

	assertOrderCount(t, s, 0)

	duneStock, err := s.inventory.Stock(ctx, dune.ID)
	require.NoError(t, err)
	assert.Equal(t, 5, duneStock.Quantity, "first line's decrement must be rolled back")
}

func TestOrder_PlaceOrder_UnknownBook(t *testing.T) {
	s := newServices(t)
	dune, _ := seedBooks(t, s)

	_, err := s.order.PlaceOrder(context.Background(), "reader@example.com", []service.OrderLine{
		{BookID: dune.ID, Quantity: 1},
		{BookID: 9999, Quantity: 1},
	})
	require.ErrorIs(t, err, service.ErrBookNotFound)

	assertOrderCount(t, s, 0)
}

func assertOrderCount(t *testing.T, s services, want int) {
	t.Helper()

	var n int
	err := connManager.Run(context.Background(), func(ctx context.Context, conn db.Conn) error {
		var err error
		n, err = s.orders.Count(ctx, conn)
		return err
	})
	require.NoError(t, err)
	assert.Equal(t, want, n)
}
