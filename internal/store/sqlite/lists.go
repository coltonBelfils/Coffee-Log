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

// ListStore implements store.ListStore on SQLite.
type ListStore struct {
	db  *sql.DB
	now func() time.Time
}

// NewListStore constructs a SQLite-backed ListStore.
func NewListStore(db *sql.DB) *ListStore {
	return &ListStore{db: db, now: time.Now}
}

// systemLists are created for every user. Their slugs are fixed, so UNIQUE (owner_id, slug)
// makes provisioning idempotent.
var systemLists = []struct{ kind, slug, name string }{
	{store.ListKindFavorites, "favorites", "Favorites"},
	{store.ListKindWantToTry, "want-to-try", "Want to Try"},
	{store.ListKindVisited, "visited", "Visited"},
}

// selectList takes (target_type, target_id) as its first two arguments; pass NULLs when the
// caller did not ask about a target.
const selectList = `
	SELECT l.id, l.owner_id, u.display_name, l.name, l.description, l.is_system, l.system_kind,
	       l.visibility, l.created_at, l.updated_at,
	       (SELECT COUNT(*) FROM list_items li WHERE li.list_id = l.id),
	       EXISTS (SELECT 1 FROM list_items li
	               WHERE li.list_id = l.id AND li.target_type = ? AND li.target_id = ?)
	FROM lists l
	JOIN users u ON u.id = l.owner_id
`

func scanListRow(row rowScanner) (*store.List, bool, error) {
	var l store.List
	var description, systemKind sql.NullString
	var createdStr, updatedStr string
	var contains bool
	err := row.Scan(
		&l.ID, &l.OwnerID, &l.OwnerDisplayName, &l.Name, &description, &l.IsSystem, &systemKind,
		&l.Visibility, &createdStr, &updatedStr, &l.ItemCount, &contains,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, false, store.ErrNotFound
		}
		return nil, false, fmt.Errorf("scan list: %w", err)
	}
	l.Description = strPtr(description)
	l.SystemKind = strPtr(systemKind)
	if l.CreatedAt, err = parseTime(createdStr); err != nil {
		return nil, false, err
	}
	if l.UpdatedAt, err = parseTime(updatedStr); err != nil {
		return nil, false, err
	}
	return &l, contains, nil
}

