package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"coffeelog/internal/store"
)

// PhotoStore implements store.PhotoStore on SQLite.
type PhotoStore struct {
	db *sql.DB
}

// NewPhotoStore constructs a SQLite-backed PhotoStore.
func NewPhotoStore(db *sql.DB) *PhotoStore {
	return &PhotoStore{db: db}
}

// CreatePhoto inserts a photo metadata row.
func (s *PhotoStore) CreatePhoto(ctx context.Context, p store.Photo) error {
	var uploadedBy, caption sql.NullString
	var width, height sql.NullInt64
	if p.UploadedBy != "" {
		uploadedBy = sql.NullString{String: p.UploadedBy, Valid: true}
	}
	if p.Caption != nil {
		caption = sql.NullString{String: *p.Caption, Valid: true}
	}
	if p.Width != nil {
		width = sql.NullInt64{Int64: int64(*p.Width), Valid: true}
	}
	if p.Height != nil {
		height = sql.NullInt64{Int64: int64(*p.Height), Valid: true}
	}

	_, err := s.db.ExecContext(ctx, `
		INSERT INTO photos (
			id, uploaded_by, target_type, target_id, category, visibility,
			blob_key, thumb_key, mime_type, width, height, size_bytes, caption, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, p.ID, uploadedBy, p.TargetType, p.TargetID, p.Category, p.Visibility,
		p.BlobKey, p.ThumbKey, p.MIMEType, width, height, p.SizeBytes, caption, formatTime(p.CreatedAt))
	if err != nil {
		if isUniqueErr(err) {
			return store.ErrConflict
		}
		return fmt.Errorf("insert photo: %w", err)
	}
	return nil
}

// GetPhotoByID fetches a photo metadata row by ID.
func (s *PhotoStore) GetPhotoByID(ctx context.Context, id string) (*store.Photo, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, uploaded_by, target_type, target_id, category, visibility,
		       blob_key, thumb_key, mime_type, width, height, size_bytes, caption, created_at
		FROM photos
		WHERE id = ?
	`, id)
	return scanPhoto(row)
}

// ListPhotosByTarget returns photos attached to a target entity ordered oldest first.
func (s *PhotoStore) ListPhotosByTarget(ctx context.Context, targetType, targetID string) ([]store.Photo, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, uploaded_by, target_type, target_id, category, visibility,
		       blob_key, thumb_key, mime_type, width, height, size_bytes, caption, created_at
		FROM photos
		WHERE target_type = ? AND target_id = ?
		ORDER BY created_at ASC, id ASC
	`, targetType, targetID)
	if err != nil {
		return nil, fmt.Errorf("list photos: %w", err)
	}
	defer rows.Close()

	out := make([]store.Photo, 0)
	for rows.Next() {
		p, err := scanPhoto(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate photos: %w", err)
	}
	return out, nil
}

// DeletePhoto removes a photo metadata row, returning store.ErrNotFound if absent.
func (s *PhotoStore) DeletePhoto(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM photos WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete photo: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete photo rows affected: %w", err)
	}
	if affected == 0 {
		return store.ErrNotFound
	}
	return nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanPhoto(row rowScanner) (*store.Photo, error) {
	var p store.Photo
	var uploadedBy, caption sql.NullString
	var width, height sql.NullInt64
	var createdStr string

	err := row.Scan(
		&p.ID, &uploadedBy, &p.TargetType, &p.TargetID, &p.Category, &p.Visibility,
		&p.BlobKey, &p.ThumbKey, &p.MIMEType, &width, &height, &p.SizeBytes, &caption, &createdStr,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, store.ErrNotFound
		}
		return nil, fmt.Errorf("scan photo: %w", err)
	}
	if uploadedBy.Valid {
		p.UploadedBy = uploadedBy.String
	}
	if caption.Valid {
		v := caption.String
		p.Caption = &v
	}
	if width.Valid {
		v := int(width.Int64)
		p.Width = &v
	}
	if height.Valid {
		v := int(height.Int64)
		p.Height = &v
	}
	if p.CreatedAt, err = parseTime(createdStr); err != nil {
		return nil, err
	}
	return &p, nil
}
