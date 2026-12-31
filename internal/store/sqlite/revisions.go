package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"coffeelog/internal/store"
)

// RevisionStore implements store.RevisionStore on SQLite.
type RevisionStore struct {
	db *sql.DB
}

// NewRevisionStore constructs a SQLite-backed RevisionStore.
func NewRevisionStore(db *sql.DB) *RevisionStore {
	return &RevisionStore{db: db}
}

// ListRevisions returns immutable revision snapshots of one catalog entity, newest version first.
func (s *RevisionStore) ListRevisions(ctx context.Context, entityType, entityID string, limit int, cursor *store.RevisionCursor) ([]store.EntityRevision, *store.RevisionCursor, error) {
	if limit <= 0 {
		limit = 25
	}
	if limit > 100 {
		limit = 100
	}
	if err := ensureCatalogEntityExists(ctx, s.db, entityType, entityID); err != nil {
		return nil, nil, err
	}

	query := `
		SELECT e.id, e.entity_type, e.entity_id, e.version, e.changed_by, u.display_name,
		       e.change_summary, e.snapshot_json, e.created_at
		FROM entity_revisions e
		LEFT JOIN users u ON u.id = e.changed_by
		WHERE e.entity_type = ? AND e.entity_id = ?
	`
	args := []any{entityType, entityID}
	if cursor != nil {
		query += ` AND e.version < ?`
		args = append(args, cursor.BeforeVersion)
	}
	query += ` ORDER BY e.version DESC LIMIT ?`
	args = append(args, limit+1)

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, nil, fmt.Errorf("list %s revisions: %w", entityType, err)
	}
	defer rows.Close()

	out := make([]store.EntityRevision, 0)
	for rows.Next() {
		var rev store.EntityRevision
		var changedBy, displayName, summary sql.NullString
		var snapshot, createdStr string
		if err := rows.Scan(
			&rev.ID, &rev.EntityType, &rev.EntityID, &rev.Version, &changedBy, &displayName,
			&summary, &snapshot, &createdStr,
		); err != nil {
			return nil, nil, fmt.Errorf("scan %s revision: %w", entityType, err)
		}
		rev.ChangedBy = changedBy.String
		rev.ChangedByDisplayName = strPtr(displayName)
		rev.ChangeSummary = strPtr(summary)
		rev.SnapshotJSON = json.RawMessage(snapshot)
		if rev.CreatedAt, err = parseTime(createdStr); err != nil {
			return nil, nil, err
		}
		out = append(out, rev)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("iterate %s revisions: %w", entityType, err)
	}

	var next *store.RevisionCursor
	if len(out) > limit {
		out = out[:limit]
		next = &store.RevisionCursor{BeforeVersion: out[limit-1].Version}
	}
	return out, next, nil
}
