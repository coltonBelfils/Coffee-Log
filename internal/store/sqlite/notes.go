package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"coffeelog/internal/id"
	"coffeelog/internal/store"
)

// NoteStore implements store.NoteStore on SQLite.
// Every query is strictly scoped to user_id (Layer 3 invariant).
type NoteStore struct {
	db  *sql.DB
	now func() time.Time
}

// NewNoteStore constructs a SQLite-backed NoteStore.
func NewNoteStore(db *sql.DB) *NoteStore {
	return &NoteStore{db: db, now: time.Now}
}

func ensureNoteTargetExists(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, targetType, targetID string) error {
	var query string
	switch targetType {
	case store.NoteTargetShop:
		query = `SELECT 1 FROM shops WHERE id = ?`
	case store.NoteTargetRoaster:
		query = `SELECT 1 FROM roasters WHERE id = ?`
	case store.NoteTargetBean:
		query = `SELECT 1 FROM beans WHERE id = ?`
	case store.NoteTargetMenuItem:
		query = `SELECT 1 FROM menu_items WHERE id = ?`
	default:
		return store.ErrInvalidRef
	}
	var exists int
	if err := q.QueryRowContext(ctx, query, targetID).Scan(&exists); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return store.ErrNotFound
		}
		return fmt.Errorf("check note target %s: %w", targetType, err)
	}
	return nil
}

// GetUserNote fetches the caller's strictly private note for a target entity.
func (s *NoteStore) GetUserNote(ctx context.Context, userID, targetType, targetID string) (*store.UserNote, error) {
	if err := ensureNoteTargetExists(ctx, s.db, targetType, targetID); err != nil {
		return nil, err
	}
	var n store.UserNote
	var createdStr, updatedStr string
	err := s.db.QueryRowContext(ctx, `
		SELECT id, target_type, target_id, body, version, created_at, updated_at
		FROM user_notes
		WHERE user_id = ? AND target_type = ? AND target_id = ?
	`, userID, targetType, targetID).Scan(
		&n.ID, &n.TargetType, &n.TargetID, &n.Body, &n.Version, &createdStr, &updatedStr,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, store.ErrNotFound
		}
		return nil, fmt.Errorf("get user note: %w", err)
	}
	if n.CreatedAt, err = parseTime(createdStr); err != nil {
		return nil, err
	}
	if n.UpdatedAt, err = parseTime(updatedStr); err != nil {
		return nil, err
	}
	return &n, nil
}

// UpsertUserNote creates or updates the caller's private note with optimistic version checking.
func (s *NoteStore) UpsertUserNote(ctx context.Context, userID, targetType, targetID, body string, expectedVersion *int) (*store.UserNote, error) {
	now := s.now().UTC()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin upsert note tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if err := ensureNoteTargetExists(ctx, tx, targetType, targetID); err != nil {
		return nil, err
	}

	var existingID, createdStr string
	var existingVersion int
	err = tx.QueryRowContext(ctx, `
		SELECT id, version, created_at
		FROM user_notes
		WHERE user_id = ? AND target_type = ? AND target_id = ?
	`, userID, targetType, targetID).Scan(&existingID, &existingVersion, &createdStr)

	var out store.UserNote
	if errors.Is(err, sql.ErrNoRows) {
		if expectedVersion != nil && *expectedVersion > 0 {
			return nil, store.ErrConflict
		}
		newID, idErr := id.New()
		if idErr != nil {
			return nil, fmt.Errorf("generate note id: %w", idErr)
		}
		out = store.UserNote{
			ID:         newID,
			TargetType: targetType,
			TargetID:   targetID,
			Body:       body,
			Version:    1,
			CreatedAt:  now,
			UpdatedAt:  now,
		}
		_, err = tx.ExecContext(ctx, `
			INSERT INTO user_notes (id, user_id, target_type, target_id, body, version, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		`, out.ID, userID, targetType, targetID, body, out.Version, formatTime(out.CreatedAt), formatTime(out.UpdatedAt))
		if err != nil {
			return nil, fmt.Errorf("insert user note: %w", err)
		}
	} else if err != nil {
		return nil, fmt.Errorf("lookup user note: %w", err)
	} else {
		if expectedVersion == nil || *expectedVersion != existingVersion {
			return nil, store.ErrConflict
		}
		createdAt, parseErr := parseTime(createdStr)
		if parseErr != nil {
			return nil, parseErr
		}
		out = store.UserNote{
			ID:         existingID,
			TargetType: targetType,
			TargetID:   targetID,
			Body:       body,
			Version:    existingVersion + 1,
			CreatedAt:  createdAt,
			UpdatedAt:  now,
		}
		res, updErr := tx.ExecContext(ctx, `
			UPDATE user_notes
			SET body = ?, version = ?, updated_at = ?
			WHERE id = ? AND user_id = ? AND version = ?
		`, body, out.Version, formatTime(out.UpdatedAt), existingID, userID, existingVersion)
		if updErr != nil {
			return nil, fmt.Errorf("update user note: %w", updErr)
		}
		n, _ := res.RowsAffected()
		if n == 0 {
			return nil, store.ErrConflict
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit upsert note tx: %w", err)
	}
	return &out, nil
}

// DeleteUserNote deletes the caller's strictly private note.
func (s *NoteStore) DeleteUserNote(ctx context.Context, userID, targetType, targetID string) error {
	if err := ensureNoteTargetExists(ctx, s.db, targetType, targetID); err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx, `
		DELETE FROM user_notes
		WHERE user_id = ? AND target_type = ? AND target_id = ?
	`, userID, targetType, targetID)
	if err != nil {
		return fmt.Errorf("delete user note: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete user note rows affected: %w", err)
	}
	if n == 0 {
		return store.ErrNotFound
	}
	return nil
}