func (s *ListStore) ensureSystemLists(ctx context.Context, ownerID string) error {
	var count int
	if err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM lists WHERE owner_id = ? AND is_system = 1
	`, ownerID).Scan(&count); err != nil {
		return fmt.Errorf("count system lists: %w", err)
	}
	if count == len(systemLists) {
		return nil // the usual case: reads stay reads
	}
	now := formatTime(s.now())
	for _, sys := range systemLists {
		listID, err := id.New()
		if err != nil {
			return fmt.Errorf("generate list id: %w", err)
		}
		if _, err := s.db.ExecContext(ctx, `
			INSERT INTO lists (id, owner_id, slug, name, is_system, system_kind, visibility, created_at, updated_at)
			VALUES (?, ?, ?, ?, 1, ?, 'private', ?, ?)
			ON CONFLICT (owner_id, slug) DO NOTHING
		`, listID, ownerID, sys.slug, sys.name, sys.kind, now, now); err != nil {
			return fmt.Errorf("create system list %s: %w", sys.kind, err)
		}
	}
	return nil
}

// ListVisible returns the viewer's own lists (system lists first), then lists others share.
func (s *ListStore) ListVisible(ctx context.Context, viewerID string, target *store.ListTarget) ([]store.List, error) {
	if err := s.ensureSystemLists(ctx, viewerID); err != nil {
		return nil, err
	}
	var targetType, targetID any
	if target != nil {
		targetType, targetID = target.Type, target.ID
	}
	rows, err := s.db.QueryContext(ctx, selectList+`
		WHERE l.owner_id = ? OR l.visibility = 'public'
		ORDER BY l.owner_id = ? DESC, u.display_name COLLATE NOCASE, l.owner_id,
		         CASE l.system_kind WHEN 'favorites' THEN 1 WHEN 'want_to_try' THEN 2 WHEN 'visited' THEN 3 ELSE 4 END,
		         l.name COLLATE NOCASE, l.id
	`, targetType, targetID, viewerID, viewerID)
	if err != nil {
		return nil, fmt.Errorf("list lists: %w", err)
	}
	defer rows.Close()

	out := make([]store.List, 0)
	for rows.Next() {
		l, contains, err := scanListRow(rows)
		if err != nil {
			return nil, err
		}
		if target != nil {
			l.ContainsTarget = &contains
		}
		out = append(out, *l)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate lists: %w", err)
	}
	return out, nil
}

// visibleList loads a list the user may see, hiding other users' private lists as missing.
func (s *ListStore) visibleList(ctx context.Context, userID, listID string) (*store.List, error) {
	l, _, err := scanListRow(s.db.QueryRowContext(ctx, selectList+`
		WHERE l.id = ? AND (l.owner_id = ? OR l.visibility = 'public')
	`, nil, nil, listID, userID))
	return l, err
}

// ownedList loads a list the user may change. Ownership never moves between users, so the
// answer stays valid for the write that follows.
func (s *ListStore) ownedList(ctx context.Context, userID, listID string) (*store.List, error) {
	l, err := s.visibleList(ctx, userID, listID)
	if err != nil {
		return nil, err
	}
	if l.OwnerID != userID {
		return nil, store.ErrNotOwner
	}
	return l, nil
}

// GetList returns a visible list and its hydrated items, most recently added first.
func (s *ListStore) GetList(ctx context.Context, viewerID, listID string) (*store.List, []store.ListItem, error) {
	l, err := s.visibleList(ctx, viewerID, listID)
	if err != nil {
		return nil, nil, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT li.list_id, li.target_type, li.target_id, li.added_at,
		       COALESCE(s.name, r.name, b.name, m.name),
		       NULLIF(COALESCE(s.city, r.city, br.name, ms.name), ''),
		       m.shop_id
		FROM list_items li
		LEFT JOIN shops s       ON li.target_type = 'shop'      AND s.id = li.target_id
		LEFT JOIN roasters r    ON li.target_type = 'roaster'   AND r.id = li.target_id
		LEFT JOIN beans b       ON li.target_type = 'bean'      AND b.id = li.target_id
		LEFT JOIN roasters br   ON br.id = b.roaster_id
		LEFT JOIN menu_items m  ON li.target_type = 'menu_item' AND m.id = li.target_id
		LEFT JOIN shops ms      ON ms.id = m.shop_id
		WHERE li.list_id = ?
		ORDER BY li.position DESC
	`, listID)
	if err != nil {
		return nil, nil, fmt.Errorf("list items: %w", err)
	}
	defer rows.Close()

	items := make([]store.ListItem, 0)
	for rows.Next() {
		var it store.ListItem
		var subtitle, shopID sql.NullString
		var addedStr string
		if err := rows.Scan(&it.ListID, &it.TargetType, &it.TargetID, &addedStr, &it.Name, &subtitle, &shopID); err != nil {
			return nil, nil, fmt.Errorf("scan list item: %w", err)
		}
		it.Subtitle = strPtr(subtitle)
		it.ShopID = strPtr(shopID)
		if it.AddedAt, err = parseTime(addedStr); err != nil {
			return nil, nil, err
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("iterate list items: %w", err)
	}
	return l, items, nil
}

