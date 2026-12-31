package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"coffeelog/internal/store"
)

// ensureCatalogEntityExists verifies a polymorphic (type, id) reference, which SQLite cannot
// enforce with a foreign key. Unknown types yield ErrInvalidRef, missing rows ErrNotFound.
func ensureCatalogEntityExists(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, entityType, entityID string) error {
	var query string
	switch entityType {
	case store.EntityShop:
		query = `SELECT 1 FROM shops WHERE id = ?`
	case store.EntityRoaster:
		query = `SELECT 1 FROM roasters WHERE id = ?`
	case store.EntityBean:
		query = `SELECT 1 FROM beans WHERE id = ?`
	case store.EntityMenuItem:
		query = `SELECT 1 FROM menu_items WHERE id = ?`
	default:
		return store.ErrInvalidRef
	}
	var exists int
	if err := q.QueryRowContext(ctx, query, entityID).Scan(&exists); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return store.ErrNotFound
		}
		return fmt.Errorf("check catalog entity %s: %w", entityType, err)
	}
	return nil
}
