package service_test

// Unit tests: noopdb.ConnManager runs fn with an empty tx, and every
// repository is mocked.

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/halyph/bun-txmanager-demo/pkg/db"
	"github.com/halyph/bun-txmanager-demo/pkg/db/noopdb"
	"github.com/halyph/bun-txmanager-demo/pkg/entity"
	"github.com/halyph/bun-txmanager-demo/pkg/repository"
	"github.com/halyph/bun-txmanager-demo/pkg/service"
)

type bookRepoMock struct{ mock.Mock }

func (m *bookRepoMock) Insert(ctx context.Context, conn db.Conn, book *entity.Book) error {
	return m.Called(ctx, conn, book).Error(0)
}

func (m *bookRepoMock) GetByISBN(ctx context.Context, conn db.Conn, isbn string) (entity.Book, error) {
	args := m.Called(ctx, conn, isbn)
	return args.Get(0).(entity.Book), args.Error(1)
}

func (m *bookRepoMock) ListByAuthor(ctx context.Context, conn db.Conn, authorID int64) ([]entity.Book, error) {
	args := m.Called(ctx, conn, authorID)
	return args.Get(0).([]entity.Book), args.Error(1)
}

func (m *bookRepoMock) ListByIDs(ctx context.Context, conn db.Conn, ids []int64) ([]entity.Book, error) {
	args := m.Called(ctx, conn, ids)
	return args.Get(0).([]entity.Book), args.Error(1)
}

type stockRepoMock struct{ mock.Mock }

func (m *stockRepoMock) Upsert(ctx context.Context, conn db.Conn, items []entity.Stock) error {
	return m.Called(ctx, conn, items).Error(0)
}

func (m *stockRepoMock) Decrement(ctx context.Context, conn db.Conn, bookID int64, qty int) error {
	return m.Called(ctx, conn, bookID, qty).Error(0)
}

func (m *stockRepoMock) Get(ctx context.Context, conn db.Conn, bookID int64) (entity.Stock, error) {
	args := m.Called(ctx, conn, bookID)
	return args.Get(0).(entity.Stock), args.Error(1)
}

type orderRepoMock struct{ mock.Mock }

func (m *orderRepoMock) Insert(ctx context.Context, conn db.Conn, order *entity.Order) error {
	return m.Called(ctx, conn, order).Error(0)
}

func (m *orderRepoMock) InsertItems(ctx context.Context, conn db.Conn, items []entity.OrderItem) error {
	return m.Called(ctx, conn, items).Error(0)
}

func (m *orderRepoMock) GetWithItems(ctx context.Context, conn db.Conn, id int64) (entity.Order, error) {
	args := m.Called(ctx, conn, id)
	return args.Get(0).(entity.Order), args.Error(1)
}

func TestUnit_PlaceOrder(t *testing.T) {
	ctx := context.Background()
	books := []entity.Book{{ID: 1, PriceCents: 1000}, {ID: 2, PriceCents: 500}}
	lines := []service.OrderLine{{BookID: 1, Quantity: 2}, {BookID: 2, Quantity: 1}}

	t.Run("success", func(t *testing.T) {
		bookRepo, stockRepo, orderRepo := new(bookRepoMock), new(stockRepoMock), new(orderRepoMock)
		bookRepo.On("ListByIDs", mock.Anything, mock.Anything, []int64{1, 2}).Return(books, nil)
		orderRepo.On("Insert", mock.Anything, mock.Anything, mock.AnythingOfType("*entity.Order")).
			Run(func(args mock.Arguments) { args.Get(2).(*entity.Order).ID = 42 }).
			Return(nil)
		orderRepo.On("InsertItems", mock.Anything, mock.Anything, []entity.OrderItem{
			{OrderID: 42, BookID: 1, Quantity: 2, PriceCents: 1000},
			{OrderID: 42, BookID: 2, Quantity: 1, PriceCents: 500},
		}).Return(nil)
		stockRepo.On("Decrement", mock.Anything, mock.Anything, int64(1), 2).Return(nil)
		stockRepo.On("Decrement", mock.Anything, mock.Anything, int64(2), 1).Return(nil)

		svc := service.NewOrderService(noopdb.NewConnManager(), bookRepo, stockRepo, orderRepo)
		order, err := svc.PlaceOrder(ctx, "reader@example.com", lines)

		require.NoError(t, err)
		assert.Equal(t, int64(42), order.ID)
		assert.Equal(t, int64(2500), order.TotalCents)
		mock.AssertExpectationsForObjects(t, bookRepo, stockRepo, orderRepo)
	})

	t.Run("insufficient stock is returned", func(t *testing.T) {
		bookRepo, stockRepo, orderRepo := new(bookRepoMock), new(stockRepoMock), new(orderRepoMock)
		bookRepo.On("ListByIDs", mock.Anything, mock.Anything, []int64{1, 2}).Return(books, nil)
		orderRepo.On("Insert", mock.Anything, mock.Anything, mock.Anything).Return(nil)
		orderRepo.On("InsertItems", mock.Anything, mock.Anything, mock.Anything).Return(nil)
		stockRepo.On("Decrement", mock.Anything, mock.Anything, int64(1), 2).Return(repository.ErrInsufficientStock)

		svc := service.NewOrderService(noopdb.NewConnManager(), bookRepo, stockRepo, orderRepo)
		_, err := svc.PlaceOrder(ctx, "reader@example.com", lines)

		require.ErrorIs(t, err, repository.ErrInsufficientStock)
		stockRepo.AssertNotCalled(t, "Decrement", mock.Anything, mock.Anything, int64(2), 1)
	})

	t.Run("unknown book stops before any write", func(t *testing.T) {
		bookRepo, stockRepo, orderRepo := new(bookRepoMock), new(stockRepoMock), new(orderRepoMock)
		bookRepo.On("ListByIDs", mock.Anything, mock.Anything, []int64{1, 2}).Return(books[:1], nil)

		svc := service.NewOrderService(noopdb.NewConnManager(), bookRepo, stockRepo, orderRepo)
		_, err := svc.PlaceOrder(ctx, "reader@example.com", lines)

		require.ErrorIs(t, err, service.ErrBookNotFound)
		orderRepo.AssertNotCalled(t, "Insert", mock.Anything, mock.Anything, mock.Anything)
	})

	t.Run("empty order never opens a transaction", func(t *testing.T) {
		svc := service.NewOrderService(noopdb.NewConnManager(), new(bookRepoMock), new(stockRepoMock), new(orderRepoMock))
		_, err := svc.PlaceOrder(ctx, "reader@example.com", nil)

		require.ErrorIs(t, err, service.ErrEmptyOrder)
	})
}
