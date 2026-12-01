package db

import (
	"context"
	"database/sql"
)

type Tx interface {
	Conn

	Commit() error
	Rollback() error
}

// Conn is an interface that wraps the basic database operations.
type Conn interface {
	QueryContext(ctx context.Context, query string, args ...interface{}) (*sql.Rows, error)
	ExecContext(ctx context.Context, query string, args ...interface{}) (sql.Result, error)
	QueryRowContext(ctx context.Context, query string, args ...interface{}) *sql.Row
}

// ConnManager is interface for managing database connections.
// Unit of work may be run in a transaction or without it.
type ConnManager interface {
	// RunTx runs a unit of work in a transaction.
	RunTx(ctx context.Context, fn func(ctx context.Context, tx Tx) error) error

	// Run runs a unit of work without a transaction.
	// It is useful for read-only operations, or for performance reasons.
	Run(ctx context.Context, fn func(ctx context.Context, conn Conn) error) error

	// Close closes the connection manager and all connections.
	Close() error
}
