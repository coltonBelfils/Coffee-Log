package sqlite

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	"coffeelog/internal/id"
	"coffeelog/internal/store"
)

// ShopStore implements store.ShopStore on SQLite.
type ShopStore struct {
	db *sql.DB
}

// NewShopStore constructs a SQLite-backed ShopStore.
func NewShopStore(db *sql.DB) *ShopStore {
	return &ShopStore{db: db}
}

func slugify(name string) string {
	var b strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			lastDash = false
		} else if !lastDash && b.Len() > 0 {
			b.WriteByte('-')
			lastDash = true
		}
	}
	s := strings.Trim(b.String(), "-")
	if s == "" {
		s = "shop"
	}
	if len(s) > 64 {
		s = strings.Trim(s[:64], "-")
	}
	var suffix [3]byte
	_, _ = rand.Read(suffix[:])
	return s + "-" + hex.EncodeToString(suffix[:])
}

func nullStr(p *string) sql.NullString {
	if p == nil {
		return sql.NullString{}
	}
	return sql.NullString{String: *p, Valid: true}
}

func nullBoolInt(p *bool) sql.NullInt64 {
	if p == nil {
		return sql.NullInt64{}
	}
	if *p {
		return sql.NullInt64{Int64: 1, Valid: true}
	}
	return sql.NullInt64{Int64: 0, Valid: true}
}

func nullInt(p *int) sql.NullInt64 {
	if p == nil {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: int64(*p), Valid: true}
}

func nullFloat(p *float64) sql.NullFloat64 {
	if p == nil {
		return sql.NullFloat64{}
	}
	return sql.NullFloat64{Float64: *p, Valid: true}
}

func strPtr(ns sql.NullString) *string {
	if !ns.Valid {
		return nil
	}
	v := ns.String
	return &v
}

func boolPtr(ni sql.NullInt64) *bool {
	if !ni.Valid {
		return nil
	}
	v := ni.Int64 != 0
	return &v
}

func intPtr(ni sql.NullInt64) *int {
	if !ni.Valid {
		return nil
	}
	v := int(ni.Int64)
	return &v
}

func floatPtr(nf sql.NullFloat64) *float64 {
	if !nf.Valid {
		return nil
	}
	v := nf.Float64
	return &v
}

func marshalJSONOrDefault(v any, fallback string) (string, error) {
	if v == nil {
		return fallback, nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	if len(b) == 0 || string(b) == "null" {
		return fallback, nil
	}
	return string(b), nil
}

func normalizeShopSlices(shop *store.Shop) {
	if shop.Hours == nil {
		shop.Hours = []store.ShopHoursInterval{}
	}
	if shop.ExternalRefs == nil {
		shop.ExternalRefs = []store.ShopExternalRef{}
	}
	if shop.Facts.SeatingTypes == nil {
		shop.Facts.SeatingTypes = []string{}
	}
	if shop.Facts.PaymentMethods == nil {
		shop.Facts.PaymentMethods = []string{}
	}
	if shop.Offerings == nil {
		shop.Offerings = map[string]any{}
	}
	if shop.Equipment == nil {
		shop.Equipment = map[string]any{}
	}
}

func sanitizeFTSQuery(raw string) string {
	var tokens []string
	var cur strings.Builder
	flush := func() {
		if cur.Len() > 0 {
			tokens = append(tokens, `"`+cur.String()+`"*`)
			cur.Reset()
		}
	}
	for _, r := range strings.TrimSpace(raw) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			cur.WriteRune(r)
		} else {
			flush()
		}
	}
	flush()
	return strings.Join(tokens, " ")
}

