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

// VisitStore implements store.VisitStore on SQLite.
type VisitStore struct {
	db  *sql.DB
	now func() time.Time
}

// NewVisitStore constructs a SQLite-backed VisitStore.
func NewVisitStore(db *sql.DB) *VisitStore {
	return &VisitStore{db: db, now: time.Now}
}

const selectVisitWithShopColumns = `
	SELECT v.id, v.shop_id, s.name, s.timezone, v.user_id, u.display_name, v.visited_at,
	       v.stay_duration, v.what_ordered, v.noise_level, v.seating_availability,
	       v.wifi_reliability, v.note, v.visibility, v.created_at, v.updated_at
	FROM visits v
	JOIN shops s ON s.id = v.shop_id
	JOIN users u ON u.id = v.user_id
`

func scanVisitRow(row rowScanner) (*store.Visit, error) {
	var v store.Visit
	var shopTZ, stayDur, whatOrdered, note sql.NullString
	var noise, seating, wifi sql.NullInt64
	var visitedStr, createdStr, updatedStr string

	err := row.Scan(
		&v.ID, &v.ShopID, &v.ShopName, &shopTZ, &v.UserID, &v.AuthorDisplayName, &visitedStr,
		&stayDur, &whatOrdered, &noise, &seating,
		&wifi, &note, &v.Visibility, &createdStr, &updatedStr,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, store.ErrNotFound
		}
		return nil, fmt.Errorf("scan visit: %w", err)
	}
	v.ShopTimezone = strPtr(shopTZ)
	v.StayDuration = strPtr(stayDur)
	v.WhatOrdered = strPtr(whatOrdered)
	v.NoiseLevel = intPtr(noise)
	v.SeatingAvailability = intPtr(seating)
	v.WifiReliability = intPtr(wifi)
	v.Note = strPtr(note)
	if v.VisitedAt, err = parseTime(visitedStr); err != nil {
		return nil, err
	}
	if v.CreatedAt, err = parseTime(createdStr); err != nil {
		return nil, err
	}
	if v.UpdatedAt, err = parseTime(updatedStr); err != nil {
		return nil, err
	}
	return &v, nil
}

// CreateVisit inserts a timestamped shop visit check-in.
func (s *VisitStore) CreateVisit(ctx context.Context, visit store.Visit) (*store.Visit, error) {
	if err := ensureShopExists(ctx, s.db, visit.ShopID); err != nil {
		return nil, err
	}
	if visit.ID == "" {
		newID, err := id.New()
		if err != nil {
			return nil, fmt.Errorf("generate visit id: %w", err)
		}
		visit.ID = newID
	}
	now := s.now().UTC()
	if visit.CreatedAt.IsZero() {
		visit.CreatedAt = now
	}
	visit.UpdatedAt = now
	visit.VisitedAt = visit.VisitedAt.UTC()
	if visit.Visibility == "" {
		visit.Visibility = store.VisibilityPublic
	}

	_, err := s.db.ExecContext(ctx, `
		INSERT INTO visits (
			id, shop_id, user_id, visited_at, stay_duration, what_ordered,
			noise_level, seating_availability, wifi_reliability, note,
			visibility, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`,
		visit.ID, visit.ShopID, visit.UserID, formatTime(visit.VisitedAt),
		nullStr(visit.StayDuration), nullStr(visit.WhatOrdered),
		nullInt(visit.NoiseLevel), nullInt(visit.SeatingAvailability), nullInt(visit.WifiReliability),
		nullStr(visit.Note), visit.Visibility, formatTime(visit.CreatedAt), formatTime(visit.UpdatedAt),
	)
	if err != nil {
		return nil, fmt.Errorf("insert visit: %w", err)
	}
	return s.GetVisitByID(ctx, visit.ID)
}

// GetVisitByID returns one visit by ID joined with shop metadata.
func (s *VisitStore) GetVisitByID(ctx context.Context, visitID string) (*store.Visit, error) {
	return scanVisitRow(s.db.QueryRowContext(ctx, selectVisitWithShopColumns+` WHERE v.id = ?`, visitID))
}

