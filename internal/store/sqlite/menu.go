package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"coffeelog/internal/store"
)

// MenuStore implements store.MenuStore on SQLite.
type MenuStore struct {
	db *sql.DB
}

// NewMenuStore constructs a SQLite-backed MenuStore.
func NewMenuStore(db *sql.DB) *MenuStore {
	return &MenuStore{db: db}
}

const selectMenuItemColumns = `
	SELECT m.id, m.shop_id, m.bean_id, b.name, m.category, m.name, m.description,
	       m.price_cents, m.currency, m.availability, m.version, m.created_by, m.updated_by,
	       m.created_at, m.updated_at
	FROM menu_items m
	LEFT JOIN beans b ON b.id = m.bean_id
`

func scanMenuItemRow(row rowScanner) (*store.MenuItem, error) {
	var m store.MenuItem
	var beanID, beanName, description, currency, createdBy, updatedBy sql.NullString
	var priceCents sql.NullInt64
	var createdStr, updatedStr string

	err := row.Scan(
		&m.ID, &m.ShopID, &beanID, &beanName, &m.Category, &m.Name, &description,
		&priceCents, &currency, &m.Availability, &m.Version, &createdBy, &updatedBy,
		&createdStr, &updatedStr,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, store.ErrNotFound
		}
		return nil, fmt.Errorf("scan menu item: %w", err)
	}
	m.BeanID = strPtr(beanID)
	m.BeanName = strPtr(beanName)
	m.Description = strPtr(description)
	m.PriceCents = intPtr(priceCents)
	m.Currency = strPtr(currency)
	m.CreatedBy = strPtr(createdBy)
	m.UpdatedBy = strPtr(updatedBy)
	if m.CreatedAt, err = parseTime(createdStr); err != nil {
		return nil, err
	}
	if m.UpdatedAt, err = parseTime(updatedStr); err != nil {
		return nil, err
	}
	return &m, nil
}

func checkOptionalBeanRef(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, beanID *string) (*string, error) {
	if beanID == nil {
		return nil, nil
	}
	var name string
	if err := q.QueryRowContext(ctx, `SELECT name FROM beans WHERE id = ?`, *beanID).Scan(&name); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, store.ErrInvalidRef
		}
		return nil, fmt.Errorf("check bean exists: %w", err)
	}
	return &name, nil
}

// CreateMenuItem inserts a canonical menu item and revision v1 atomically.
func (s *MenuStore) CreateMenuItem(ctx context.Context, item store.MenuItem, actorID string, changeSummary *string) (*store.MenuItem, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin create menu item tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if err := ensureShopExists(ctx, tx, item.ShopID); err != nil {
		return nil, err
	}
	beanName, err := checkOptionalBeanRef(ctx, tx, item.BeanID)
	if err != nil {
		return nil, err
	}
	item.BeanName = beanName
	if item.Availability == "" {
		item.Availability = store.MenuAvailabilityPermanent
	}
	if item.Version <= 0 {
		item.Version = 1
	}

	var actor sql.NullString
	if actorID != "" {
		actor = sql.NullString{String: actorID, Valid: true}
		a := actorID
		item.CreatedBy = &a
		item.UpdatedBy = &a
	}

	_, err = tx.ExecContext(ctx, `
		INSERT INTO menu_items (
			id, shop_id, bean_id, category, name, description,
			price_cents, currency, availability, version,
			created_by, updated_by, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`,
		item.ID, item.ShopID, nullStr(item.BeanID), item.Category, item.Name, nullStr(item.Description),
		nullInt(item.PriceCents), nullStr(item.Currency), item.Availability, item.Version,
		actor, actor, formatTime(item.CreatedAt), formatTime(item.UpdatedAt),
	)
	if err != nil {
		return nil, fmt.Errorf("insert menu item: %w", err)
	}

	if err := insertEntityRevision(ctx, tx, "menu_item", item.ID, item.Version, actorID, changeSummary, item, item.UpdatedAt); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit create menu item tx: %w", err)
	}
	return &item, nil
}

