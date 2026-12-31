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

// ReviewStore implements store.ReviewStore on SQLite.
type ReviewStore struct {
	db  *sql.DB
	now func() time.Time
}

// NewReviewStore constructs a SQLite-backed ReviewStore.
func NewReviewStore(db *sql.DB) *ReviewStore {
	return &ReviewStore{
		db:  db,
		now: time.Now,
	}
}

const selectShopReviewColumns = `
	id, shop_id, user_id, visibility,
	overall_rating, coffee_quality, atmosphere, seating_comfort, workability,
	service, value, food_and_menu, noise_level, seating_availability, wifi_reliability,
	would_return, worth_a_detour,
	body, pros, cons, version, created_at, updated_at
`

func ensureShopExists(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, shopID string) error {
	var exists int
	if err := q.QueryRowContext(ctx, `SELECT 1 FROM shops WHERE id = ?`, shopID).Scan(&exists); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return store.ErrNotFound
		}
		return fmt.Errorf("check shop exists: %w", err)
	}
	return nil
}

// UpsertShopReview creates or replaces a user's living review for a shop inside a transaction.
// Pointer fields set to nil clear the stored column back to NULL (Not yet rated).
func (s *ReviewStore) UpsertShopReview(ctx context.Context, review *store.ShopReview) (*store.ShopReview, error) {
	now := s.now().UTC()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin upsert review tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if err := ensureShopExists(ctx, tx, review.ShopID); err != nil {
		return nil, err
	}

	var existingID, createdStr string
	var existingVersion int
	err = tx.QueryRowContext(ctx, `
		SELECT id, version, created_at
		FROM shop_reviews
		WHERE shop_id = ? AND user_id = ?
	`, review.ShopID, review.UserID).Scan(&existingID, &existingVersion, &createdStr)

	out := *review
	if errors.Is(err, sql.ErrNoRows) {
		newID, idErr := id.New()
		if idErr != nil {
			return nil, fmt.Errorf("generate review id: %w", idErr)
		}
		out.ID = newID
		out.Version = 1
		out.CreatedAt = now
		out.UpdatedAt = now
		if out.Visibility == "" {
			out.Visibility = store.VisibilityPublic
		}
		_, err = tx.ExecContext(ctx, `
			INSERT INTO shop_reviews (
				id, shop_id, user_id, visibility,
				overall_rating, coffee_quality, atmosphere, seating_comfort, workability,
				service, value, food_and_menu, noise_level, seating_availability, wifi_reliability,
				would_return, worth_a_detour,
				body, pros, cons, version, created_at, updated_at
			) VALUES (
				?, ?, ?, ?,
				?, ?, ?, ?, ?,
				?, ?, ?, ?, ?, ?,
				?, ?,
				?, ?, ?, ?, ?, ?
			)
		`,
			out.ID, out.ShopID, out.UserID, out.Visibility,
			nullInt(out.OverallRating), nullInt(out.CoffeeQuality), nullInt(out.Atmosphere), nullInt(out.SeatingComfort), nullInt(out.Workability),
			nullInt(out.Service), nullInt(out.Value), nullInt(out.FoodAndMenu), nullInt(out.NoiseLevel), nullInt(out.SeatingAvailability), nullInt(out.WifiReliability),
			nullBoolInt(out.WouldReturn), nullBoolInt(out.WorthADetour),
			nullStr(out.Body), nullStr(out.Pros), nullStr(out.Cons), out.Version, formatTime(out.CreatedAt), formatTime(out.UpdatedAt),
		)
		if err != nil {
			return nil, fmt.Errorf("insert shop review: %w", err)
		}
	} else if err != nil {
		return nil, fmt.Errorf("lookup existing shop review: %w", err)
	} else {
		createdAt, parseErr := parseTime(createdStr)
		if parseErr != nil {
			return nil, parseErr
		}
		out.ID = existingID
		out.Version = existingVersion + 1
		out.CreatedAt = createdAt
		out.UpdatedAt = now
		if out.Visibility == "" {
			out.Visibility = store.VisibilityPublic
		}
		_, err = tx.ExecContext(ctx, `
			UPDATE shop_reviews
			SET visibility = ?,
				overall_rating = ?, coffee_quality = ?, atmosphere = ?, seating_comfort = ?, workability = ?,
				service = ?, value = ?, food_and_menu = ?, noise_level = ?, seating_availability = ?, wifi_reliability = ?,
				would_return = ?, worth_a_detour = ?,
				body = ?, pros = ?, cons = ?, version = ?, updated_at = ?
			WHERE id = ?
		`,
			out.Visibility,
			nullInt(out.OverallRating), nullInt(out.CoffeeQuality), nullInt(out.Atmosphere), nullInt(out.SeatingComfort), nullInt(out.Workability),
			nullInt(out.Service), nullInt(out.Value), nullInt(out.FoodAndMenu), nullInt(out.NoiseLevel), nullInt(out.SeatingAvailability), nullInt(out.WifiReliability),
			nullBoolInt(out.WouldReturn), nullBoolInt(out.WorthADetour),
			nullStr(out.Body), nullStr(out.Pros), nullStr(out.Cons), out.Version, formatTime(out.UpdatedAt),
			out.ID,
		)
		if err != nil {
			return nil, fmt.Errorf("update shop review: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit upsert review tx: %w", err)
	}
	return &out, nil
}

// GetShopReviewByUser retrieves a user's living review for a shop.
func (s *ReviewStore) GetShopReviewByUser(ctx context.Context, shopID, userID string) (*store.ShopReview, error) {
	if err := ensureShopExists(ctx, s.db, shopID); err != nil {
		return nil, err
	}
	row := s.db.QueryRowContext(ctx, `
		SELECT `+selectShopReviewColumns+`
		FROM shop_reviews
		WHERE shop_id = ? AND user_id = ?
	`, shopID, userID)
	return scanShopReviewRow(row)
}

// ListVisibleShopReviews returns public reviews plus the viewer's own private review for a shop.
func (s *ReviewStore) ListVisibleShopReviews(ctx context.Context, shopID, viewerUserID string, limit int, cursor *store.ShopReviewCursor) ([]store.ShopReview, *store.ShopReviewCursor, error) {
	if err := ensureShopExists(ctx, s.db, shopID); err != nil {
		return nil, nil, err
	}
	if limit <= 0 {
		limit = 25
	}
	if limit > 100 {
		limit = 100
	}

	query := `
		SELECT ` + selectShopReviewColumns + `
		FROM shop_reviews
		WHERE shop_id = ? AND (visibility = 'public' OR user_id = ?)
	`
	args := []any{shopID, viewerUserID}
	if cursor != nil {
		ts := formatTime(cursor.UpdatedAt)
		query += ` AND (updated_at < ? OR (updated_at = ? AND id < ?))`
		args = append(args, ts, ts, cursor.ID)
	}
	query += ` ORDER BY updated_at DESC, id DESC LIMIT ?`
	args = append(args, limit+1)

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, nil, fmt.Errorf("list shop reviews: %w", err)
	}
	defer rows.Close()

	items := make([]store.ShopReview, 0)
	for rows.Next() {
		r, err := scanShopReviewRow(rows)
		if err != nil {
			return nil, nil, err
		}
		items = append(items, *r)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("iterate shop reviews: %w", err)
	}

	var next *store.ShopReviewCursor
	if len(items) > limit {
		items = items[:limit]
		last := items[limit-1]
		next = &store.ShopReviewCursor{UpdatedAt: last.UpdatedAt, ID: last.ID}
	}
	return items, next, nil
}

