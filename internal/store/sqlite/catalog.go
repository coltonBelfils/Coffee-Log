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

// CatalogStore implements store.CatalogStore on SQLite.
type CatalogStore struct {
	db *sql.DB
}

// NewCatalogStore constructs a SQLite-backed CatalogStore.
func NewCatalogStore(db *sql.DB) *CatalogStore {
	return &CatalogStore{db: db}
}

func escapeLikePattern(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + r.Replace(strings.TrimSpace(s)) + "%"
}

func normalizeBeanSlices(b *store.Bean) {
	if b.RoasterTastingNotes == nil {
		b.RoasterTastingNotes = []string{}
	}
	if b.Origins == nil {
		b.Origins = []store.BeanOrigin{}
	}
}

func strValOrEmpty(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func strPtrOrNilIfEmpty(s string) *string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	v := s
	return &v
}

const selectRoasterColumns = `
	SELECT id, slug, name, city, region, country_code, website_url, description,
	       version, created_by, updated_by, created_at, updated_at
	FROM roasters
`

func scanRoasterRow(row rowScanner) (*store.Roaster, error) {
	var r store.Roaster
	var city, region, country, website sql.NullString
	var description string
	var createdBy, updatedBy sql.NullString
	var createdStr, updatedStr string

	err := row.Scan(
		&r.ID, &r.Slug, &r.Name, &city, &region, &country, &website, &description,
		&r.Version, &createdBy, &updatedBy, &createdStr, &updatedStr,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, store.ErrNotFound
		}
		return nil, fmt.Errorf("scan roaster: %w", err)
	}
	r.City = strPtr(city)
	r.Region = strPtr(region)
	r.CountryCode = strPtr(country)
	r.WebsiteURL = strPtr(website)
	r.Description = strPtrOrNilIfEmpty(description)
	r.CreatedBy = strPtr(createdBy)
	r.UpdatedBy = strPtr(updatedBy)
	if r.CreatedAt, err = parseTime(createdStr); err != nil {
		return nil, err
	}
	if r.UpdatedAt, err = parseTime(updatedStr); err != nil {
		return nil, err
	}
	return &r, nil
}

// CreateRoaster inserts a canonical roaster row and revision v1 atomically.
func (s *CatalogStore) CreateRoaster(ctx context.Context, roaster store.Roaster, actorID string, changeSummary *string) (*store.Roaster, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin create roaster tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if roaster.Slug == "" {
		roaster.Slug = slugify(roaster.Name)
	}
	if roaster.Version <= 0 {
		roaster.Version = 1
	}

	var actor sql.NullString
	if actorID != "" {
		actor = sql.NullString{String: actorID, Valid: true}
		a := actorID
		roaster.CreatedBy = &a
		roaster.UpdatedBy = &a
	}

	_, err = tx.ExecContext(ctx, `
		INSERT INTO roasters (
			id, slug, name, city, region, country_code, website_url, description,
			version, created_by, updated_by, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`,
		roaster.ID, roaster.Slug, roaster.Name, nullStr(roaster.City), nullStr(roaster.Region),
		nullStr(roaster.CountryCode), nullStr(roaster.WebsiteURL), strValOrEmpty(roaster.Description),
		roaster.Version, actor, actor, formatTime(roaster.CreatedAt), formatTime(roaster.UpdatedAt),
	)
	if err != nil {
		if isUniqueErr(err) {
			return nil, store.ErrConflict
		}
		return nil, fmt.Errorf("insert roaster: %w", err)
	}

	if err := insertEntityRevision(ctx, tx, "roaster", roaster.ID, roaster.Version, actorID, changeSummary, roaster, roaster.UpdatedAt); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit create roaster tx: %w", err)
	}
	return &roaster, nil
}

// GetRoasterByID fetches a canonical roaster by ID.
func (s *CatalogStore) GetRoasterByID(ctx context.Context, roasterID string) (*store.Roaster, error) {
	return scanRoasterRow(s.db.QueryRowContext(ctx, selectRoasterColumns+` WHERE id = ?`, roasterID))
}

