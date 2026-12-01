package service_test

// These tests pin down how the copied ConnManager behaves today, as a
// reference for later iterations. They describe behaviour; they do not claim
// it is the desired behaviour.

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/halyph/bun-txmanager-demo/pkg/db"
	"github.com/halyph/bun-txmanager-demo/pkg/entity"
)

func authorExists(t *testing.T, s services, name string) bool {
	t.Helper()

	err := connManager.Run(context.Background(), func(ctx context.Context, conn db.Conn) error {
		_, err := s.authors.GetByName(ctx, conn, name)
		return err
	})
	if errors.Is(err, sql.ErrNoRows) {
		return false
	}
	require.NoError(t, err)

	return true
}

// Writes inside RunTx are not visible on the pool until COMMIT.
func TestCurrent_UncommittedWritesAreInvisibleOnPool(t *testing.T) {
	s := newServices(t)
	ctx := context.Background()

	err := connManager.RunTx(ctx, func(ctx context.Context, tx db.Tx) error {
		if err := s.authors.Insert(ctx, tx, &entity.Author{Name: "Isaac Asimov"}); err != nil {
			return err
		}

		assert.False(t, authorExists(t, s, "Isaac Asimov"), "pool must not see the uncommitted row")
		return nil
	})
	require.NoError(t, err)

	assert.True(t, authorExists(t, s, "Isaac Asimov"), "row is visible after commit")
}

// An error returned from fn rolls back every write in it.
func TestCurrent_ErrorRollsBack(t *testing.T) {
	s := newServices(t)
	errBoom := errors.New("boom")

	err := connManager.RunTx(context.Background(), func(ctx context.Context, tx db.Tx) error {
		if err := s.authors.Insert(ctx, tx, &entity.Author{Name: "Isaac Asimov"}); err != nil {
			return err
		}
		return errBoom
	})
	require.ErrorIs(t, err, errBoom)

	assert.False(t, authorExists(t, s, "Isaac Asimov"))
}

// A panic in fn rolls back (bun's deferred Rollback) and the panic propagates.
func TestCurrent_PanicRollsBack(t *testing.T) {
	s := newServices(t)

	assert.Panics(t, func() {
		_ = connManager.RunTx(context.Background(), func(ctx context.Context, tx db.Tx) error {
			if err := s.authors.Insert(ctx, tx, &entity.Author{Name: "Isaac Asimov"}); err != nil {
				return err
			}
			panic("boom")
		})
	})

	assert.False(t, authorExists(t, s, "Isaac Asimov"))
}

// There is no nesting guard: an inner RunTx opens a second transaction on a
// second pool connection. It cannot see the outer tx's rows, and it commits
// independently, so it survives the outer rollback.
func TestCurrent_NestedRunTxOpensSecondTransaction(t *testing.T) {
	s := newServices(t)
	ctx := context.Background()
	errOuter := errors.New("outer fails after inner committed")

	err := connManager.RunTx(ctx, func(ctx context.Context, outer db.Tx) error {
		if err := s.authors.Insert(ctx, outer, &entity.Author{Name: "Outer"}); err != nil {
			return err
		}

		innerErr := connManager.RunTx(ctx, func(ctx context.Context, inner db.Tx) error {
			_, err := s.authors.GetByName(ctx, inner, "Outer")
			assert.ErrorIs(t, err, sql.ErrNoRows, "inner tx must not see the outer tx's row")

			return s.authors.Insert(ctx, inner, &entity.Author{Name: "Inner"})
		})
		require.NoError(t, innerErr)

		return errOuter
	})
	require.ErrorIs(t, err, errOuter)

	assert.False(t, authorExists(t, s, "Outer"), "outer write is rolled back")
	assert.True(t, authorExists(t, s, "Inner"), "inner write survived: it was a separate transaction")
}

// BEGIN runs on the request ctx, so database/sql ties the tx to it. Cancelling
// after the writes but before fn returns makes COMMIT fail and nothing is
// persisted. Which error comes back depends on whether database/sql's
// background rollback ran first: context.Canceled or sql.ErrTxDone.
func TestCurrent_CancelBeforeCommitRollsBack(t *testing.T) {
	s := newServices(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	err := connManager.RunTx(ctx, func(ctx context.Context, tx db.Tx) error {
		if err := s.authors.Insert(ctx, tx, &entity.Author{Name: "Isaac Asimov"}); err != nil {
			return err
		}
		cancel()
		return nil
	})
	require.Error(t, err)
	assert.True(t, errors.Is(err, context.Canceled) || errors.Is(err, sql.ErrTxDone), "got: %v", err)

	assert.False(t, authorExists(t, s, "Isaac Asimov"))
}
