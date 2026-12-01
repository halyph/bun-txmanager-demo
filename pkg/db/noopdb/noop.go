package noopdb

import (
	"context"

	"example.com/txdemo/pkg/db"
)

type noopTx struct {
	db.Tx
}

type noopConn struct {
	db.Conn
}

type ConnManager struct{}

func NewConnManager() *ConnManager {
	return new(ConnManager)
}

func (m *ConnManager) RunTx(ctx context.Context, fn func(ctx context.Context, tx db.Tx) error) error {
	return fn(ctx, &noopTx{})
}

func (m *ConnManager) Run(ctx context.Context, fn func(ctx context.Context, conn db.Conn) error) error {
	return fn(ctx, &noopConn{})
}

func (m *ConnManager) Close() error {
	return nil
}