// ListRoasters returns paginated canonical roasters with optional FTS5 search.
func (s *CatalogStore) ListRoasters(ctx context.Context, filter store.RoasterListFilter) ([]store.Roaster, *store.RoasterCursor, error) {
	limit := filter.Limit
	if limit <= 0 {
		limit = 25
	}
	if limit > 100 {
		limit = 100
	}

	var conds []string
	var args []any
	if fts := sanitizeFTSQuery(filter.Query); fts != "" {
		conds = append(conds, "r.id IN (SELECT roaster_id FROM roasters_fts WHERE roasters_fts MATCH ?)")
		args = append(args, fts)
	}
	if filter.After != nil {
		ts := formatTime(filter.After.CreatedAt)
		conds = append(conds, "(r.created_at < ? OR (r.created_at = ? AND r.id < ?))")
		args = append(args, ts, ts, filter.After.ID)
	}

	query := strings.Replace(selectRoasterColumns, "FROM roasters", "FROM roasters r", 1)
	if len(conds) > 0 {
		query += " WHERE " + strings.Join(conds, " AND ")
	}
	query += " ORDER BY r.created_at DESC, r.id DESC LIMIT ?"
	args = append(args, limit+1)

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, nil, fmt.Errorf("list roasters: %w", err)
	}
	defer rows.Close()

	items := make([]store.Roaster, 0)
	for rows.Next() {
		r, err := scanRoasterRow(rows)
		if err != nil {
			return nil, nil, err
		}
		items = append(items, *r)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("iterate roasters: %w", err)
	}

	var next *store.RoasterCursor
	if len(items) > limit {
		items = items[:limit]
		last := items[limit-1]
		next = &store.RoasterCursor{CreatedAt: last.CreatedAt, ID: last.ID}
	}
	return items, next, nil
}

// UpdateRoaster updates a canonical roaster with optimistic concurrency and records a revision.
func (s *CatalogStore) UpdateRoaster(ctx context.Context, expectedVersion int, roaster store.Roaster, actorID string, changeSummary *string) (*store.Roaster, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin update roaster tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	nextVersion := expectedVersion + 1
	roaster.Version = nextVersion
	var actor sql.NullString
	if actorID != "" {
		actor = sql.NullString{String: actorID, Valid: true}
		a := actorID
		roaster.UpdatedBy = &a
	}

	res, err := tx.ExecContext(ctx, `
		UPDATE roasters SET
			name = ?, city = ?, region = ?, country_code = ?, website_url = ?, description = ?,
			version = ?, updated_by = ?, updated_at = ?
		WHERE id = ? AND version = ?
	`,
		roaster.Name, nullStr(roaster.City), nullStr(roaster.Region), nullStr(roaster.CountryCode),
		nullStr(roaster.WebsiteURL), strValOrEmpty(roaster.Description),
		nextVersion, actor, formatTime(roaster.UpdatedAt),
		roaster.ID, expectedVersion,
	)
	if err != nil {
		return nil, fmt.Errorf("update roaster: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return nil, fmt.Errorf("update roaster rows affected: %w", err)
	}
	if affected == 0 {
		var exists int
		if checkErr := tx.QueryRowContext(ctx, `SELECT 1 FROM roasters WHERE id = ?`, roaster.ID).Scan(&exists); errors.Is(checkErr, sql.ErrNoRows) {
			return nil, store.ErrNotFound
		}
		return nil, store.ErrConflict
	}

	if err := insertEntityRevision(ctx, tx, "roaster", roaster.ID, roaster.Version, actorID, changeSummary, roaster, roaster.UpdatedAt); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit update roaster tx: %w", err)
	}
	return &roaster, nil
}

const selectBeanColumns = `
	SELECT b.id, b.roaster_id, r.name, b.slug, b.name,
	       b.roast_level, b.roast_style, b.processing_method, b.varietal,
	       b.is_blend, b.is_decaf, b.decaf_method, b.roaster_tasting_notes_json,
	       b.status, b.description, b.version, b.created_by, b.updated_by,
	       b.created_at, b.updated_at
	FROM beans b
	JOIN roasters r ON r.id = b.roaster_id
`

