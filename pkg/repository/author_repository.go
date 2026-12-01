package repository

import (
	"context"
	"fmt"

	"github.com/halyph/bun-txmanager-demo/pkg/db"
	"github.com/halyph/bun-txmanager-demo/pkg/db/bundb"
	"github.com/halyph/bun-txmanager-demo/pkg/entity"
)

type AuthorRepository struct{}

func NewAuthorRepository() *AuthorRepository {
	return &AuthorRepository{}
}

// Insert inserts the author and sets its ID and CreatedAt.
func (r *AuthorRepository) Insert(ctx context.Context, conn db.Conn, author *entity.Author) error {
	idb := bundb.Extract(conn)

	_, err := idb.NewInsert().
		Model(author).
		Returning("id, created_at").
		Exec(ctx)
	if err != nil {
		return fmt.Errorf("insert author: %w", err)
	}

	return nil
}

// GetByName returns the author with the given name, or an error wrapping sql.ErrNoRows.
func (r *AuthorRepository) GetByName(ctx context.Context, conn db.Conn, name string) (entity.Author, error) {
	idb := bundb.Extract(conn)

	var author entity.Author
	err := idb.NewSelect().
		Model(&author).
		Where("name = ?", name).
		Scan(ctx)
	if err != nil {
		return entity.Author{}, fmt.Errorf("get author by name: %w", err)
	}

	return author, nil
}
