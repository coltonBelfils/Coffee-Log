package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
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
	SELECT r.id, r.shop_id, r.user_id, u.display_name, r.visibility,
	       r.overall_rating, r.coffee_quality, r.atmosphere, r.seating_comfort, r.workability,
	       r.service, r.value, r.food_and_menu, r.noise_level, r.seating_availability, r.wifi_reliability,
	       r.would_return, r.worth_a_detour,
	       r.body, r.pros, r.cons, r.version, r.created_at, r.updated_at
	FROM shop_reviews r
	JOIN users u ON u.id = r.user_id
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
	return s.GetShopReviewByUser(ctx, out.ShopID, out.UserID)
}

// GetShopReviewByUser retrieves a user's living review for a shop.
func (s *ReviewStore) GetShopReviewByUser(ctx context.Context, shopID, userID string) (*store.ShopReview, error) {
	if err := ensureShopExists(ctx, s.db, shopID); err != nil {
		return nil, err
	}
	row := s.db.QueryRowContext(ctx, `
		`+selectShopReviewColumns+`
		WHERE r.shop_id = ? AND r.user_id = ?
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

	query := selectShopReviewColumns + `
		WHERE r.shop_id = ? AND (r.visibility = 'public' OR r.user_id = ?)
	`
	args := []any{shopID, viewerUserID}
	if cursor != nil {
		ts := formatTime(cursor.UpdatedAt)
		query += ` AND (r.updated_at < ? OR (r.updated_at = ? AND r.id < ?))`
		args = append(args, ts, ts, cursor.ID)
	}
	query += ` ORDER BY r.updated_at DESC, r.id DESC LIMIT ?`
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
	coarse := []coarseColumn{
		{"overall_rating", &sum.OverallRating},
		{"coffee_quality", &sum.CoffeeQuality},
		{"atmosphere", &sum.Atmosphere},
		{"seating_comfort", &sum.SeatingComfort},
		{"workability", &sum.Workability},
		{"service", &sum.Service},
		{"value", &sum.Value},
		{"food_and_menu", &sum.FoodAndMenu},
		{"noise_level", &sum.NoiseLevel},
		{"seating_availability", &sum.SeatingAvailability},
		{"wifi_reliability", &sum.WifiReliability},
	}
	columns := []string{
		"COUNT(*)",
		"COALESCE(SUM(would_return = 0), 0)", "COALESCE(SUM(would_return = 1), 0)",
		"COALESCE(SUM(worth_a_detour = 0), 0)", "COALESCE(SUM(worth_a_detour = 1), 0)",
	}
	dest := []any{
		&sum.ReviewCount,
		&sum.WouldReturn.Negative, &sum.WouldReturn.Positive,
		&sum.WorthADetour.Negative, &sum.WorthADetour.Positive,
	}
	for _, c := range coarse {
		for level := 1; level <= 3; level++ {
			columns = append(columns, fmt.Sprintf("COALESCE(SUM(%s = %d), 0)", c.name, level))
		}
		dest = append(dest, &c.counts.Low, &c.counts.Medium, &c.counts.High)
	}
	err := s.db.QueryRowContext(ctx, `
		SELECT `+strings.Join(columns, ", ")+`
		FROM shop_reviews
		WHERE shop_id = ? AND visibility = 'public'
	`, shopID).Scan(dest...)
	if err != nil {
		return store.ShopReviewSummary{}, fmt.Errorf("aggregate shop reviews: %w", err)
	}

	if err := s.addVisitObservations(ctx, shopID, &sum); err != nil {
		return store.ShopReviewSummary{}, err
	}
	return sum, nil
}

// coarseColumn pairs a 3-level rating column with the counts it aggregates into.
type coarseColumn struct {
	name   string
	counts *store.CoarseCounts
}

// addVisitObservations folds public visits into the shop-wide observation counts and splits them
// by time of day. Bucketing happens in Go because SQLite has no IANA timezone support.
func (s *ReviewStore) addVisitObservations(ctx context.Context, shopID string, sum *store.ShopReviewSummary) error {
	var timezone string
	if err := s.db.QueryRowContext(ctx, `SELECT timezone FROM shops WHERE id = ?`, shopID).Scan(&timezone); err != nil {
		return fmt.Errorf("load shop timezone: %w", err)
	}
	loc, locErr := time.LoadLocation(timezone)
	if locErr == nil {
		sum.ObservationsByTimeOfDay = &store.ObservationsByTimeOfDay{}
	}

	rows, err := s.db.QueryContext(ctx, `
		SELECT visited_at, noise_level, seating_availability, wifi_reliability
		FROM visits
		WHERE shop_id = ? AND visibility = 'public'
	`, shopID)
	if err != nil {
		return fmt.Errorf("aggregate shop visits: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var visitedStr string
		var noise, seating, wifi sql.NullInt64
		if err := rows.Scan(&visitedStr, &noise, &seating, &wifi); err != nil {
			return fmt.Errorf("scan visit observation: %w", err)
		}
		sum.VisitCount++
		if !noise.Valid && !seating.Valid && !wifi.Valid {
			continue
		}
		countCoarse(&sum.NoiseLevel, noise)
		countCoarse(&sum.SeatingAvailability, seating)
		countCoarse(&sum.WifiReliability, wifi)

		if sum.ObservationsByTimeOfDay == nil {
			continue
		}
		visitedAt, err := parseTime(visitedStr)
		if err != nil {
			return err
		}
		part := partOfDay(sum.ObservationsByTimeOfDay, visitedAt.In(loc))
		part.VisitCount++
		countCoarse(&part.NoiseLevel, noise)
		countCoarse(&part.SeatingAvailability, seating)
		countCoarse(&part.WifiReliability, wifi)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate visit observations: %w", err)
	}
	return nil
}

func partOfDay(o *store.ObservationsByTimeOfDay, local time.Time) *store.ObservationSummary {
	switch h := local.Hour(); {
	case h >= 5 && h < 12:
		return &o.Morning
	case h >= 12 && h < 17:
		return &o.Afternoon
	default:
		return &o.Evening
	}
}

func countCoarse(c *store.CoarseCounts, rating sql.NullInt64) {
	switch rating.Int64 { // 0 when NULL
	case 1:
		c.Low++
	case 2:
		c.Medium++
	case 3:
		c.High++
	}
}

func scanShopReviewRow(row rowScanner) (*store.ShopReview, error) {
	var r store.ShopReview
	var overall, coffee, atmosphere, seatingComfort, workability sql.NullInt64
	var serviceScore, value, foodAndMenu, noise, seatingAvail, wifiRel sql.NullInt64
	var wouldReturn, worthDetour sql.NullInt64
	var body, pros, cons sql.NullString
	var createdStr, updatedStr string

	err := row.Scan(
		&r.ID, &r.ShopID, &r.UserID, &r.AuthorDisplayName, &r.Visibility,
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

// ============================================================================
// Bean Reviews
// ============================================================================

const selectBeanReviewColumns = `
	SELECT r.id, r.bean_id, r.user_id, u.display_name, r.visibility,
	       r.overall_rating, r.sensory_acidity, r.sensory_sweetness, r.sensory_body, r.sensory_clarity,
	       r.would_buy_again, r.personal_tasting_notes_json, r.brew_method, r.recipe_notes,
	       r.purchased_at_shop_id, r.roast_date, r.body, r.version, r.created_at, r.updated_at
	FROM bean_reviews r
	JOIN users u ON u.id = r.user_id
`

func ensureBeanExists(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, beanID string) error {
	var exists int
	if err := q.QueryRowContext(ctx, `SELECT 1 FROM beans WHERE id = ?`, beanID).Scan(&exists); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return store.ErrNotFound
		}
		return fmt.Errorf("check bean exists: %w", err)
	}
	return nil
}

func scanBeanReviewRow(row rowScanner) (*store.BeanReview, error) {
	var r store.BeanReview
	var overall, acidity, sweetness, bodySensory, clarity, wouldBuy sql.NullInt64
	var notesJSON string
	var brewMethod, recipeNotes, purchasedShopID, roastDate, body sql.NullString
	var createdStr, updatedStr string

	err := row.Scan(
		&r.ID, &r.BeanID, &r.UserID, &r.AuthorDisplayName, &r.Visibility,
		&overall, &acidity, &sweetness, &bodySensory, &clarity,
		&wouldBuy, &notesJSON, &brewMethod, &recipeNotes,
		&purchasedShopID, &roastDate, &body, &r.Version, &createdStr, &updatedStr,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, store.ErrNotFound
		}
		return nil, fmt.Errorf("scan bean review: %w", err)
	}

	r.OverallRating = intPtr(overall)
	r.SensoryAcidity = intPtr(acidity)
	r.SensorySweetness = intPtr(sweetness)
	r.SensoryBody = intPtr(bodySensory)
	r.SensoryClarity = intPtr(clarity)
	r.WouldBuyAgain = boolPtr(wouldBuy)
	r.BrewMethod = strPtr(brewMethod)
	r.RecipeNotes = strPtr(recipeNotes)
	r.PurchasedAtShopID = strPtr(purchasedShopID)
	r.RoastDate = strPtr(roastDate)
	r.Body = strPtr(body)
	_ = json.Unmarshal([]byte(notesJSON), &r.PersonalTastingNotes)
	if r.PersonalTastingNotes == nil {
		r.PersonalTastingNotes = []string{}
	}
	if r.CreatedAt, err = parseTime(createdStr); err != nil {
		return nil, err
	}
	if r.UpdatedAt, err = parseTime(updatedStr); err != nil {
		return nil, err
	}
	return &r, nil
}

// UpsertBeanReview creates or replaces a user's living review for a bean inside a transaction.
func (s *ReviewStore) UpsertBeanReview(ctx context.Context, review *store.BeanReview) (*store.BeanReview, error) {
	now := s.now().UTC()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin upsert bean review tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if err := ensureBeanExists(ctx, tx, review.BeanID); err != nil {
		return nil, err
	}
	if review.PurchasedAtShopID != nil {
		var exists int
		if err := tx.QueryRowContext(ctx, `SELECT 1 FROM shops WHERE id = ?`, *review.PurchasedAtShopID).Scan(&exists); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return nil, store.ErrInvalidRef
			}
			return nil, fmt.Errorf("check purchased_at_shop_id: %w", err)
		}
	}

	out := *review
	if out.PersonalTastingNotes == nil {
		out.PersonalTastingNotes = []string{}
	}
	if out.Visibility == "" {
		out.Visibility = store.VisibilityPublic
	}
	notesJSON, err := marshalJSONOrDefault(out.PersonalTastingNotes, "[]")
	if err != nil {
		return nil, err
	}

	var existingID, createdStr string
	var existingVersion int
	err = tx.QueryRowContext(ctx, `
		SELECT id, version, created_at FROM bean_reviews WHERE bean_id = ? AND user_id = ?
	`, review.BeanID, review.UserID).Scan(&existingID, &existingVersion, &createdStr)

	if errors.Is(err, sql.ErrNoRows) {
		newID, idErr := id.New()
		if idErr != nil {
			return nil, fmt.Errorf("generate bean review id: %w", idErr)
		}
		out.ID = newID
		out.Version = 1
		out.CreatedAt = now
		out.UpdatedAt = now
		_, err = tx.ExecContext(ctx, `
			INSERT INTO bean_reviews (
				id, bean_id, user_id, visibility,
				overall_rating, sensory_acidity, sensory_sweetness, sensory_body, sensory_clarity,
				would_buy_again, personal_tasting_notes_json, brew_method, recipe_notes,
				purchased_at_shop_id, roast_date, body, version, created_at, updated_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		`,
			out.ID, out.BeanID, out.UserID, out.Visibility,
			nullInt(out.OverallRating), nullInt(out.SensoryAcidity), nullInt(out.SensorySweetness),
			nullInt(out.SensoryBody), nullInt(out.SensoryClarity), nullBoolInt(out.WouldBuyAgain),
			notesJSON, nullStr(out.BrewMethod), nullStr(out.RecipeNotes),
			nullStr(out.PurchasedAtShopID), nullStr(out.RoastDate), nullStr(out.Body),
			out.Version, formatTime(out.CreatedAt), formatTime(out.UpdatedAt),
		)
		if err != nil {
			return nil, fmt.Errorf("insert bean review: %w", err)
		}
	} else if err != nil {
		return nil, fmt.Errorf("lookup existing bean review: %w", err)
	} else {
		createdAt, parseErr := parseTime(createdStr)
		if parseErr != nil {
			return nil, parseErr
		}
		out.ID = existingID
		out.Version = existingVersion + 1
		out.CreatedAt = createdAt
		out.UpdatedAt = now
		_, err = tx.ExecContext(ctx, `
			UPDATE bean_reviews SET
				visibility = ?, overall_rating = ?, sensory_acidity = ?, sensory_sweetness = ?,
				sensory_body = ?, sensory_clarity = ?, would_buy_again = ?,
				personal_tasting_notes_json = ?, brew_method = ?, recipe_notes = ?,
				purchased_at_shop_id = ?, roast_date = ?, body = ?, version = ?, updated_at = ?
			WHERE id = ?
		`,
			out.Visibility, nullInt(out.OverallRating), nullInt(out.SensoryAcidity), nullInt(out.SensorySweetness),
			nullInt(out.SensoryBody), nullInt(out.SensoryClarity), nullBoolInt(out.WouldBuyAgain),
			notesJSON, nullStr(out.BrewMethod), nullStr(out.RecipeNotes),
			nullStr(out.PurchasedAtShopID), nullStr(out.RoastDate), nullStr(out.Body),
			out.Version, formatTime(out.UpdatedAt), out.ID,
		)
		if err != nil {
			return nil, fmt.Errorf("update bean review: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit upsert bean review tx: %w", err)
	}
	return s.GetBeanReviewByUser(ctx, out.BeanID, out.UserID)
}

// GetBeanReviewByUser fetches a user's living review for a bean.
func (s *ReviewStore) GetBeanReviewByUser(ctx context.Context, beanID, userID string) (*store.BeanReview, error) {
	if err := ensureBeanExists(ctx, s.db, beanID); err != nil {
		return nil, err
	}
	return scanBeanReviewRow(s.db.QueryRowContext(ctx, `
		`+selectBeanReviewColumns+` WHERE r.bean_id = ? AND r.user_id = ?
	`, beanID, userID))
}

// ListVisibleBeanReviews returns public bean reviews plus the viewer's own private review.
func (s *ReviewStore) ListVisibleBeanReviews(ctx context.Context, beanID, viewerUserID string, limit int, cursor *store.ShopReviewCursor) ([]store.BeanReview, *store.ShopReviewCursor, error) {
	if err := ensureBeanExists(ctx, s.db, beanID); err != nil {
		return nil, nil, err
	}
	if limit <= 0 {
		limit = 25
	}
	if limit > 100 {
		limit = 100
	}

	query := selectBeanReviewColumns + `
		WHERE r.bean_id = ? AND (r.visibility = 'public' OR r.user_id = ?)
	`
	args := []any{beanID, viewerUserID}
	if cursor != nil {
		ts := formatTime(cursor.UpdatedAt)
		query += ` AND (r.updated_at < ? OR (r.updated_at = ? AND r.id < ?))`
		args = append(args, ts, ts, cursor.ID)
	}
	query += ` ORDER BY r.updated_at DESC, r.id DESC LIMIT ?`
	args = append(args, limit+1)

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, nil, fmt.Errorf("list bean reviews: %w", err)
	}
	defer rows.Close()

	items := make([]store.BeanReview, 0)
	for rows.Next() {
		r, err := scanBeanReviewRow(rows)
		if err != nil {
			return nil, nil, err
		}
		items = append(items, *r)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("iterate bean reviews: %w", err)
	}

	var next *store.ShopReviewCursor
	if len(items) > limit {
		items = items[:limit]
		last := items[limit-1]
		next = &store.ShopReviewCursor{UpdatedAt: last.UpdatedAt, ID: last.ID}
	}
	return items, next, nil
}

// DeleteBeanReview removes a user's living review for a bean.
func (s *ReviewStore) DeleteBeanReview(ctx context.Context, beanID, userID string) error {
	if err := ensureBeanExists(ctx, s.db, beanID); err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx, `DELETE FROM bean_reviews WHERE bean_id = ? AND user_id = ?`, beanID, userID)
	if err != nil {
		return fmt.Errorf("delete bean review: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete bean review rows affected: %w", err)
	}
	if n == 0 {
		return store.ErrNotFound
	}
	return nil
}

// GetBeanReviewSummary aggregates non-null distributions from public bean reviews only.
func (s *ReviewStore) GetBeanReviewSummary(ctx context.Context, beanID string) (store.BeanReviewSummary, error) {
	if err := ensureBeanExists(ctx, s.db, beanID); err != nil {
		return store.BeanReviewSummary{}, err
	}
	var sum store.BeanReviewSummary
	err := s.db.QueryRowContext(ctx, `
		SELECT
			COUNT(*),
			COALESCE(SUM(CASE WHEN overall_rating = 1 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN overall_rating = 2 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN overall_rating = 3 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN would_buy_again = 0 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN would_buy_again = 1 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN sensory_acidity = 1 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN sensory_acidity = 2 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN sensory_acidity = 3 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN sensory_sweetness = 1 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN sensory_sweetness = 2 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN sensory_sweetness = 3 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN sensory_body = 1 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN sensory_body = 2 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN sensory_body = 3 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN sensory_clarity = 1 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN sensory_clarity = 2 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN sensory_clarity = 3 THEN 1 ELSE 0 END), 0)
		FROM bean_reviews
		WHERE bean_id = ? AND visibility = 'public'
	`, beanID).Scan(
		&sum.ReviewCount,
		&sum.OverallRating.Low, &sum.OverallRating.Medium, &sum.OverallRating.High,
		&sum.WouldBuyAgain.Negative, &sum.WouldBuyAgain.Positive,
		&sum.SensoryAcidity.Low, &sum.SensoryAcidity.Medium, &sum.SensoryAcidity.High,
		&sum.SensorySweetness.Low, &sum.SensorySweetness.Medium, &sum.SensorySweetness.High,
		&sum.SensoryBody.Low, &sum.SensoryBody.Medium, &sum.SensoryBody.High,
		&sum.SensoryClarity.Low, &sum.SensoryClarity.Medium, &sum.SensoryClarity.High,
	)
	if err != nil {
		return store.BeanReviewSummary{}, fmt.Errorf("aggregate bean reviews: %w", err)
	}
	return sum, nil
}

// ============================================================================
// Menu Item Reviews
// ============================================================================

const selectMenuItemReviewColumns = `
	SELECT r.id, r.menu_item_id, r.user_id, u.display_name, r.visibility, r.rating, r.would_order_again, r.body, r.version, r.created_at, r.updated_at
	FROM menu_item_reviews r
	JOIN users u ON u.id = r.user_id
`

func ensureMenuItemExists(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, itemID string) error {
	var exists int
	if err := q.QueryRowContext(ctx, `SELECT 1 FROM menu_items WHERE id = ?`, itemID).Scan(&exists); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return store.ErrNotFound
		}
		return fmt.Errorf("check menu item exists: %w", err)
	}
	return nil
}

func scanMenuItemReviewRow(row rowScanner) (*store.MenuItemReview, error) {
	var r store.MenuItemReview
	var rating, wouldOrder sql.NullInt64
	var body sql.NullString
	var createdStr, updatedStr string

	err := row.Scan(
		&r.ID, &r.MenuItemID, &r.UserID, &r.AuthorDisplayName, &r.Visibility, &rating, &wouldOrder, &body, &r.Version, &createdStr, &updatedStr,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, store.ErrNotFound
		}
		return nil, fmt.Errorf("scan menu item review: %w", err)
	}
	r.Rating = intPtr(rating)
	r.WouldOrderAgain = boolPtr(wouldOrder)
	r.Body = strPtr(body)
	if r.CreatedAt, err = parseTime(createdStr); err != nil {
		return nil, err
	}
	if r.UpdatedAt, err = parseTime(updatedStr); err != nil {
		return nil, err
	}
	return &r, nil
}

// UpsertMenuItemReview creates or replaces a user's review for a menu item.
func (s *ReviewStore) UpsertMenuItemReview(ctx context.Context, review *store.MenuItemReview) (*store.MenuItemReview, error) {
	now := s.now().UTC()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin upsert menu item review tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if err := ensureMenuItemExists(ctx, tx, review.MenuItemID); err != nil {
		return nil, err
	}

	out := *review
	if out.Visibility == "" {
		out.Visibility = store.VisibilityPublic
	}

	var existingID, createdStr string
	var existingVersion int
	err = tx.QueryRowContext(ctx, `
		SELECT id, version, created_at FROM menu_item_reviews WHERE menu_item_id = ? AND user_id = ?
	`, review.MenuItemID, review.UserID).Scan(&existingID, &existingVersion, &createdStr)

	if errors.Is(err, sql.ErrNoRows) {
		newID, idErr := id.New()
		if idErr != nil {
			return nil, fmt.Errorf("generate menu item review id: %w", idErr)
		}
		out.ID = newID
		out.Version = 1
		out.CreatedAt = now
		out.UpdatedAt = now
		_, err = tx.ExecContext(ctx, `
			INSERT INTO menu_item_reviews (
				id, menu_item_id, user_id, visibility, rating, would_order_again, body, version, created_at, updated_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		`,
			out.ID, out.MenuItemID, out.UserID, out.Visibility,
			nullInt(out.Rating), nullBoolInt(out.WouldOrderAgain), nullStr(out.Body),
			out.Version, formatTime(out.CreatedAt), formatTime(out.UpdatedAt),
		)
		if err != nil {
			return nil, fmt.Errorf("insert menu item review: %w", err)
		}
	} else if err != nil {
		return nil, fmt.Errorf("lookup existing menu item review: %w", err)
	} else {
		createdAt, parseErr := parseTime(createdStr)
		if parseErr != nil {
			return nil, parseErr
		}
		out.ID = existingID
		out.Version = existingVersion + 1
		out.CreatedAt = createdAt
		out.UpdatedAt = now
		_, err = tx.ExecContext(ctx, `
			UPDATE menu_item_reviews SET
				visibility = ?, rating = ?, would_order_again = ?, body = ?, version = ?, updated_at = ?
			WHERE id = ?
		`,
			out.Visibility, nullInt(out.Rating), nullBoolInt(out.WouldOrderAgain), nullStr(out.Body),
			out.Version, formatTime(out.UpdatedAt), out.ID,
		)
		if err != nil {
			return nil, fmt.Errorf("update menu item review: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit upsert menu item review tx: %w", err)
	}
	return s.GetMenuItemReviewByUser(ctx, out.MenuItemID, out.UserID)
}

// GetMenuItemReviewByUser retrieves a user's review for a menu item.
func (s *ReviewStore) GetMenuItemReviewByUser(ctx context.Context, menuItemID, userID string) (*store.MenuItemReview, error) {
	if err := ensureMenuItemExists(ctx, s.db, menuItemID); err != nil {
		return nil, err
	}
	return scanMenuItemReviewRow(s.db.QueryRowContext(ctx, `
		`+selectMenuItemReviewColumns+` WHERE r.menu_item_id = ? AND r.user_id = ?
	`, menuItemID, userID))
}

// ListVisibleMenuItemReviews lists public menu item reviews plus the viewer's own private review.
func (s *ReviewStore) ListVisibleMenuItemReviews(ctx context.Context, menuItemID, viewerUserID string, limit int, cursor *store.ShopReviewCursor) ([]store.MenuItemReview, *store.ShopReviewCursor, error) {
	if err := ensureMenuItemExists(ctx, s.db, menuItemID); err != nil {
		return nil, nil, err
	}
	if limit <= 0 {
		limit = 25
	}
	if limit > 100 {
		limit = 100
	}

	query := selectMenuItemReviewColumns + `
		WHERE r.menu_item_id = ? AND (r.visibility = 'public' OR r.user_id = ?)
	`
	args := []any{menuItemID, viewerUserID}
	if cursor != nil {
		ts := formatTime(cursor.UpdatedAt)
		query += ` AND (r.updated_at < ? OR (r.updated_at = ? AND r.id < ?))`
		args = append(args, ts, ts, cursor.ID)
	}
	query += ` ORDER BY r.updated_at DESC, r.id DESC LIMIT ?`
	args = append(args, limit+1)

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, nil, fmt.Errorf("list menu item reviews: %w", err)
	}
	defer rows.Close()

	items := make([]store.MenuItemReview, 0)
	for rows.Next() {
		r, err := scanMenuItemReviewRow(rows)
		if err != nil {
			return nil, nil, err
		}
		items = append(items, *r)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("iterate menu item reviews: %w", err)
	}

	var next *store.ShopReviewCursor
	if len(items) > limit {
		items = items[:limit]
		last := items[limit-1]
		next = &store.ShopReviewCursor{UpdatedAt: last.UpdatedAt, ID: last.ID}
	}
	return items, next, nil
}

// DeleteMenuItemReview deletes a user's review for a menu item.
func (s *ReviewStore) DeleteMenuItemReview(ctx context.Context, menuItemID, userID string) error {
	if err := ensureMenuItemExists(ctx, s.db, menuItemID); err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx, `DELETE FROM menu_item_reviews WHERE menu_item_id = ? AND user_id = ?`, menuItemID, userID)
	if err != nil {
		return fmt.Errorf("delete menu item review: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete menu item review rows affected: %w", err)
	}
	if n == 0 {
		return store.ErrNotFound
	}
	return nil
}

// GetMenuItemReviewSummary aggregates public reviews for a single menu item.
func (s *ReviewStore) GetMenuItemReviewSummary(ctx context.Context, menuItemID string) (store.MenuItemReviewSummary, error) {
	if err := ensureMenuItemExists(ctx, s.db, menuItemID); err != nil {
		return store.MenuItemReviewSummary{}, err
	}
	var sum store.MenuItemReviewSummary
	err := s.db.QueryRowContext(ctx, `
		SELECT
			COUNT(*),
			COALESCE(SUM(CASE WHEN rating = 1 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN rating = 2 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN rating = 3 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN would_order_again = 0 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN would_order_again = 1 THEN 1 ELSE 0 END), 0)
		FROM menu_item_reviews
		WHERE menu_item_id = ? AND visibility = 'public'
	`, menuItemID).Scan(
		&sum.ReviewCount,
		&sum.Rating.Low, &sum.Rating.Medium, &sum.Rating.High,
		&sum.WouldOrderAgain.Negative, &sum.WouldOrderAgain.Positive,
	)
	if err != nil {
		return store.MenuItemReviewSummary{}, fmt.Errorf("aggregate menu item reviews: %w", err)
	}
	return sum, nil
}

// GetMenuItemReviewSummariesByShop aggregates public reviews for all menu items of a shop in one query.
func (s *ReviewStore) GetMenuItemReviewSummariesByShop(ctx context.Context, shopID string) (map[string]store.MenuItemReviewSummary, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT
			mr.menu_item_id,
			COUNT(*),
			COALESCE(SUM(CASE WHEN mr.rating = 1 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN mr.rating = 2 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN mr.rating = 3 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN mr.would_order_again = 0 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN mr.would_order_again = 1 THEN 1 ELSE 0 END), 0)
		FROM menu_item_reviews mr
		JOIN menu_items m ON m.id = mr.menu_item_id
		WHERE m.shop_id = ? AND mr.visibility = 'public'
		GROUP BY mr.menu_item_id
	`, shopID)
	if err != nil {
		return nil, fmt.Errorf("batch menu item review summaries: %w", err)
	}
	defer rows.Close()

	out := make(map[string]store.MenuItemReviewSummary)
	for rows.Next() {
		var itemID string
		var sum store.MenuItemReviewSummary
		if err := rows.Scan(
			&itemID, &sum.ReviewCount,
			&sum.Rating.Low, &sum.Rating.Medium, &sum.Rating.High,
			&sum.WouldOrderAgain.Negative, &sum.WouldOrderAgain.Positive,
		); err != nil {
			return nil, fmt.Errorf("scan batch menu item summary: %w", err)
		}
		out[itemID] = sum
	}
	return out, rows.Err()
}

// GetUserMenuItemReviewsByShop fetches the caller's reviews across all menu items of a shop in one query.
func (s *ReviewStore) GetUserMenuItemReviewsByShop(ctx context.Context, shopID, userID string) (map[string]store.MenuItemReview, error) {
	rows, err := s.db.QueryContext(ctx, `
		`+selectMenuItemReviewColumns+`
		JOIN menu_items m ON m.id = r.menu_item_id
		WHERE m.shop_id = ? AND r.user_id = ?
	`, shopID, userID)
	if err != nil {
		return nil, fmt.Errorf("batch user menu item reviews: %w", err)
	}
	defer rows.Close()

	out := make(map[string]store.MenuItemReview)
	for rows.Next() {
		r, err := scanMenuItemReviewRow(rows)
		if err != nil {
			return nil, err
		}
		out[r.MenuItemID] = *r
	}
	return out, rows.Err()
}