// GetMenuItemByID returns a single canonical menu item.
func (s *MenuStore) GetMenuItemByID(ctx context.Context, itemID string) (*store.MenuItem, error) {
	return scanMenuItemRow(s.db.QueryRowContext(ctx, selectMenuItemColumns+` WHERE m.id = ?`, itemID))
}

// ListShopMenuItems returns all menu items for a shop ordered by availability, category, and name.
func (s *MenuStore) ListShopMenuItems(ctx context.Context, shopID string) ([]store.MenuItem, error) {
	if err := ensureShopExists(ctx, s.db, shopID); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, selectMenuItemColumns+`
		WHERE m.shop_id = ?
		ORDER BY CASE m.availability
			WHEN 'permanent' THEN 1
			WHEN 'seasonal' THEN 2
			ELSE 3
		END ASC, m.category ASC, m.name ASC
	`, shopID)
	if err != nil {
		return nil, fmt.Errorf("list shop menu items: %w", err)
	}
	defer rows.Close()

	items := make([]store.MenuItem, 0)
	for rows.Next() {
		m, err := scanMenuItemRow(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, *m)
	}
	return items, rows.Err()
}

// UpdateMenuItem updates a canonical menu item with optimistic concurrency and logs a revision.
func (s *MenuStore) UpdateMenuItem(ctx context.Context, expectedVersion int, item store.MenuItem, actorID string, changeSummary *string) (*store.MenuItem, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin update menu item tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	beanName, err := checkOptionalBeanRef(ctx, tx, item.BeanID)
	if err != nil {
		return nil, err
	}
	item.BeanName = beanName

	nextVersion := expectedVersion + 1
	item.Version = nextVersion
	var actor sql.NullString
	if actorID != "" {
		actor = sql.NullString{String: actorID, Valid: true}
		a := actorID
		item.UpdatedBy = &a
	}

	res, err := tx.ExecContext(ctx, `
		UPDATE menu_items SET
			bean_id = ?, category = ?, name = ?, description = ?,
			price_cents = ?, currency = ?, availability = ?,
			version = ?, updated_by = ?, updated_at = ?
		WHERE id = ? AND version = ?
	`,
		nullStr(item.BeanID), item.Category, item.Name, nullStr(item.Description),
		nullInt(item.PriceCents), nullStr(item.Currency), item.Availability,
		nextVersion, actor, formatTime(item.UpdatedAt),
		item.ID, expectedVersion,
	)
	if err != nil {
		return nil, fmt.Errorf("update menu item: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return nil, fmt.Errorf("update menu item rows affected: %w", err)
	}
	if affected == 0 {
		var exists int
		if checkErr := tx.QueryRowContext(ctx, `SELECT 1 FROM menu_items WHERE id = ?`, item.ID).Scan(&exists); errors.Is(checkErr, sql.ErrNoRows) {
			return nil, store.ErrNotFound
		}
		return nil, store.ErrConflict
	}

	if err := insertEntityRevision(ctx, tx, "menu_item", item.ID, item.Version, actorID, changeSummary, item, item.UpdatedAt); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit update menu item tx: %w", err)
	}
	return &item, nil
}

// DeleteMenuItem deletes a menu item and removes it from every list. list_items references its
// target by (type, id) without a foreign key, so nothing cascades.
func (s *MenuStore) DeleteMenuItem(ctx context.Context, itemID string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin delete menu item tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.ExecContext(ctx, `DELETE FROM menu_items WHERE id = ?`, itemID)
	if err != nil {
		return fmt.Errorf("delete menu item: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete menu item rows affected: %w", err)
	}
	if n == 0 {
		return store.ErrNotFound
	}
	if _, err := tx.ExecContext(ctx, `
		DELETE FROM list_items WHERE target_type = ? AND target_id = ?
	`, store.EntityMenuItem, itemID); err != nil {
		return fmt.Errorf("remove deleted menu item from lists: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit delete menu item tx: %w", err)
	}
	return nil
}
