# bun-txmanager-demo

A small, runnable reference for a callback-style transaction manager on top of [bun](https://bun.uptrace.dev) and PostgreSQL.

- The manager in `pkg/db` is a **copy of an existing implementation, kept as-is** so later designs can be compared against it.
- A sample bookstore service shows the typical service → repository combinations: reads, writes, write-then-read, and many writes in one transaction.
- Tests run against a real PostgreSQL 18 in Docker (testcontainers-go) and **pin down how the manager behaves today**, including its known gaps.

> [!IMPORTANT]
> **Scope.** This repo demonstrates one convention: repositories take the connection explicitly, `(ctx, conn, ...)`, and services own the transaction via a callback. It is **not** an implementation guide. The types, the manager internals, `Extract` and `noopdb` have known gaps (see [Known gaps](#known-gaps-left-as-they-are-on-purpose)) and should not be copied.

## Quick start

Requirements: Go 1.27+, and a running Docker daemon (Docker Desktop, Colima, ...).

```sh
git clone https://github.com/halyph/bun-txmanager-demo.git
cd bun-txmanager-demo
make test        # unit + integration tests, starts postgres:18-alpine once
make test-sql    # same idea, but prints every SQL statement incl. BEGIN / COMMIT / ROLLBACK
```

## How the manager is used

Services own the unit of work. Repositories receive the connection (pool or transaction) as an argument and never open transactions themselves.

```go
// Read on the pool, no transaction.
var books []entity.Book
err := connManager.Run(ctx, func(ctx context.Context, conn db.Conn) error {
	var err error
	books, err = bookRepo.ListByAuthor(ctx, conn, authorID)
	return err
})

// Writes in one transaction. Returning an error (or panicking) rolls back.
err = connManager.RunTx(ctx, func(ctx context.Context, tx db.Tx) error {
	if err := orderRepo.Insert(ctx, tx, &order); err != nil {
		return err
	}
	return stockRepo.Decrement(ctx, tx, bookID, qty)
})

// Repository side: unwrap the conn into bun's query builder.
func (r *StockRepository) Decrement(ctx context.Context, conn db.Conn, bookID int64, qty int) error {
	idb := bundb.Extract(conn) // *bun.DB (pool) or the wrapped bun.Tx
	// idb.NewUpdate()...
}
```

The API, from `pkg/db/interface.go`:

| Type | What it is |
|---|---|
| `db.Conn` | Anything that runs statements: `QueryContext`, `ExecContext`, `QueryRowContext`. |
| `db.Tx` | `db.Conn` plus `Commit` / `Rollback`. |
| `db.ConnManager` | `RunTx(ctx, fn)` runs `fn` in a transaction; `Run(ctx, fn)` runs `fn` on the pool; `Close()`. |
| `bundb.ConnManager` | The bun implementation, built on `bun.DB.RunInTx`. |
| `noopdb.ConnManager` | Calls `fn` straight away with an empty tx, for unit tests with mocked repositories. |

## Scenarios

| Scenario | Service method | Tests |
|---|---|---|
| Read repo calls on the pool | `CatalogService.BooksByAuthor` | `TestCatalog_BooksByAuthor_ReadsOnPool` |
| Write repo calls | `InventoryService.Restock` | `TestInventory_Restock_Writes` |
| Write, then read back in the same tx | `CatalogService.AddBook` | `TestCatalog_AddBook_WriteThenReadInOneTx`, `TestCatalog_AddBook_DuplicateISBN_RollsBackAuthor` |
| Many writes across 3 repositories | `OrderService.PlaceOrder` | `TestOrder_PlaceOrder_ManyWrites`, `TestOrder_PlaceOrder_Oversell_RollsBackEverything`, `TestOrder_PlaceOrder_UnknownBook` |
| Unit test, no database | `OrderService.PlaceOrder` | `TestUnit_PlaceOrder` (`noopdb` + testify mocks) |

`PlaceOrder` is the main all-or-nothing example. It reads prices, inserts the order and its lines, and decrements stock once per line. If any line oversells, the `CHECK (quantity >= 0)` constraint fails and nothing is persisted: no order, no lines, no stock change.

## Sample schema

`schema/schema.sql`, loaded into the container at startup:

```mermaid
erDiagram
    authors ||--o{ books : writes
    books ||--o| stock : "has"
    orders ||--|{ order_items : contains
    books ||--o{ order_items : "ordered as"

    authors {
        bigserial id PK
        text name UK
    }
    books {
        bigserial id PK
        text isbn UK
        text title
        bigint author_id FK
        bigint price_cents
    }
    stock {
        bigint book_id PK, FK
        int quantity "CHECK >= 0"
    }
    orders {
        bigserial id PK
        text customer_email
        bigint total_cents
    }
    order_items {
        bigint order_id PK, FK
        bigint book_id PK, FK
        int quantity
        bigint price_cents
    }
```

## Current behaviour

`pkg/service/current_behaviour_test.go` documents what the manager does today. These are facts about the copy, not the target design.

| Behaviour | Test |
|---|---|
| Writes inside `RunTx` are invisible on the pool until `COMMIT`. | `TestCurrent_UncommittedWritesAreInvisibleOnPool` |
| An error returned from `fn` rolls everything back. | `TestCurrent_ErrorRollsBack` |
| A panic in `fn` rolls back, and the panic propagates. | `TestCurrent_PanicRollsBack` |
| **No nesting guard.** A `RunTx` inside a `RunTx` opens a second transaction on a second pool connection. It can't see the outer transaction's rows, and its commit survives the outer rollback. | `TestCurrent_NestedRunTxOpensSecondTransaction` |
| **`BEGIN` runs on the request ctx.** Cancelling before `fn` returns makes `COMMIT` fail, and nothing is persisted. The error is `context.Canceled` or `sql.ErrTxDone`, depending on whether `database/sql`'s background rollback ran first. | `TestCurrent_CancelBeforeCommitRollsBack` |

To watch the nesting case in SQL:

```sh
make test-sql SQL_RUN=TestCurrent_NestedRunTx
# BEGIN     <- outer
# BEGIN     <- inner, on a second connection
# COMMIT    <- inner commits on its own
# ROLLBACK  <- outer rolls back; the inner write stays
```

### Known gaps, left as they are on purpose

- `db.Tx` exposes `Commit` / `Rollback`, so code inside `fn` could end the transaction itself.
- Repositories take `db.Conn` even for writes, so passing the pool to a write compiles.
- `bundb.Extract` panics on any type other than `*bun.DB` or the wrapped tx.
- The `noopdb` tx embeds a nil interface: calling anything on it (including `Extract`) panics.
- Cancellation isn't decoupled from the request ctx (no `context.WithoutCancel`), and there's no distinct error for an unknown commit outcome.
- No after-commit hooks and no per-transaction options (isolation, read-only, `lock_timeout`).

## Layout

| Path | Contents |
|---|---|
| `pkg/db` | `Conn`, `Tx`, `ConnManager` interfaces; `bundb` (bun manager, `Extract`); `noopdb` (unit-test manager) |
| `pkg/entity` | bun models |
| `pkg/repository` | repositories: take `(ctx, conn db.Conn)`, call `bundb.Extract(conn)` |
| `pkg/service` | services owning the unit of work, plus all tests |
| `schema/schema.sql` | sample schema |

Everything in `pkg/db` is copied as-is (only the import path changed), except `connect_bun.go`, which takes a local `db.Config` and a one-method `db.Logger` instead of the original's internal config and logger types.

## Make targets

```sh
make                                          # list targets
make test                                     # unit + integration tests (needs Docker)
make test-unit                                # unit tests only (-short): no container, integration tests skip
make test-v                                   # all tests, verbose
make test-sql                                 # run SQL_RUN tests and print their SQL
make test-sql SQL_RUN=TestOrder_PlaceOrder    # ...for a different test pattern
make check                                    # fmt-check + vet + all tests
make build | vet | fmt | tidy
```

Without make: `go test ./...`, `go test -short ./...`, and `TXDEMO_LOG_SQL=1 go test -v -run <Test> ./pkg/service/`.

testcontainers finds the Docker socket on its own. It was verified on Colima (Docker 29.5.2) without extra settings.

## Stack

- Go 1.27
- [bun](https://github.com/uptrace/bun) v1.2.11 with `pgdialect` and the `pgdriver` driver
- PostgreSQL 18 (`postgres:18-alpine`)
- [testcontainers-go](https://github.com/testcontainers/testcontainers-go) v0.45.0, [testify](https://github.com/stretchr/testify) v1.12.1
- OpenTelemetry trace API, only for the optional query-tracing hook

## License

MIT, see [LICENSE](LICENSE).
