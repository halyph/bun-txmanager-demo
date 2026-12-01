// Package entity holds the bun models mapped to schema/schema.sql.
package entity

import (
	"time"

	"github.com/uptrace/bun"
)

type Author struct {
	bun.BaseModel `bun:"table:authors"`

	ID        int64     `bun:"id,pk,autoincrement"`
	Name      string    `bun:"name,notnull"`
	CreatedAt time.Time `bun:"created_at,nullzero,notnull,default:current_timestamp"`
}

type Book struct {
	bun.BaseModel `bun:"table:books"`

	ID         int64  `bun:"id,pk,autoincrement"`
	ISBN       string `bun:"isbn,notnull"`
	Title      string `bun:"title,notnull"`
	AuthorID   int64  `bun:"author_id,notnull"`
	PriceCents int64  `bun:"price_cents,notnull"`

	Author *Author `bun:"rel:belongs-to,join:author_id=id"`
	Stock  *Stock  `bun:"rel:has-one,join:id=book_id"`
}

type Stock struct {
	bun.BaseModel `bun:"table:stock"`

	BookID    int64     `bun:"book_id,pk"`
	Quantity  int       `bun:"quantity,notnull"`
	UpdatedAt time.Time `bun:"updated_at,nullzero,notnull,default:current_timestamp"`
}

type Order struct {
	bun.BaseModel `bun:"table:orders"`

	ID            int64     `bun:"id,pk,autoincrement"`
	CustomerEmail string    `bun:"customer_email,notnull"`
	TotalCents    int64     `bun:"total_cents,notnull"`
	CreatedAt     time.Time `bun:"created_at,nullzero,notnull,default:current_timestamp"`

	Items []OrderItem `bun:"rel:has-many,join:id=order_id"`
}

type OrderItem struct {
	bun.BaseModel `bun:"table:order_items"`

	OrderID    int64 `bun:"order_id,pk"`
	BookID     int64 `bun:"book_id,pk"`
	Quantity   int   `bun:"quantity,notnull"`
	PriceCents int64 `bun:"price_cents,notnull"`
}