func insertEntityRevision(ctx context.Context, tx *sql.Tx, entityType, entityID string, version int, actorID string, changeSummary *string, snapshotObj any, createdAt time.Time) error {
	revID, err := id.New()
	if err != nil {
		return err
	}
	snapshot, err := json.Marshal(snapshotObj)
	if err != nil {
		return fmt.Errorf("marshal %s revision snapshot: %w", entityType, err)
	}
	var changedBy sql.NullString
	if actorID != "" {
		changedBy = sql.NullString{String: actorID, Valid: true}
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO entity_revisions (id, entity_type, entity_id, version, changed_by, change_summary, snapshot_json, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`, revID, entityType, entityID, version, changedBy, nullStr(changeSummary), string(snapshot), formatTime(createdAt))
	if err != nil {
		return fmt.Errorf("insert %s revision: %w", entityType, err)
	}
	return nil
}

func insertShopRevision(ctx context.Context, tx *sql.Tx, shop *store.Shop, actorID string, changeSummary *string) error {
	snapCopy := *shop
	snapCopy.OpenNow = nil
	return insertEntityRevision(ctx, tx, "shop", shop.ID, shop.Version, actorID, changeSummary, snapCopy, shop.UpdatedAt)
}

const selectShopColumns = `
	SELECT id, slug, name, brand_group, roaster_id, status, stay_format,
	       address_line1, address_line2, neighborhood, city, region, postal_code, country_code,
	       lat, lng, timezone, website_url, instagram_handle, maps_url, special_hours_note,
	       has_indoor_seating, has_outdoor_seating, seating_types_json, outlet_access, has_wifi,
	       laptop_policy, has_restroom, wheelchair_accessible, dog_friendly, drive_thru,
	       walk_up_window, parking_info, transit_info, payment_methods_json, price_tier,
	       offerings_json, equipment_json, version, created_by, updated_by, created_at, updated_at
	FROM shops
`

// CreateShop inserts a canonical shop row and revision v1 atomically.
func (s *ShopStore) CreateShop(ctx context.Context, shop store.Shop, actorID string, changeSummary *string) (*store.Shop, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin create shop tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if shop.Slug == "" {
		shop.Slug = slugify(shop.Name)
	}
	if shop.Timezone == "" {
		shop.Timezone = "UTC"
	}
	if shop.Status == "" {
		shop.Status = store.ShopStatusOpen
	}
	if shop.Version <= 0 {
		shop.Version = 1
	}
	normalizeShopSlices(&shop)

	seatingJSON, err := marshalJSONOrDefault(shop.Facts.SeatingTypes, "[]")
	if err != nil {
		return nil, err
	}
	paymentJSON, err := marshalJSONOrDefault(shop.Facts.PaymentMethods, "[]")
	if err != nil {
		return nil, err
	}
	offeringsJSON, err := marshalJSONOrDefault(shop.Offerings, "{}")
	if err != nil {
		return nil, err
	}
	equipmentJSON, err := marshalJSONOrDefault(shop.Equipment, "{}")
	if err != nil {
		return nil, err
	}

	var actor sql.NullString
	if actorID != "" {
		actor = sql.NullString{String: actorID, Valid: true}
		a := actorID
		shop.CreatedBy = &a
		shop.UpdatedBy = &a
	}

	_, err = tx.ExecContext(ctx, `
		INSERT INTO shops (
			id, slug, name, brand_group, roaster_id, status, stay_format,
			address_line1, address_line2, neighborhood, city, region, postal_code, country_code,
			lat, lng, timezone, website_url, instagram_handle, maps_url, special_hours_note,
			has_indoor_seating, has_outdoor_seating, seating_types_json, outlet_access, has_wifi,
			laptop_policy, has_restroom, wheelchair_accessible, dog_friendly, drive_thru,
			walk_up_window, parking_info, transit_info, payment_methods_json, price_tier,
			offerings_json, equipment_json, version, created_by, updated_by, created_at, updated_at
		) VALUES (
			?, ?, ?, ?, ?, ?, ?,
			?, ?, ?, ?, ?, ?, ?,
			?, ?, ?, ?, ?, ?, ?,
			?, ?, ?, ?, ?,
			?, ?, ?, ?, ?,
			?, ?, ?, ?, ?,
			?, ?, ?, ?, ?, ?, ?
		)
	`,
		shop.ID, shop.Slug, shop.Name, nullStr(shop.BrandGroup), nullStr(shop.RoasterID), shop.Status, nullStr(shop.StayFormat),
		nullStr(shop.AddressLine1), nullStr(shop.AddressLine2), nullStr(shop.Neighborhood), nullStr(shop.City), nullStr(shop.Region), nullStr(shop.PostalCode), nullStr(shop.CountryCode),
		nullFloat(shop.Lat), nullFloat(shop.Lng), shop.Timezone, nullStr(shop.WebsiteURL), nullStr(shop.InstagramHandle), nullStr(shop.MapsURL), nullStr(shop.SpecialHoursNote),
		nullBoolInt(shop.Facts.HasIndoorSeating), nullBoolInt(shop.Facts.HasOutdoorSeating), seatingJSON, nullStr(shop.Facts.OutletAccess), nullBoolInt(shop.Facts.HasWifi),
		nullStr(shop.Facts.LaptopPolicy), nullBoolInt(shop.Facts.HasRestroom), nullBoolInt(shop.Facts.WheelchairAccessible), nullBoolInt(shop.Facts.DogFriendly), nullBoolInt(shop.Facts.DriveThru),
		nullBoolInt(shop.Facts.WalkUpWindow), nullStr(shop.Facts.ParkingInfo), nullStr(shop.Facts.TransitInfo), paymentJSON, nullInt(shop.Facts.PriceTier),
		offeringsJSON, equipmentJSON, shop.Version, actor, actor, formatTime(shop.CreatedAt), formatTime(shop.UpdatedAt),
	)
	if err != nil {
		if isUniqueErr(err) {
			return nil, store.ErrConflict
		}
		return nil, fmt.Errorf("insert shop: %w", err)
	}

	if err := insertShopRevision(ctx, tx, &shop, actorID, changeSummary); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit create shop tx: %w", err)
	}
	return &shop, nil
}

// GetShopByID loads a canonical shop with its hours and external references.
func (s *ShopStore) GetShopByID(ctx context.Context, shopID string) (*store.Shop, error) {
	shop, err := scanShopRow(s.db.QueryRowContext(ctx, selectShopColumns+` WHERE id = ?`, shopID))
	if err != nil {
		return nil, err
	}
	if err := s.attachRelations(ctx, s.db, []*store.Shop{shop}); err != nil {
		return nil, err
	}
	return shop, nil
}

// ListShops queries canonical shops with structured filters, FTS5 search, and keyset pagination.
func (s *ShopStore) ListShops(ctx context.Context, filter store.ShopListFilter) ([]store.Shop, *store.ShopCursor, error) {
	limit := filter.Limit
	if limit <= 0 {
		limit = 25
	}
	if limit > 100 {
		limit = 100
	}

	var conds []string
	var args []any

	if filter.StayFormat != nil {
		conds = append(conds, "s.stay_format = ?")
		args = append(args, *filter.StayFormat)
	}
	if filter.HasWifi != nil {
		v := 0
		if *filter.HasWifi {
			v = 1
		}
		conds = append(conds, "s.has_wifi = ?")
		args = append(args, v)
	}
	if filter.HasOutdoorSeating != nil {
		v := 0
		if *filter.HasOutdoorSeating {
			v = 1
		}
		conds = append(conds, "s.has_outdoor_seating = ?")
		args = append(args, v)
	}
	if filter.City != nil && strings.TrimSpace(*filter.City) != "" {
		conds = append(conds, "LOWER(s.city) = LOWER(?)")
		args = append(args, strings.TrimSpace(*filter.City))
	}
	if fts := sanitizeFTSQuery(filter.Query); fts != "" {
		conds = append(conds, "s.id IN (SELECT shop_id FROM shops_fts WHERE shops_fts MATCH ?)")
		args = append(args, fts)
	}
	if filter.After != nil {
		afterTime := formatTime(filter.After.CreatedAt)
		conds = append(conds, "(s.created_at < ? OR (s.created_at = ? AND s.id < ?))")
		args = append(args, afterTime, afterTime, filter.After.ID)
	}

	query := strings.Replace(selectShopColumns, "FROM shops", "FROM shops s", 1)
	if len(conds) > 0 {
		query += " WHERE " + strings.Join(conds, " AND ")
	}
	query += " ORDER BY s.created_at DESC, s.id DESC LIMIT ?"
	args = append(args, limit+1)

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, nil, fmt.Errorf("list shops: %w", err)
	}
	defer rows.Close()

	shops := make([]store.Shop, 0)
	for rows.Next() {
		sh, err := scanShopRow(rows)
		if err != nil {
			return nil, nil, err
		}
		shops = append(shops, *sh)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("iterate shops: %w", err)
	}

	var nextCursor *store.ShopCursor
	if len(shops) > limit {
		shops = shops[:limit]
		last := shops[len(shops)-1]
		nextCursor = &store.ShopCursor{CreatedAt: last.CreatedAt, ID: last.ID}
	}

	ptrs := make([]*store.Shop, len(shops))
	for i := range shops {
		ptrs[i] = &shops[i]
	}
	if err := s.attachRelations(ctx, s.db, ptrs); err != nil {
		return nil, nil, err
	}
	return shops, nextCursor, nil
}

// UpdateShop updates canonical shop fields with optimistic concurrency and records a new revision.
func (s *ShopStore) UpdateShop(ctx context.Context, expectedVersion int, shop store.Shop, actorID string, changeSummary *string) (*store.Shop, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin update shop tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	normalizeShopSlices(&shop)
	seatingJSON, err := marshalJSONOrDefault(shop.Facts.SeatingTypes, "[]")
	if err != nil {
		return nil, err
	}
	paymentJSON, err := marshalJSONOrDefault(shop.Facts.PaymentMethods, "[]")
	if err != nil {
		return nil, err
	}
	offeringsJSON, err := marshalJSONOrDefault(shop.Offerings, "{}")
	if err != nil {
		return nil, err
	}
	equipmentJSON, err := marshalJSONOrDefault(shop.Equipment, "{}")
	if err != nil {
		return nil, err
	}

	nextVersion := expectedVersion + 1
	shop.Version = nextVersion
	var actor sql.NullString
	if actorID != "" {
		actor = sql.NullString{String: actorID, Valid: true}
		a := actorID
		shop.UpdatedBy = &a
	}

	res, err := tx.ExecContext(ctx, `
		UPDATE shops SET
			name = ?, brand_group = ?, roaster_id = ?, status = ?, stay_format = ?,
			address_line1 = ?, address_line2 = ?, neighborhood = ?, city = ?, region = ?,
			postal_code = ?, country_code = ?, lat = ?, lng = ?, timezone = ?,
			website_url = ?, instagram_handle = ?, maps_url = ?, special_hours_note = ?,
			has_indoor_seating = ?, has_outdoor_seating = ?, seating_types_json = ?, outlet_access = ?, has_wifi = ?,
			laptop_policy = ?, has_restroom = ?, wheelchair_accessible = ?, dog_friendly = ?, drive_thru = ?,
			walk_up_window = ?, parking_info = ?, transit_info = ?, payment_methods_json = ?, price_tier = ?,
			offerings_json = ?, equipment_json = ?, version = ?, updated_by = ?, updated_at = ?
		WHERE id = ? AND version = ?
	`,
		shop.Name, nullStr(shop.BrandGroup), nullStr(shop.RoasterID), shop.Status, nullStr(shop.StayFormat),
		nullStr(shop.AddressLine1), nullStr(shop.AddressLine2), nullStr(shop.Neighborhood), nullStr(shop.City), nullStr(shop.Region),
		nullStr(shop.PostalCode), nullStr(shop.CountryCode), nullFloat(shop.Lat), nullFloat(shop.Lng), shop.Timezone,
		nullStr(shop.WebsiteURL), nullStr(shop.InstagramHandle), nullStr(shop.MapsURL), nullStr(shop.SpecialHoursNote),
		nullBoolInt(shop.Facts.HasIndoorSeating), nullBoolInt(shop.Facts.HasOutdoorSeating), seatingJSON, nullStr(shop.Facts.OutletAccess), nullBoolInt(shop.Facts.HasWifi),
		nullStr(shop.Facts.LaptopPolicy), nullBoolInt(shop.Facts.HasRestroom), nullBoolInt(shop.Facts.WheelchairAccessible), nullBoolInt(shop.Facts.DogFriendly), nullBoolInt(shop.Facts.DriveThru),
		nullBoolInt(shop.Facts.WalkUpWindow), nullStr(shop.Facts.ParkingInfo), nullStr(shop.Facts.TransitInfo), paymentJSON, nullInt(shop.Facts.PriceTier),
		offeringsJSON, equipmentJSON, nextVersion, actor, formatTime(shop.UpdatedAt),
		shop.ID, expectedVersion,
	)
	if err != nil {
		return nil, fmt.Errorf("update shop: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return nil, fmt.Errorf("update shop rows affected: %w", err)
	}
	if affected == 0 {
		var exists int
		if checkErr := tx.QueryRowContext(ctx, `SELECT 1 FROM shops WHERE id = ?`, shop.ID).Scan(&exists); errors.Is(checkErr, sql.ErrNoRows) {
			return nil, store.ErrNotFound
		}
		return nil, store.ErrConflict
	}

	if err := s.attachRelations(ctx, tx, []*store.Shop{&shop}); err != nil {
		return nil, err
	}
	if err := insertShopRevision(ctx, tx, &shop, actorID, changeSummary); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit update shop tx: %w", err)
	}
	return &shop, nil
}

// ReplaceShopHours replaces weekly operating hours with optimistic concurrency and records a revision.
func (s *ShopStore) ReplaceShopHours(ctx context.Context, shopID string, expectedVersion int, intervals []store.ShopHoursInterval, specialNote *string, actorID string, now time.Time) (*store.Shop, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin replace hours tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	nextVersion := expectedVersion + 1
	var actor sql.NullString
	if actorID != "" {
		actor = sql.NullString{String: actorID, Valid: true}
	}
	res, err := tx.ExecContext(ctx, `
		UPDATE shops
		SET special_hours_note = ?, version = ?, updated_by = ?, updated_at = ?
		WHERE id = ? AND version = ?
	`, nullStr(specialNote), nextVersion, actor, formatTime(now), shopID, expectedVersion)
	if err != nil {
		return nil, fmt.Errorf("bump shop version for hours: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return nil, fmt.Errorf("hours rows affected: %w", err)
	}
	if affected == 0 {
		var exists int
		if checkErr := tx.QueryRowContext(ctx, `SELECT 1 FROM shops WHERE id = ?`, shopID).Scan(&exists); errors.Is(checkErr, sql.ErrNoRows) {
			return nil, store.ErrNotFound
		}
		return nil, store.ErrConflict
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM shop_hours WHERE shop_id = ?`, shopID); err != nil {
		return nil, fmt.Errorf("delete old shop hours: %w", err)
	}
	for _, iv := range intervals {
		hid, err := id.New()
		if err != nil {
			return nil, err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO shop_hours (id, shop_id, day_of_week, open_minute, close_minute)
			VALUES (?, ?, ?, ?, ?)
		`, hid, shopID, iv.DayOfWeek, iv.OpenMinute, iv.CloseMinute); err != nil {
			return nil, fmt.Errorf("insert shop hour interval: %w", err)
		}
	}

	shop, err := scanShopRow(tx.QueryRowContext(ctx, selectShopColumns+` WHERE id = ?`, shopID))
	if err != nil {
		return nil, err
	}
	if err := s.attachRelations(ctx, tx, []*store.Shop{shop}); err != nil {
		return nil, err
	}
	summary := "Updated operating hours"
	if err := insertShopRevision(ctx, tx, shop, actorID, &summary); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit replace hours tx: %w", err)
	}
	return shop, nil
}

// ListShopRevisions returns immutable revision snapshots ordered newest version first.
func (s *ShopStore) ListShopRevisions(ctx context.Context, shopID string, limit int, beforeVersion *int) ([]store.EntityRevision, *int, error) {
	if limit <= 0 {
		limit = 25
	}
	if limit > 100 {
		limit = 100
	}
	var exists int
	if err := s.db.QueryRowContext(ctx, `SELECT 1 FROM shops WHERE id = ?`, shopID).Scan(&exists); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil, store.ErrNotFound
		}
		return nil, nil, fmt.Errorf("verify shop exists: %w", err)
	}

	query := `
		SELECT id, entity_type, entity_id, version, changed_by, change_summary, snapshot_json, created_at
		FROM entity_revisions
		WHERE entity_type = 'shop' AND entity_id = ?
	`
	args := []any{shopID}
	if beforeVersion != nil {
		query += ` AND version < ?`
		args = append(args, *beforeVersion)
	}
	query += ` ORDER BY version DESC LIMIT ?`
	args = append(args, limit+1)

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, nil, fmt.Errorf("list shop revisions: %w", err)
	}
	defer rows.Close()

	out := make([]store.EntityRevision, 0)
	for rows.Next() {
		var rev store.EntityRevision
		var changedBy, summary sql.NullString
		var snapshot, createdStr string
		if err := rows.Scan(&rev.ID, &rev.EntityType, &rev.EntityID, &rev.Version, &changedBy, &summary, &snapshot, &createdStr); err != nil {
			return nil, nil, fmt.Errorf("scan shop revision: %w", err)
		}
		if changedBy.Valid {
			rev.ChangedBy = changedBy.String
		}
		rev.ChangeSummary = strPtr(summary)
		rev.SnapshotJSON = json.RawMessage(snapshot)
		rev.CreatedAt, err = parseTime(createdStr)
		if err != nil {
			return nil, nil, err
		}
		out = append(out, rev)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("iterate shop revisions: %w", err)
	}

	var nextBefore *int
	if len(out) > limit {
		out = out[:limit]
		v := out[len(out)-1].Version
		nextBefore = &v
	}
	return out, nextBefore, nil
}

type queryRower interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

func (s *ShopStore) attachRelations(ctx context.Context, q queryRower, shops []*store.Shop) error {
	if len(shops) == 0 {
		return nil
	}
	byID := make(map[string]*store.Shop, len(shops))
	placeholders := make([]string, len(shops))
	args := make([]any, len(shops))
	for i, sh := range shops {
		sh.Hours = []store.ShopHoursInterval{}
		sh.ExternalRefs = []store.ShopExternalRef{}
		byID[sh.ID] = sh
		placeholders[i] = "?"
		args[i] = sh.ID
	}
	inClause := strings.Join(placeholders, ",")

	hRows, err := q.QueryContext(ctx, `
		SELECT shop_id, day_of_week, open_minute, close_minute
		FROM shop_hours
		WHERE shop_id IN (`+inClause+`)
		ORDER BY day_of_week ASC, open_minute ASC
	`, args...)
	if err != nil {
		return fmt.Errorf("load shop hours: %w", err)
	}
	defer hRows.Close()
	for hRows.Next() {
		var shopID string
		var iv store.ShopHoursInterval
		if err := hRows.Scan(&shopID, &iv.DayOfWeek, &iv.OpenMinute, &iv.CloseMinute); err != nil {
			return fmt.Errorf("scan shop hour: %w", err)
		}
		if sh, ok := byID[shopID]; ok {
			sh.Hours = append(sh.Hours, iv)
		}
	}
	if err := hRows.Err(); err != nil {
		return fmt.Errorf("iterate shop hours: %w", err)
	}

	rRows, err := q.QueryContext(ctx, `
		SELECT shop_id, provider, external_id, fetched_at
		FROM shop_external_refs
		WHERE shop_id IN (`+inClause+`)
		ORDER BY provider ASC
	`, args...)
	if err != nil {
		return fmt.Errorf("load shop external refs: %w", err)
	}
	defer rRows.Close()
	for rRows.Next() {
		var shopID, fetchedStr string
		var ref store.ShopExternalRef
		if err := rRows.Scan(&shopID, &ref.Provider, &ref.ExternalID, &fetchedStr); err != nil {
			return fmt.Errorf("scan external ref: %w", err)
		}
		if t, err := parseTime(fetchedStr); err == nil {
			ref.FetchedAt = t
		}
		if sh, ok := byID[shopID]; ok {
			sh.ExternalRefs = append(sh.ExternalRefs, ref)
		}
	}
	return rRows.Err()
}

func scanShopRow(row rowScanner) (*store.Shop, error) {
	var sh store.Shop
	var brandGroup, roasterID, stayFormat sql.NullString
	var addr1, addr2, neighborhood, city, region, postal, country sql.NullString
	var lat, lng sql.NullFloat64
	var website, instagram, mapsURL, specialHours sql.NullString
	var indoor, outdoor, wifi, restroom, accessible, dog, driveThru, walkUp, priceTier sql.NullInt64
	var outlet, laptop, parking, transit sql.NullString
	var seatingJSON, paymentJSON, offeringsJSON, equipmentJSON string
	var createdBy, updatedBy sql.NullString
	var createdStr, updatedStr string

	err := row.Scan(
		&sh.ID, &sh.Slug, &sh.Name, &brandGroup, &roasterID, &sh.Status, &stayFormat,
		&addr1, &addr2, &neighborhood, &city, &region, &postal, &country,
		&lat, &lng, &sh.Timezone, &website, &instagram, &mapsURL, &specialHours,
		&indoor, &outdoor, &seatingJSON, &outlet, &wifi,
		&laptop, &restroom, &accessible, &dog, &driveThru,
		&walkUp, &parking, &transit, &paymentJSON, &priceTier,
		&offeringsJSON, &equipmentJSON, &sh.Version, &createdBy, &updatedBy, &createdStr, &updatedStr,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, store.ErrNotFound
		}
		return nil, fmt.Errorf("scan shop: %w", err)
	}

	sh.BrandGroup = strPtr(brandGroup)
	sh.RoasterID = strPtr(roasterID)
	sh.StayFormat = strPtr(stayFormat)
	sh.AddressLine1 = strPtr(addr1)
	sh.AddressLine2 = strPtr(addr2)
	sh.Neighborhood = strPtr(neighborhood)
	sh.City = strPtr(city)
	sh.Region = strPtr(region)
	sh.PostalCode = strPtr(postal)
	sh.CountryCode = strPtr(country)
	sh.Lat = floatPtr(lat)
	sh.Lng = floatPtr(lng)
	sh.WebsiteURL = strPtr(website)
	sh.InstagramHandle = strPtr(instagram)
	sh.MapsURL = strPtr(mapsURL)
	sh.SpecialHoursNote = strPtr(specialHours)

	sh.Facts = store.ShopFacts{
		HasIndoorSeating:     boolPtr(indoor),
		HasOutdoorSeating:    boolPtr(outdoor),
		OutletAccess:         strPtr(outlet),
		HasWifi:              boolPtr(wifi),
		LaptopPolicy:         strPtr(laptop),
		HasRestroom:          boolPtr(restroom),
		WheelchairAccessible: boolPtr(accessible),
		DogFriendly:          boolPtr(dog),
		DriveThru:            boolPtr(driveThru),
		WalkUpWindow:         boolPtr(walkUp),
		ParkingInfo:          strPtr(parking),
		TransitInfo:          strPtr(transit),
		PriceTier:            intPtr(priceTier),
	}

	_ = json.Unmarshal([]byte(seatingJSON), &sh.Facts.SeatingTypes)
	_ = json.Unmarshal([]byte(paymentJSON), &sh.Facts.PaymentMethods)
	_ = json.Unmarshal([]byte(offeringsJSON), &sh.Offerings)
	_ = json.Unmarshal([]byte(equipmentJSON), &sh.Equipment)
	normalizeShopSlices(&sh)

	sh.CreatedBy = strPtr(createdBy)
	sh.UpdatedBy = strPtr(updatedBy)
	if sh.CreatedAt, err = parseTime(createdStr); err != nil {
		return nil, err
	}
	if sh.UpdatedAt, err = parseTime(updatedStr); err != nil {
		return nil, err
	}
	return &sh, nil
}