// ListShopVisits lists public visits plus the viewer's own private visits for a shop.
func (s *VisitStore) ListShopVisits(ctx context.Context, shopID, viewerUserID string, limit int, cursor *store.VisitCursor) ([]store.Visit, *store.VisitCursor, error) {
	if err := ensureShopExists(ctx, s.db, shopID); err != nil {
		return nil, nil, err
	}
	if limit <= 0 {
		limit = 25
	}
	if limit > 100 {
		limit = 100
	}

	query := selectVisitWithShopColumns + `
		WHERE v.shop_id = ? AND (v.visibility = 'public' OR v.user_id = ?)
	`
	args := []any{shopID, viewerUserID}
	if cursor != nil {
		ts := formatTime(cursor.VisitedAt)
		query += ` AND (v.visited_at < ? OR (v.visited_at = ? AND v.id < ?))`
		args = append(args, ts, ts, cursor.ID)
	}
	query += ` ORDER BY v.visited_at DESC, v.id DESC LIMIT ?`
	args = append(args, limit+1)

	return s.queryVisitList(ctx, query, args, limit)
}

// ListUserVisits lists the caller's own visits across all shops ordered newest first.
func (s *VisitStore) ListUserVisits(ctx context.Context, userID string, limit int, cursor *store.VisitCursor) ([]store.Visit, *store.VisitCursor, error) {
	if limit <= 0 {
		limit = 25
	}
	if limit > 100 {
		limit = 100
	}

	query := selectVisitWithShopColumns + ` WHERE v.user_id = ?`
	args := []any{userID}
	if cursor != nil {
		ts := formatTime(cursor.VisitedAt)
		query += ` AND (v.visited_at < ? OR (v.visited_at = ? AND v.id < ?))`
		args = append(args, ts, ts, cursor.ID)
	}
	query += ` ORDER BY v.visited_at DESC, v.id DESC LIMIT ?`
	args = append(args, limit+1)

	return s.queryVisitList(ctx, query, args, limit)
}

func (s *VisitStore) queryVisitList(ctx context.Context, query string, args []any, limit int) ([]store.Visit, *store.VisitCursor, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, nil, fmt.Errorf("list visits: %w", err)
	}
	defer rows.Close()

	items := make([]store.Visit, 0)
	for rows.Next() {
		v, err := scanVisitRow(rows)
		if err != nil {
			return nil, nil, err
		}
		items = append(items, *v)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("iterate visits: %w", err)
	}

	var next *store.VisitCursor
	if len(items) > limit {
		items = items[:limit]
		last := items[limit-1]
		next = &store.VisitCursor{VisitedAt: last.VisitedAt, ID: last.ID}
	}
	return items, next, nil
}

// UpdateVisit updates an existing visit row.
func (s *VisitStore) UpdateVisit(ctx context.Context, visit store.Visit) (*store.Visit, error) {
	visit.UpdatedAt = s.now().UTC()
	visit.VisitedAt = visit.VisitedAt.UTC()
	res, err := s.db.ExecContext(ctx, `
		UPDATE visits SET
			visited_at = ?, stay_duration = ?, what_ordered = ?,
			noise_level = ?, seating_availability = ?, wifi_reliability = ?,
			note = ?, visibility = ?, updated_at = ?
		WHERE id = ?
	`,
		formatTime(visit.VisitedAt), nullStr(visit.StayDuration), nullStr(visit.WhatOrdered),
		nullInt(visit.NoiseLevel), nullInt(visit.SeatingAvailability), nullInt(visit.WifiReliability),
		nullStr(visit.Note), visit.Visibility, formatTime(visit.UpdatedAt),
		visit.ID,
	)
	if err != nil {
		return nil, fmt.Errorf("update visit: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return nil, fmt.Errorf("update visit rows affected: %w", err)
	}
	if n == 0 {
		return nil, store.ErrNotFound
	}
	return s.GetVisitByID(ctx, visit.ID)
}

// DeleteVisit removes a visit row.
func (s *VisitStore) DeleteVisit(ctx context.Context, visitID string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM visits WHERE id = ?`, visitID)
	if err != nil {
		return fmt.Errorf("delete visit: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete visit rows affected: %w", err)
	}
	if n == 0 {
		return store.ErrNotFound
	}
	return nil
}
