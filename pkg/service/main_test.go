package service_test

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/uptrace/bun"

	"github.com/halyph/bun-txmanager-demo/pkg/db"
	"github.com/halyph/bun-txmanager-demo/pkg/db/bundb"
	"github.com/halyph/bun-txmanager-demo/pkg/repository"
	"github.com/halyph/bun-txmanager-demo/pkg/service"
)

// One PostgreSQL container is shared by all integration tests in this package.
// Run with -short to skip it (unit tests still run).
var (
	bunDB       *bun.DB
	connManager *bundb.ConnManager
)

func TestMain(m *testing.M) {
	flag.Parse()

	if testing.Short() {
		os.Exit(m.Run())
	}

	ctx := context.Background()

	ctr, err := postgres.Run(ctx, "postgres:18-alpine",
		postgres.WithDatabase("bookstore"),
		postgres.WithUsername("demo"),
		postgres.WithPassword("demo"),
		postgres.WithInitScripts(filepath.Join("..", "..", "schema", "schema.sql")),
		postgres.BasicWaitStrategies(),
	)
	if err != nil {
		fmt.Fprintf(os.Stderr, "start postgres: %v\n", err)
		os.Exit(1)
	}

	code := run(ctx, m, ctr)

	if err := testcontainers.TerminateContainer(ctr); err != nil {
		fmt.Fprintf(os.Stderr, "terminate postgres: %v\n", err)
	}

	os.Exit(code)
}

func run(ctx context.Context, m *testing.M, ctr *postgres.PostgresContainer) int {
	host, err := ctr.Host(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "container host: %v\n", err)
		return 1
	}

	port, err := ctr.MappedPort(ctx, "5432/tcp")
	if err != nil {
		fmt.Fprintf(os.Stderr, "container port: %v\n", err)
		return 1
	}

	bunDB = db.ConnectBun(db.Config{
		User:       "demo",
		Password:   "demo",
		Host:       host,
		Port:       int(port.Num()),
		Name:       "bookstore",
		LogQueries: os.Getenv("TXDEMO_LOG_SQL") == "1",
		PoolSize:   10,
		MaxConnAge: time.Hour,
	}, nil, stdoutLogger{})
	connManager = bundb.NewConnManager(bunDB)
	defer connManager.Close()

	return m.Run()
}

// stdoutLogger prints SQL when TXDEMO_LOG_SQL=1, so BEGIN/COMMIT/ROLLBACK are visible.
type stdoutLogger struct{}

func (stdoutLogger) Info(_ context.Context, msg string) {
	fmt.Println("SQL:", msg)
}

// services bundles the real repositories and services wired to the shared ConnManager.
type services struct {
	authors   *repository.AuthorRepository
	books     *repository.BookRepository
	stock     *repository.StockRepository
	orders    *repository.OrderRepository
	catalog   *service.CatalogService
	inventory *service.InventoryService
	order     *service.OrderService
}

// newServices skips in -short mode, empties all tables and returns freshly wired services.
func newServices(t *testing.T) services {
	t.Helper()

	if testing.Short() {
		t.Skip("integration test: needs Docker")
	}

	_, err := bunDB.ExecContext(context.Background(),
		"TRUNCATE order_items, orders, stock, books, authors RESTART IDENTITY CASCADE")
	if err != nil {
		t.Fatalf("truncate: %v", err)
	}

	s := services{
		authors: repository.NewAuthorRepository(),
		books:   repository.NewBookRepository(),
		stock:   repository.NewStockRepository(),
		orders:  repository.NewOrderRepository(),
	}
	s.catalog = service.NewCatalogService(connManager, s.authors, s.books, s.stock)
	s.inventory = service.NewInventoryService(connManager, s.stock)
	s.order = service.NewOrderService(connManager, s.books, s.stock, s.orders)

	return s
}
