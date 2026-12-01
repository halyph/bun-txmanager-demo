package bundb

import (
	"context"
	"fmt"

	"github.com/uptrace/bun"

	"github.com/halyph/bun-txmanager-demo/pkg/db"
)

type ConnManager struct {
	db *bun.DB
}

func NewConnManager(db *bun.DB) *ConnManager {
	return &ConnManager{db: db}
}

func (m *ConnManager) Close() error {
	return m.db.Close()
}

func (m *ConnManager) RunTx(ctx context.Context, fn func(ctx context.Context, tx db.Tx) error) error {
	err := m.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		return fn(ctx, &bunTx{tx})
	})
	if err != nil {
		return fmt.Errorf("executing transaction: %w", err)
	}

	return nil
}

func (m *ConnManager) Run(ctx context.Context, fn func(ctx context.Context, conn db.Conn) error) error {
	return fn(ctx, m.db)
}