func scanBeanRow(row rowScanner) (*store.Bean, error) {
	var b store.Bean
	var roastLevel, roastStyle, procMethod, varietal, decafMethod sql.NullString
	var isBlend, isDecaf int
	var notesJSON, description string
	var createdBy, updatedBy sql.NullString
	var createdStr, updatedStr string

	err := row.Scan(
		&b.ID, &b.RoasterID, &b.RoasterName, &b.Slug, &b.Name,
		&roastLevel, &roastStyle, &procMethod, &varietal,
		&isBlend, &isDecaf, &decafMethod, &notesJSON,
		&b.Status, &description, &b.Version, &createdBy, &updatedBy,
		&createdStr, &updatedStr,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, store.ErrNotFound
		}
		return nil, fmt.Errorf("scan bean: %w", err)
	}

	b.RoastLevel = strPtr(roastLevel)
	b.RoastStyle = strPtr(roastStyle)
	b.ProcessingMethod = strPtr(procMethod)
	b.Varietal = strPtr(varietal)
	b.IsBlend = isBlend != 0
	b.IsDecaf = isDecaf != 0
	b.DecafMethod = strPtr(decafMethod)
	b.Description = strPtrOrNilIfEmpty(description)
	b.CreatedBy = strPtr(createdBy)
	b.UpdatedBy = strPtr(updatedBy)
	_ = json.Unmarshal([]byte(notesJSON), &b.RoasterTastingNotes)
	normalizeBeanSlices(&b)

	if b.CreatedAt, err = parseTime(createdStr); err != nil {
		return nil, err
	}
	if b.UpdatedAt, err = parseTime(updatedStr); err != nil {
		return nil, err
	}
	return &b, nil
}

