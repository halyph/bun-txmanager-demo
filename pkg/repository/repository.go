// Package repository holds the bun repositories. Every method takes the
// connection as an argument (pool or transaction) and unwraps it with
// bundb.Extract.
package repository

import (
	"errors"

	"github.com/uptrace/bun/driver/pgdriver"
)

var (
	// ErrInsufficientStock is returned when a decrement would make stock negative.
	ErrInsufficientStock = errors.New("insufficient stock")
	// ErrStockNotFound is returned when a book has no stock row.
	ErrStockNotFound = errors.New("stock not found")
)

// pgCode returns the PostgreSQL SQLSTATE of err, or "" if err is not a server error.
func pgCode(err error) string {
	var pgErr pgdriver.Error
	if errors.As(err, &pgErr) {
		return pgErr.Field('C')
	}

	return ""
}

const sqlStateCheckViolation = "23514"