// CreateList inserts a custom list. Names need not be unique, so the slug is the list's own ID.
func (s *ListStore) CreateList(ctx context.Context, ownerID, name string, description *string, visibility string) (*store.List, error) {
	listID, err := id.New()
	if err != nil {
		return nil, fmt.Errorf("generate list id: %w", err)
	}
	now := formatTime(s.now())
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO lists (id, owner_id, slug, name, description, is_system, visibility, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, 0, ?, ?, ?)
	`, listID, ownerID, listID, name, nullStr(description), visibility, now, now); err != nil {
		return nil, fmt.Errorf("insert list: %w", err)
	}
	return s.visibleList(ctx, ownerID, listID)
}

// UpdateList applies an owner's patch. System lists keep their name.
func (s *ListStore) UpdateList(ctx context.Context, userID, listID string, patch store.ListPatch) (*store.List, error) {
	l, err := s.ownedList(ctx, userID, listID)
	if err != nil {
		return nil, err
	}
	if l.IsSystem && patch.Name != nil && *patch.Name != l.Name {
		return nil, store.ErrSystemList
	}
	if _, err := s.db.ExecContext(ctx, `
		UPDATE lists SET
			name = COALESCE(?, name),
			description = CASE WHEN ? THEN ? ELSE description END,
			visibility = COALESCE(?, visibility),
			updated_at = ?
		WHERE id = ?
	`, nullStr(patch.Name), patch.SetDescription, nullStr(patch.Description), nullStr(patch.Visibility),
		formatTime(s.now()), listID); err != nil {
		return nil, fmt.Errorf("update list: %w", err)
	}
	return s.visibleList(ctx, userID, listID)
}

// DeleteList removes a custom list; its items cascade.
func (s *ListStore) DeleteList(ctx context.Context, userID, listID string) error {
	l, err := s.ownedList(ctx, userID, listID)
	if err != nil {
		return err
	}
	if l.IsSystem {
		return store.ErrSystemList
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM lists WHERE id = ?`, listID); err != nil {
		return fmt.Errorf("delete list: %w", err)
	}
	return nil
}

// AddListItem saves an entity to a list. Adding it again changes nothing.
func (s *ListStore) AddListItem(ctx context.Context, userID, listID string, target store.ListTarget) error {
	if _, err := s.ownedList(ctx, userID, listID); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin add list item tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	// Write first: the transaction then holds SQLite's write lock while it checks the target, so
	// a concurrent menu item deletion cannot leave a dangling row behind.
	now := formatTime(s.now())
	res, err := tx.ExecContext(ctx, `
		INSERT INTO list_items (list_id, target_type, target_id, position, added_at)
		SELECT ?, ?, ?, COALESCE(MAX(position), 0) + 1, ? FROM list_items WHERE list_id = ?
		ON CONFLICT (list_id, target_type, target_id) DO NOTHING
	`, listID, target.Type, target.ID, now, listID)
	if err != nil {
		return fmt.Errorf("insert list item: %w", err)
	}
	if err := ensureCatalogEntityExists(ctx, tx, target.Type, target.ID); err != nil {
		return err
	}
	return finishItemChange(ctx, tx, res, listID, now)
}

// RemoveListItem takes an entity off a list. Removing an absent entity changes nothing.
func (s *ListStore) RemoveListItem(ctx context.Context, userID, listID string, target store.ListTarget) error {
	if _, err := s.ownedList(ctx, userID, listID); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin remove list item tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.ExecContext(ctx, `
		DELETE FROM list_items WHERE list_id = ? AND target_type = ? AND target_id = ?
	`, listID, target.Type, target.ID)
	if err != nil {
		return fmt.Errorf("delete list item: %w", err)
	}
	return finishItemChange(ctx, tx, res, listID, formatTime(s.now()))
}

// finishItemChange bumps the list's updated_at if its contents changed, then commits.
func finishItemChange(ctx context.Context, tx *sql.Tx, res sql.Result, listID, now string) error {
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("list item rows affected: %w", err)
	}
	if n > 0 {
		if _, err := tx.ExecContext(ctx, `UPDATE lists SET updated_at = ? WHERE id = ?`, now, listID); err != nil {
			return fmt.Errorf("touch list: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit list item tx: %w", err)
	}
	return nil
}