func attachBeanOrigins(ctx context.Context, q queryRower, beans []*store.Bean) error {
	if len(beans) == 0 {
		return nil
	}
	byID := make(map[string]*store.Bean, len(beans))
	placeholders := make([]string, len(beans))
	args := make([]any, len(beans))
	for i, b := range beans {
		b.Origins = []store.BeanOrigin{}
		byID[b.ID] = b
		placeholders[i] = "?"
		args[i] = b.ID
	}

	rows, err := q.QueryContext(ctx, `
		SELECT bean_id, country, region, farm_or_producer, elevation_meters_min, elevation_meters_max, percentage
		FROM bean_origins
		WHERE bean_id IN (`+strings.Join(placeholders, ",")+`)
		ORDER BY rowid ASC
	`, args...)
	if err != nil {
		return fmt.Errorf("load bean origins: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var beanID string
		var o store.BeanOrigin
		var region, farm sql.NullString
		var elevMin, elevMax, pct sql.NullInt64
		if err := rows.Scan(&beanID, &o.Country, &region, &farm, &elevMin, &elevMax, &pct); err != nil {
			return fmt.Errorf("scan bean origin: %w", err)
		}
		o.Region = strPtr(region)
		o.FarmOrProducer = strPtr(farm)
		o.ElevationMetersMin = intPtr(elevMin)
		o.ElevationMetersMax = intPtr(elevMax)
		o.Percentage = intPtr(pct)
		if b, ok := byID[beanID]; ok {
			b.Origins = append(b.Origins, o)
		}
	}
	return rows.Err()
}

func replaceBeanOrigins(ctx context.Context, tx *sql.Tx, beanID string, origins []store.BeanOrigin) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM bean_origins WHERE bean_id = ?`, beanID); err != nil {
		return fmt.Errorf("delete old bean origins: %w", err)
	}
	for _, o := range origins {
		oid, err := id.New()
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `
			INSERT INTO bean_origins (
				id, bean_id, country, region, farm_or_producer,
				elevation_meters_min, elevation_meters_max, percentage
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		`, oid, beanID, o.Country, nullStr(o.Region), nullStr(o.FarmOrProducer),
			nullInt(o.ElevationMetersMin), nullInt(o.ElevationMetersMax), nullInt(o.Percentage),
		)
		if err != nil {
			return fmt.Errorf("insert bean origin: %w", err)
		}
	}
	return nil
}

func ensureRoasterExists(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, roasterID string) (string, error) {
	var name string
	if err := q.QueryRowContext(ctx, `SELECT name FROM roasters WHERE id = ?`, roasterID).Scan(&name); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", store.ErrInvalidRef
		}
		return "", fmt.Errorf("check roaster exists: %w", err)
	}
	return name, nil
}

func boolToInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

// CreateBean inserts a canonical bean, its origins, and revision v1 atomically.
func (s *CatalogStore) CreateBean(ctx context.Context, bean store.Bean, actorID string, changeSummary *string) (*store.Bean, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin create bean tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	roasterName, err := ensureRoasterExists(ctx, tx, bean.RoasterID)
	if err != nil {
		return nil, err
	}
	bean.RoasterName = roasterName

	if bean.Slug == "" {
		bean.Slug = slugify(bean.Name)
	}
	if bean.Status == "" {
		bean.Status = store.BeanStatusInStock
	}
	if bean.Version <= 0 {
		bean.Version = 1
	}
	normalizeBeanSlices(&bean)

	notesJSON, err := marshalJSONOrDefault(bean.RoasterTastingNotes, "[]")
	if err != nil {
		return nil, err
	}

	var actor sql.NullString
	if actorID != "" {
		actor = sql.NullString{String: actorID, Valid: true}
		a := actorID
		bean.CreatedBy = &a
		bean.UpdatedBy = &a
	}

	_, err = tx.ExecContext(ctx, `
		INSERT INTO beans (
			id, roaster_id, slug, name, roast_level, roast_style, processing_method, varietal,
			is_blend, is_decaf, decaf_method, roaster_tasting_notes_json, status, description,
			version, created_by, updated_by, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`,
		bean.ID, bean.RoasterID, bean.Slug, bean.Name, nullStr(bean.RoastLevel), nullStr(bean.RoastStyle),
		nullStr(bean.ProcessingMethod), nullStr(bean.Varietal), boolToInt(bean.IsBlend), boolToInt(bean.IsDecaf),
		nullStr(bean.DecafMethod), notesJSON, bean.Status, strValOrEmpty(bean.Description),
		bean.Version, actor, actor, formatTime(bean.CreatedAt), formatTime(bean.UpdatedAt),
	)
	if err != nil {
		if isUniqueErr(err) {
			return nil, store.ErrConflict
		}
		return nil, fmt.Errorf("insert bean: %w", err)
	}

	if err := replaceBeanOrigins(ctx, tx, bean.ID, bean.Origins); err != nil {
		return nil, err
	}
	if err := insertEntityRevision(ctx, tx, "bean", bean.ID, bean.Version, actorID, changeSummary, bean, bean.UpdatedAt); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit create bean tx: %w", err)
	}
	return &bean, nil
}

// GetBeanByID loads a canonical bean with its roaster name and origins.
func (s *CatalogStore) GetBeanByID(ctx context.Context, beanID string) (*store.Bean, error) {
	bean, err := scanBeanRow(s.db.QueryRowContext(ctx, selectBeanColumns+` WHERE b.id = ?`, beanID))
	if err != nil {
		return nil, err
	}
	if err := attachBeanOrigins(ctx, s.db, []*store.Bean{bean}); err != nil {
		return nil, err
	}
	return bean, nil
}

// ListBeans queries canonical beans with structured filters, origin/tasting-note filters, FTS5 q, and keyset cursor.
func (s *CatalogStore) ListBeans(ctx context.Context, filter store.BeanListFilter) ([]store.Bean, *store.BeanCursor, error) {
	limit := filter.Limit
	if limit <= 0 {
		limit = 25
	}
	if limit > 100 {
		limit = 100
	}

	var conds []string
	var args []any

	if filter.RoasterID != nil && strings.TrimSpace(*filter.RoasterID) != "" {
		conds = append(conds, "b.roaster_id = ?")
		args = append(args, strings.TrimSpace(*filter.RoasterID))
	}
	if filter.RoastLevel != nil && strings.TrimSpace(*filter.RoastLevel) != "" {
		conds = append(conds, "b.roast_level = ?")
		args = append(args, strings.TrimSpace(*filter.RoastLevel))
	}
	if filter.RoastStyle != nil && strings.TrimSpace(*filter.RoastStyle) != "" {
		conds = append(conds, "b.roast_style = ?")
		args = append(args, strings.TrimSpace(*filter.RoastStyle))
	}
	if filter.ProcessingMethod != nil && strings.TrimSpace(*filter.ProcessingMethod) != "" {
		conds = append(conds, "b.processing_method = ?")
		args = append(args, strings.TrimSpace(*filter.ProcessingMethod))
	}
	if filter.Status != nil && strings.TrimSpace(*filter.Status) != "" {
		conds = append(conds, "b.status = ?")
		args = append(args, strings.TrimSpace(*filter.Status))
	}
	if filter.IsDecaf != nil {
		conds = append(conds, "b.is_decaf = ?")
		args = append(args, boolToInt(*filter.IsDecaf))
	}
	if filter.IsBlend != nil {
		conds = append(conds, "b.is_blend = ?")
		args = append(args, boolToInt(*filter.IsBlend))
	}
	if filter.OriginCountry != nil && strings.TrimSpace(*filter.OriginCountry) != "" {
		conds = append(conds, `EXISTS (SELECT 1 FROM bean_origins bo WHERE bo.bean_id = b.id AND LOWER(bo.country) LIKE LOWER(?) ESCAPE '\')`)
		args = append(args, escapeLikePattern(*filter.OriginCountry))
	}
	if filter.TastingNote != nil && strings.TrimSpace(*filter.TastingNote) != "" {
		conds = append(conds, `EXISTS (SELECT 1 FROM json_each(b.roaster_tasting_notes_json) je WHERE LOWER(je.value) LIKE LOWER(?) ESCAPE '\')`)
		args = append(args, escapeLikePattern(*filter.TastingNote))
	}
	if fts := sanitizeFTSQuery(filter.Query); fts != "" {
		conds = append(conds, "b.id IN (SELECT bean_id FROM beans_fts WHERE beans_fts MATCH ?)")
		args = append(args, fts)
	}
	if filter.After != nil {
		ts := formatTime(filter.After.CreatedAt)
		conds = append(conds, "(b.created_at < ? OR (b.created_at = ? AND b.id < ?))")
		args = append(args, ts, ts, filter.After.ID)
	}

	query := selectBeanColumns
	if len(conds) > 0 {
		query += " WHERE " + strings.Join(conds, " AND ")
	}
	query += " ORDER BY b.created_at DESC, b.id DESC LIMIT ?"
	args = append(args, limit+1)

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, nil, fmt.Errorf("list beans: %w", err)
	}
	defer rows.Close()

	beans := make([]store.Bean, 0)
	for rows.Next() {
		b, err := scanBeanRow(rows)
		if err != nil {
			return nil, nil, err
		}
		beans = append(beans, *b)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("iterate beans: %w", err)
	}

	var next *store.BeanCursor
	if len(beans) > limit {
		beans = beans[:limit]
		last := beans[limit-1]
		next = &store.BeanCursor{CreatedAt: last.CreatedAt, ID: last.ID}
	}

	ptrs := make([]*store.Bean, len(beans))
	for i := range beans {
		ptrs[i] = &beans[i]
	}
	if err := attachBeanOrigins(ctx, s.db, ptrs); err != nil {
		return nil, nil, err
	}
	return beans, next, nil
}

// UpdateBean updates a canonical bean and replaces origins with optimistic concurrency.
func (s *CatalogStore) UpdateBean(ctx context.Context, expectedVersion int, bean store.Bean, actorID string, changeSummary *string) (*store.Bean, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin update bean tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	roasterName, err := ensureRoasterExists(ctx, tx, bean.RoasterID)
	if err != nil {
		return nil, err
	}
	bean.RoasterName = roasterName

	normalizeBeanSlices(&bean)
	notesJSON, err := marshalJSONOrDefault(bean.RoasterTastingNotes, "[]")
	if err != nil {
		return nil, err
	}

	nextVersion := expectedVersion + 1
	bean.Version = nextVersion
	var actor sql.NullString
	if actorID != "" {
		actor = sql.NullString{String: actorID, Valid: true}
		a := actorID
		bean.UpdatedBy = &a
	}

	res, err := tx.ExecContext(ctx, `
		UPDATE beans SET
			roaster_id = ?, name = ?, roast_level = ?, roast_style = ?, processing_method = ?,
			varietal = ?, is_blend = ?, is_decaf = ?, decaf_method = ?,
			roaster_tasting_notes_json = ?, status = ?, description = ?,
			version = ?, updated_by = ?, updated_at = ?
		WHERE id = ? AND version = ?
	`,
		bean.RoasterID, bean.Name, nullStr(bean.RoastLevel), nullStr(bean.RoastStyle), nullStr(bean.ProcessingMethod),
		nullStr(bean.Varietal), boolToInt(bean.IsBlend), boolToInt(bean.IsDecaf), nullStr(bean.DecafMethod),
		notesJSON, bean.Status, strValOrEmpty(bean.Description),
		nextVersion, actor, formatTime(bean.UpdatedAt),
		bean.ID, expectedVersion,
	)
	if err != nil {
		return nil, fmt.Errorf("update bean: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return nil, fmt.Errorf("update bean rows affected: %w", err)
	}
	if affected == 0 {
		var exists int
		if checkErr := tx.QueryRowContext(ctx, `SELECT 1 FROM beans WHERE id = ?`, bean.ID).Scan(&exists); errors.Is(checkErr, sql.ErrNoRows) {
			return nil, store.ErrNotFound
		}
		return nil, store.ErrConflict
	}

	if err := replaceBeanOrigins(ctx, tx, bean.ID, bean.Origins); err != nil {
		return nil, err
	}
	if err := insertEntityRevision(ctx, tx, "bean", bean.ID, bean.Version, actorID, changeSummary, bean, bean.UpdatedAt); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit update bean tx: %w", err)
	}
	return &bean, nil
}

// ListShopBeans returns all beans carried or served at a shop, joined with bean & roaster metadata.
func (s *CatalogStore) ListShopBeans(ctx context.Context, shopID string) ([]store.ShopBean, error) {
	if err := ensureShopExists(ctx, s.db, shopID); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT sb.shop_id, sb.bean_id, sb.availability, sb.bag_size_grams, sb.bag_price_cents,
		       sb.currency, sb.last_confirmed_at,
		       b.id, b.roaster_id, r.name, b.slug, b.name,
		       b.roast_level, b.roast_style, b.processing_method, b.varietal,
		       b.is_blend, b.is_decaf, b.decaf_method, b.roaster_tasting_notes_json,
		       b.status, b.description, b.version, b.created_by, b.updated_by,
		       b.created_at, b.updated_at
		FROM shop_beans sb
		JOIN beans b ON b.id = sb.bean_id
		JOIN roasters r ON r.id = b.roaster_id
		WHERE sb.shop_id = ?
		ORDER BY CASE sb.availability
			WHEN 'both' THEN 1
			WHEN 'on_bar' THEN 2
			WHEN 'retail_bag' THEN 3
			ELSE 4
		END ASC, b.name ASC
	`, shopID)
	if err != nil {
		return nil, fmt.Errorf("list shop beans: %w", err)
	}
	defer rows.Close()

	links := make([]store.ShopBean, 0)
	beanPtrs := make([]*store.Bean, 0)
	for rows.Next() {
		var sb store.ShopBean
		var bagSize, bagPrice sql.NullInt64
		var currency, confirmedStr sql.NullString
		var b store.Bean
		var roastLevel, roastStyle, procMethod, varietal, decafMethod sql.NullString
		var isBlend, isDecaf int
		var notesJSON, description string
		var createdBy, updatedBy sql.NullString
		var createdStr, updatedStr string

		err := rows.Scan(
			&sb.ShopID, &sb.BeanID, &sb.Availability, &bagSize, &bagPrice,
			&currency, &confirmedStr,
			&b.ID, &b.RoasterID, &b.RoasterName, &b.Slug, &b.Name,
			&roastLevel, &roastStyle, &procMethod, &varietal,
			&isBlend, &isDecaf, &decafMethod, &notesJSON,
			&b.Status, &description, &b.Version, &createdBy, &updatedBy,
			&createdStr, &updatedStr,
		)
		if err != nil {
			return nil, fmt.Errorf("scan shop bean: %w", err)
		}
		sb.BagSizeGrams = intPtr(bagSize)
		sb.BagPriceCents = intPtr(bagPrice)
		sb.Currency = strPtr(currency)
		if confirmedStr.Valid {
			t, err := parseTime(confirmedStr.String)
			if err != nil {
				return nil, err
			}
			sb.LastConfirmedAt = &t
		}
		b.RoastLevel = strPtr(roastLevel)
		b.RoastStyle = strPtr(roastStyle)
		b.ProcessingMethod = strPtr(procMethod)
		b.Varietal = strPtr(varietal)
		b.IsBlend = isBlend != 0
		b.IsDecaf = isDecaf != 0
		b.DecafMethod = strPtr(decafMethod)
		b.Description = strPtrOrNilIfEmpty(description)
		b.CreatedBy = strPtr(createdBy)
		b.UpdatedBy = strPtr(updatedBy)
		_ = json.Unmarshal([]byte(notesJSON), &b.RoasterTastingNotes)
		normalizeBeanSlices(&b)
		if b.CreatedAt, err = parseTime(createdStr); err != nil {
			return nil, err
		}
		if b.UpdatedAt, err = parseTime(updatedStr); err != nil {
			return nil, err
		}
		sb.Bean = &b
		links = append(links, sb)
		beanPtrs = append(beanPtrs, sb.Bean)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate shop beans: %w", err)
	}
	if err := attachBeanOrigins(ctx, s.db, beanPtrs); err != nil {
		return nil, err
	}
	return links, nil
}

// ListBeanShops returns all shops carrying a bean.
func (s *CatalogStore) ListBeanShops(ctx context.Context, beanID string) ([]store.ShopBean, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT sb.shop_id, sb.bean_id, sb.availability, sb.bag_size_grams, sb.bag_price_cents,
		       sb.currency, sb.last_confirmed_at, sh.name, sh.city
		FROM shop_beans sb
		JOIN shops sh ON sh.id = sb.shop_id
		WHERE sb.bean_id = ?
		ORDER BY CASE sb.availability
			WHEN 'both' THEN 1
			WHEN 'on_bar' THEN 2
			WHEN 'retail_bag' THEN 3
			ELSE 4
		END ASC, sh.name ASC
	`, beanID)
	if err != nil {
		return nil, fmt.Errorf("list bean shops: %w", err)
	}
	defer rows.Close()

	links := make([]store.ShopBean, 0)
	for rows.Next() {
		var sb store.ShopBean
		var bagSize, bagPrice sql.NullInt64
		var currency, confirmedStr, shopCity sql.NullString
		if err := rows.Scan(
			&sb.ShopID, &sb.BeanID, &sb.Availability, &bagSize, &bagPrice,
			&currency, &confirmedStr, &sb.ShopName, &shopCity,
		); err != nil {
			return nil, fmt.Errorf("scan bean shop: %w", err)
		}
		sb.BagSizeGrams = intPtr(bagSize)
		sb.BagPriceCents = intPtr(bagPrice)
		sb.Currency = strPtr(currency)
		sb.ShopCity = strPtr(shopCity)
		if confirmedStr.Valid {
			t, err := parseTime(confirmedStr.String)
			if err != nil {
				return nil, err
			}
			sb.LastConfirmedAt = &t
		}
		links = append(links, sb)
	}
	return links, rows.Err()
}