// DeleteShopReview removes a user's living review for a shop.
func (s *ReviewStore) DeleteShopReview(ctx context.Context, shopID, userID string) error {
	if err := ensureShopExists(ctx, s.db, shopID); err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx, `
		DELETE FROM shop_reviews
		WHERE shop_id = ? AND user_id = ?
	`, shopID, userID)
	if err != nil {
		return fmt.Errorf("delete shop review: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete shop review rows affected: %w", err)
	}
	if n == 0 {
		return store.ErrNotFound
	}
	return nil
}

// GetShopReviewSummary aggregates non-null distributions from public reviews and public visits.
func (s *ReviewStore) GetShopReviewSummary(ctx context.Context, shopID string) (store.ShopReviewSummary, error) {
	if err := ensureShopExists(ctx, s.db, shopID); err != nil {
		return store.ShopReviewSummary{}, err
	}
	var sum store.ShopReviewSummary

	err := s.db.QueryRowContext(ctx, `
		SELECT
			COUNT(*),
			COALESCE(SUM(CASE WHEN overall_rating = 1 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN overall_rating = 2 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN overall_rating = 3 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN coffee_quality = 1 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN coffee_quality = 2 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN coffee_quality = 3 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN would_return = 0 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN would_return = 1 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN worth_a_detour = 0 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN worth_a_detour = 1 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN noise_level = 1 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN noise_level = 2 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN noise_level = 3 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN seating_availability = 1 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN seating_availability = 2 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN seating_availability = 3 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN wifi_reliability = 1 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN wifi_reliability = 2 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN wifi_reliability = 3 THEN 1 ELSE 0 END), 0)
		FROM shop_reviews
		WHERE shop_id = ? AND visibility = 'public'
	`, shopID).Scan(
		&sum.ReviewCount,
		&sum.OverallRating.Low, &sum.OverallRating.Medium, &sum.OverallRating.High,
		&sum.CoffeeQuality.Low, &sum.CoffeeQuality.Medium, &sum.CoffeeQuality.High,
		&sum.WouldReturn.Negative, &sum.WouldReturn.Positive,
		&sum.WorthADetour.Negative, &sum.WorthADetour.Positive,
		&sum.NoiseLevel.Low, &sum.NoiseLevel.Medium, &sum.NoiseLevel.High,
		&sum.SeatingAvailability.Low, &sum.SeatingAvailability.Medium, &sum.SeatingAvailability.High,
		&sum.WifiReliability.Low, &sum.WifiReliability.Medium, &sum.WifiReliability.High,
	)
	if err != nil {
		return store.ShopReviewSummary{}, fmt.Errorf("aggregate shop reviews: %w", err)
	}

	var vNoise, vSeating, vWifi store.CoarseCounts
	err = s.db.QueryRowContext(ctx, `
		SELECT
			COUNT(*),
			COALESCE(SUM(CASE WHEN noise_level = 1 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN noise_level = 2 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN noise_level = 3 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN seating_availability = 1 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN seating_availability = 2 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN seating_availability = 3 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN wifi_reliability = 1 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN wifi_reliability = 2 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN wifi_reliability = 3 THEN 1 ELSE 0 END), 0)
		FROM visits
		WHERE shop_id = ? AND visibility = 'public'
	`, shopID).Scan(
		&sum.VisitCount,
		&vNoise.Low, &vNoise.Medium, &vNoise.High,
		&vSeating.Low, &vSeating.Medium, &vSeating.High,
		&vWifi.Low, &vWifi.Medium, &vWifi.High,
	)
	if err != nil {
		return store.ShopReviewSummary{}, fmt.Errorf("aggregate shop visits: %w", err)
	}

	sum.NoiseLevel.Low += vNoise.Low
	sum.NoiseLevel.Medium += vNoise.Medium
	sum.NoiseLevel.High += vNoise.High

	sum.SeatingAvailability.Low += vSeating.Low
	sum.SeatingAvailability.Medium += vSeating.Medium
	sum.SeatingAvailability.High += vSeating.High

	sum.WifiReliability.Low += vWifi.Low
	sum.WifiReliability.Medium += vWifi.Medium
	sum.WifiReliability.High += vWifi.High

	return sum, nil
}

