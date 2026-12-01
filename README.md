# bun transaction manager demo

A standalone copy of an existing bun transaction manager, plus a
small bookstore service that exercises it against a real PostgreSQL 18 in
Docker (testcontainers-go).

This repo is a **reference**. The manager code under `pkg/db` is copied as-is
so later iterations can be compared against it. The tests document how it
behaves today, including the parts that are known gaps.

## Layout

```
pkg/db/interface.go        Conn, Tx, ConnManager interfaces          (copied as-is)
pkg/db/bundb/manager.go    bun ConnManager: RunTx, Run, Close        (copied as-is)
pkg/db/bundb/connection.go bunTx wrapper and Extract(conn) bun.IDB   (copied as-is)
pkg/db/noopdb/noop.go      no-op ConnManager for unit tests          (copied as-is)
pkg/db/connect_bun.go      ConnectBun + query logger/tracer hooks    (adapted, see below)
schema/schema.sql          sample bookstore schema
pkg/entity                 bun models
pkg/repository             repositories: take (ctx, conn db.Conn), call bundb.Extract(conn)
pkg/service                services: own the unit of work via Run / RunTx
```

"Copied as-is" means the only change is the import path (now
`github.com/halyph/bun-txmanager-demo/pkg/db`).

`connect_bun.go` is the one adapted file. The original takes a config struct
and a logger from internal packages. Here it takes a local `db.Config` (the
same fields that ConnectBun reads) and a one-method `db.Logger`. The query
logging and tracing hooks are unchanged. `sqlCleanUp` and `getFirstToken`
were copied from the original project's `connect_pg.go`.

## How the manager is used

```go
// read: pool, no transaction
err := connManager.Run(ctx, func(ctx context.Context, conn db.Conn) error {
    books, err = bookRepo.ListByAuthor(ctx, conn, authorID)
    return err
})

// write: one transaction; returning an error (or panicking) rolls back
err := connManager.RunTx(ctx, func(ctx context.Context, tx db.Tx) error {
    if err := orderRepo.Insert(ctx, tx, &order); err != nil {
        return err
    }
    return stockRepo.Decrement(ctx, tx, bookID, qty)
})

// repository side
func (r *StockRepository) Decrement(ctx context.Context, conn db.Conn, bookID int64, qty int) error {
    idb := bundb.Extract(conn) // *bun.DB or the wrapped bun.Tx
    ...
}
```

## Scenarios

| Scenario | Service method | Test |
|---|---|---|
| Read repo calls (pool) | `CatalogService.BooksByAuthor` | `TestCatalog_BooksByAuthor_ReadsOnPool` |
| Write repo calls | `InventoryService.Restock` | `TestInventory_Restock_Writes` |
| Write, then read back in the same tx | `CatalogService.AddBook` | `TestCatalog_AddBook_WriteThenReadInOneTx`, `TestCatalog_AddBook_DuplicateISBN_RollsBackAuthor` |
| Many writes across 3 repositories | `OrderService.PlaceOrder` | `TestOrder_PlaceOrder_ManyWrites`, `TestOrder_PlaceOrder_Oversell_RollsBackEverything`, `TestOrder_PlaceOrder_UnknownBook` |
| Unit test with `noopdb` and mocked repos | `OrderService.PlaceOrder` | `TestUnit_PlaceOrder` |

## Current behaviour of the manager (`current_behaviour_test.go`)

These tests describe what the copied manager does today. They do not claim this is the target design.

- Writes inside `RunTx` are invisible on the pool until `COMMIT`.
- An error or panic in `fn` rolls everything back. A panic still propagates.
- **There's no nesting guard.** A `RunTx` inside a `RunTx` opens a second transaction on a second pool connection. It can't see the outer transaction's rows, and its commit survives the outer rollback.
- **`BEGIN` runs on the request ctx.** If the ctx is cancelled before `fn` returns, `COMMIT` fails and nothing is persisted. The error is `context.Canceled` or `sql.ErrTxDone`, depending on whether `database/sql`'s background rollback ran first.

Other things that are left as they are on purpose:
- `db.Tx` exposes `Commit`/`Rollback`.
- Repositories take `db.Conn` even for writes.
- `Extract` panics on unknown types.
- `noopdb`'s tx panics if anything calls it.

## Running

Requires Go 1.27+ and a running Docker daemon (Docker Desktop, Colima, ...).

```sh
make                               # list targets
make test                          # unit + integration (starts postgres:18-alpine once)
make test-unit                     # unit tests only, no Docker
make test-sql                      # print SQL, including BEGIN / COMMIT / ROLLBACK
make test-sql SQL_RUN=TestCurrent_NestedRunTx
                                   # e.g. shows BEGIN, BEGIN, COMMIT (inner), ROLLBACK (outer)
make check                         # fmt-check + vet + all tests
```

Without make: `go test ./...`, `go test -short ./...`, and `TXDEMO_LOG_SQL=1 go test -v -run <Test> ./pkg/service/`.

testcontainers finds the Docker socket on its own; it was verified on Colima (Docker 29.5.2) without extra settings.

## License

MIT, see [LICENSE](LICENSE).