// UpsertShopBean creates or updates a shop-bean link, refreshing last_confirmed_at.
func (s *CatalogStore) UpsertShopBean(ctx context.Context, link store.ShopBean, actorID string, now time.Time) (*store.ShopBean, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin upsert shop bean tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if err := ensureShopExists(ctx, tx, link.ShopID); err != nil {
		return nil, err
	}
	var exists int
	if err := tx.QueryRowContext(ctx, `SELECT 1 FROM beans WHERE id = ?`, link.BeanID).Scan(&exists); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, store.ErrInvalidRef
		}
		return nil, fmt.Errorf("check bean exists: %w", err)
	}

	var actor sql.NullString
	if actorID != "" {
		actor = sql.NullString{String: actorID, Valid: true}
	}
	ts := formatTime(now.UTC())
	_, err = tx.ExecContext(ctx, `
		INSERT INTO shop_beans (
			shop_id, bean_id, availability, bag_size_grams, bag_price_cents,
			currency, last_confirmed_at, updated_by, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (shop_id, bean_id) DO UPDATE SET
			availability = excluded.availability,
			bag_size_grams = excluded.bag_size_grams,
			bag_price_cents = excluded.bag_price_cents,
			currency = excluded.currency,
			last_confirmed_at = excluded.last_confirmed_at,
			updated_by = excluded.updated_by,
			updated_at = excluded.updated_at
	`,
		link.ShopID, link.BeanID, link.Availability, nullInt(link.BagSizeGrams), nullInt(link.BagPriceCents),
		nullStr(link.Currency), ts, actor, ts,
	)
	if err != nil {
		return nil, fmt.Errorf("upsert shop bean: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit upsert shop bean tx: %w", err)
	}

	confirmed := now.UTC()
	bean, err := s.GetBeanByID(ctx, link.BeanID)
	if err != nil {
		return nil, err
	}
	out := link
	out.LastConfirmedAt = &confirmed
	out.Bean = bean
	return &out, nil
}

// DeleteShopBean removes a bean link from a shop.
func (s *CatalogStore) DeleteShopBean(ctx context.Context, shopID, beanID string) error {
	if err := ensureShopExists(ctx, s.db, shopID); err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx, `DELETE FROM shop_beans WHERE shop_id = ? AND bean_id = ?`, shopID, beanID)
	if err != nil {
		return fmt.Errorf("delete shop bean: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete shop bean rows affected: %w", err)
	}
	if n == 0 {
		return store.ErrNotFound
	}
	return nil
}