func scanShopReviewRow(row rowScanner) (*store.ShopReview, error) {
	var r store.ShopReview
	var overall, coffee, atmosphere, seatingComfort, workability sql.NullInt64
	var serviceScore, value, foodAndMenu, noise, seatingAvail, wifiRel sql.NullInt64
	var wouldReturn, worthDetour sql.NullInt64
	var body, pros, cons sql.NullString
	var createdStr, updatedStr string

	err := row.Scan(
		&r.ID, &r.ShopID, &r.UserID, &r.Visibility,
		&overall, &coffee, &atmosphere, &seatingComfort, &workability,
		&serviceScore, &value, &foodAndMenu, &noise, &seatingAvail, &wifiRel,
		&wouldReturn, &worthDetour,
		&body, &pros, &cons, &r.Version, &createdStr, &updatedStr,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, store.ErrNotFound
		}
		return nil, fmt.Errorf("scan shop review: %w", err)
	}

	r.OverallRating = intPtr(overall)
	r.CoffeeQuality = intPtr(coffee)
	r.Atmosphere = intPtr(atmosphere)
	r.SeatingComfort = intPtr(seatingComfort)
	r.Workability = intPtr(workability)
	r.Service = intPtr(serviceScore)
	r.Value = intPtr(value)
	r.FoodAndMenu = intPtr(foodAndMenu)
	r.NoiseLevel = intPtr(noise)
	r.SeatingAvailability = intPtr(seatingAvail)
	r.WifiReliability = intPtr(wifiRel)
	r.WouldReturn = boolPtr(wouldReturn)
	r.WorthADetour = boolPtr(worthDetour)
	r.Body = strPtr(body)
	r.Pros = strPtr(pros)
	r.Cons = strPtr(cons)

	if r.CreatedAt, err = parseTime(createdStr); err != nil {
		return nil, err
	}
	if r.UpdatedAt, err = parseTime(updatedStr); err != nil {
		return nil, err
	}
	return &r, nil
}
