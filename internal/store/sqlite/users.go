package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"coffeelog/internal/store"
)

// AuthStore implements store.AuthStore on SQLite.
type AuthStore struct {
	db *sql.DB
}

// NewAuthStore constructs a SQLite-backed AuthStore.
func NewAuthStore(db *sql.DB) *AuthStore {
	return &AuthStore{db: db}
}

func formatTime(t time.Time) string {
	return t.UTC().Format(time.RFC3339)
}

func parseTime(s string) (time.Time, error) {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}, fmt.Errorf("parse timestamp %q: %w", s, err)
	}
	return t.UTC(), nil
}

func isUniqueErr(err error) bool {
	return err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed")
}

// CountUsers returns the total number of registered accounts.
func (s *AuthStore) CountUsers(ctx context.Context) (int, error) {
	var count int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&count); err != nil {
		return 0, fmt.Errorf("count users: %w", err)
	}
	return count, nil
}

// BootstrapAdmin atomically creates the first admin user iff no users exist.
func (s *AuthStore) BootstrapAdmin(ctx context.Context, user store.User) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin bootstrap tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	var count int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&count); err != nil {
		return fmt.Errorf("count users in bootstrap: %w", err)
	}
	if count > 0 {
		return store.ErrBootstrapClosed
	}

	_, err = tx.ExecContext(ctx, `
		INSERT INTO users (id, email, display_name, password_hash, role, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`, user.ID, user.Email, user.DisplayName, user.PasswordHash, store.RoleAdmin, formatTime(user.CreatedAt), formatTime(user.UpdatedAt))
	if err != nil {
		if isUniqueErr(err) {
			return store.ErrConflict
		}
		return fmt.Errorf("insert bootstrap admin: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit bootstrap tx: %w", err)
	}
	return nil
}

// GetUserByEmail fetches a user by case-insensitive email.
func (s *AuthStore) GetUserByEmail(ctx context.Context, email string) (*store.User, error) {
	return s.scanUser(s.db.QueryRowContext(ctx, `
		SELECT id, email, display_name, password_hash, role, created_at, updated_at
		FROM users
		WHERE email = ?
	`, email))
}

// GetUserByID fetches a user by ID.
func (s *AuthStore) GetUserByID(ctx context.Context, id string) (*store.User, error) {
	return s.scanUser(s.db.QueryRowContext(ctx, `
		SELECT id, email, display_name, password_hash, role, created_at, updated_at
		FROM users
		WHERE id = ?
	`, id))
}

func (s *AuthStore) scanUser(row *sql.Row) (*store.User, error) {
	var u store.User
	var createdStr, updatedStr string
	if err := row.Scan(&u.ID, &u.Email, &u.DisplayName, &u.PasswordHash, &u.Role, &createdStr, &updatedStr); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, store.ErrNotFound
		}
		return nil, fmt.Errorf("scan user: %w", err)
	}
	var err error
	if u.CreatedAt, err = parseTime(createdStr); err != nil {
		return nil, err
	}
	if u.UpdatedAt, err = parseTime(updatedStr); err != nil {
		return nil, err
	}
	return &u, nil
}

// CreateSession inserts a new web session row.
func (s *AuthStore) CreateSession(ctx context.Context, session store.Session) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO sessions (id, user_id, token_hash, expires_at, created_at, last_seen_at, user_agent)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`, session.ID, session.UserID, session.TokenHash, formatTime(session.ExpiresAt), formatTime(session.CreatedAt), formatTime(session.LastSeenAt), session.UserAgent)
	if err != nil {
		if isUniqueErr(err) {
			return store.ErrConflict
		}
		return fmt.Errorf("insert session: %w", err)
	}
	return nil
}

// GetSessionByTokenHash fetches a session by SHA-256 token hash.
func (s *AuthStore) GetSessionByTokenHash(ctx context.Context, tokenHash string) (*store.Session, error) {
	var sess store.Session
	var expiresStr, createdStr, lastSeenStr string
	err := s.db.QueryRowContext(ctx, `
		SELECT id, user_id, token_hash, expires_at, created_at, last_seen_at, user_agent
		FROM sessions
		WHERE token_hash = ?
	`, tokenHash).Scan(&sess.ID, &sess.UserID, &sess.TokenHash, &expiresStr, &createdStr, &lastSeenStr, &sess.UserAgent)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, store.ErrNotFound
		}
		return nil, fmt.Errorf("get session: %w", err)
	}
	if sess.ExpiresAt, err = parseTime(expiresStr); err != nil {
		return nil, err
	}
	if sess.CreatedAt, err = parseTime(createdStr); err != nil {
		return nil, err
	}
	if sess.LastSeenAt, err = parseTime(lastSeenStr); err != nil {
		return nil, err
	}
	return &sess, nil
}

// TouchSession updates last_seen_at for an active session.
func (s *AuthStore) TouchSession(ctx context.Context, id string, now time.Time) error {
	if _, err := s.db.ExecContext(ctx, `UPDATE sessions SET last_seen_at = ? WHERE id = ?`, formatTime(now), id); err != nil {
		return fmt.Errorf("touch session: %w", err)
	}
	return nil
}

// DeleteSessionByTokenHash removes a session by SHA-256 token hash.
func (s *AuthStore) DeleteSessionByTokenHash(ctx context.Context, tokenHash string) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, tokenHash); err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}

// CreateRefreshToken stores a new refresh token row.
func (s *AuthStore) CreateRefreshToken(ctx context.Context, rt store.RefreshToken) error {
	var revokedAt, replacedBy sql.NullString
	if rt.RevokedAt != nil {
		revokedAt = sql.NullString{String: formatTime(*rt.RevokedAt), Valid: true}
	}
	if rt.ReplacedByID != nil {
		replacedBy = sql.NullString{String: *rt.ReplacedByID, Valid: true}
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO refresh_tokens (id, user_id, family_id, token_hash, expires_at, revoked_at, replaced_by_id, created_at, device_name)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, rt.ID, rt.UserID, rt.FamilyID, rt.TokenHash, formatTime(rt.ExpiresAt), revokedAt, replacedBy, formatTime(rt.CreatedAt), rt.DeviceName)
	if err != nil {
		if isUniqueErr(err) {
			return store.ErrConflict
		}
		return fmt.Errorf("insert refresh token: %w", err)
	}
	return nil
}

// RotateRefreshToken atomically swaps oldTokenHash for next in the same family.
// If a revoked or already-rotated token is presented, the entire token family is
// revoked and store.ErrTokenReused is returned.
func (s *AuthStore) RotateRefreshToken(ctx context.Context, oldTokenHash string, next store.RefreshToken, now time.Time) (*store.User, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin refresh rotation tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	var oldID, userID, familyID, expiresStr, deviceName string
	var revokedAt, replacedBy sql.NullString
	err = tx.QueryRowContext(ctx, `
		SELECT id, user_id, family_id, expires_at, revoked_at, replaced_by_id, device_name
		FROM refresh_tokens
		WHERE token_hash = ?
	`, oldTokenHash).Scan(&oldID, &userID, &familyID, &expiresStr, &revokedAt, &replacedBy, &deviceName)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, store.ErrNotFound
		}
		return nil, fmt.Errorf("load refresh token: %w", err)
	}

	nowStr := formatTime(now)
	if revokedAt.Valid || replacedBy.Valid {
		if _, revErr := tx.ExecContext(ctx, `
			UPDATE refresh_tokens SET revoked_at = ? WHERE family_id = ? AND revoked_at IS NULL
		`, nowStr, familyID); revErr != nil {
			return nil, fmt.Errorf("revoke refresh token family: %w", revErr)
		}
		if err := tx.Commit(); err != nil {
			return nil, fmt.Errorf("commit family revocation: %w", err)
		}
		return nil, store.ErrTokenReused
	}

	expiresAt, err := parseTime(expiresStr)
	if err != nil {
		return nil, err
	}
	if !expiresAt.After(now) {
		return nil, store.ErrNotFound
	}

	res, err := tx.ExecContext(ctx, `
		UPDATE refresh_tokens
		SET revoked_at = ?, replaced_by_id = ?
		WHERE id = ? AND revoked_at IS NULL AND replaced_by_id IS NULL
	`, nowStr, next.ID, oldID)
	if err != nil {
		return nil, fmt.Errorf("mark refresh token rotated: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return nil, fmt.Errorf("rows affected rotating token: %w", err)
	}
	if affected != 1 {
		return nil, store.ErrTokenReused
	}

	dev := next.DeviceName
	if dev == "" {
		dev = deviceName
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO refresh_tokens (id, user_id, family_id, token_hash, expires_at, revoked_at, replaced_by_id, created_at, device_name)
		VALUES (?, ?, ?, ?, ?, NULL, NULL, ?, ?)
	`, next.ID, userID, familyID, next.TokenHash, formatTime(next.ExpiresAt), nowStr, dev)
	if err != nil {
		return nil, fmt.Errorf("insert rotated refresh token: %w", err)
	}

	var u store.User
	var createdStr, updatedStr string
	err = tx.QueryRowContext(ctx, `
		SELECT id, email, display_name, password_hash, role, created_at, updated_at
		FROM users
		WHERE id = ?
	`, userID).Scan(&u.ID, &u.Email, &u.DisplayName, &u.PasswordHash, &u.Role, &createdStr, &updatedStr)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, store.ErrNotFound
		}
		return nil, fmt.Errorf("load user for rotated token: %w", err)
	}
	if u.CreatedAt, err = parseTime(createdStr); err != nil {
		return nil, err
	}
	if u.UpdatedAt, err = parseTime(updatedStr); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit refresh rotation tx: %w", err)
	}
	return &u, nil
}

// RevokeRefreshTokenByHash revokes a refresh token if it exists and is active.
func (s *AuthStore) RevokeRefreshTokenByHash(ctx context.Context, tokenHash string, now time.Time) error {
	if _, err := s.db.ExecContext(ctx, `
		UPDATE refresh_tokens SET revoked_at = ? WHERE token_hash = ? AND revoked_at IS NULL
	`, formatTime(now), tokenHash); err != nil {
		return fmt.Errorf("revoke refresh token: %w", err)
	}
	return nil
}

// CreateInvite persists a new invite code record.
func (s *AuthStore) CreateInvite(ctx context.Context, inv store.Invite) error {
	var label sql.NullString
	if inv.Label != nil {
		label = sql.NullString{String: *inv.Label, Valid: true}
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO invites (id, code_hash, label, created_by, max_uses, used_count, expires_at, revoked_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, NULL, ?)
	`, inv.ID, inv.CodeHash, label, inv.CreatedBy, inv.MaxUses, inv.UsedCount, formatTime(inv.ExpiresAt), formatTime(inv.CreatedAt))
	if err != nil {
		if isUniqueErr(err) {
			return store.ErrConflict
		}
		return fmt.Errorf("insert invite: %w", err)
	}
	return nil
}

// ListInvites returns all invites ordered newest first.
func (s *AuthStore) ListInvites(ctx context.Context) ([]store.Invite, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, code_hash, label, created_by, max_uses, used_count, expires_at, revoked_at, created_at
		FROM invites
		ORDER BY created_at DESC, id DESC
	`)
	if err != nil {
		return nil, fmt.Errorf("list invites: %w", err)
	}
	defer rows.Close()

	invites := make([]store.Invite, 0)
	for rows.Next() {
		var inv store.Invite
		var label, revokedStr sql.NullString
		var expiresStr, createdStr string
		if err := rows.Scan(&inv.ID, &inv.CodeHash, &label, &inv.CreatedBy, &inv.MaxUses, &inv.UsedCount, &expiresStr, &revokedStr, &createdStr); err != nil {
			return nil, fmt.Errorf("scan invite: %w", err)
		}
		if label.Valid {
			v := label.String
			inv.Label = &v
		}
		if revokedStr.Valid {
			t, err := parseTime(revokedStr.String)
			if err != nil {
				return nil, err
			}
			inv.RevokedAt = &t
		}
		if inv.ExpiresAt, err = parseTime(expiresStr); err != nil {
			return nil, err
		}
		if inv.CreatedAt, err = parseTime(createdStr); err != nil {
			return nil, err
		}
		invites = append(invites, inv)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate invites: %w", err)
	}
	return invites, nil
}

// RevokeInvite marks an invite unusable. Revoking twice keeps the original revocation time.
func (s *AuthStore) RevokeInvite(ctx context.Context, inviteID string, now time.Time) error {
	res, err := s.db.ExecContext(ctx, `
		UPDATE invites SET revoked_at = COALESCE(revoked_at, ?) WHERE id = ?
	`, formatTime(now), inviteID)
	if err != nil {
		return fmt.Errorf("revoke invite: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("revoke invite rows affected: %w", err)
	}
	if n == 0 {
		return store.ErrNotFound
	}
	return nil
}

// RegisterWithInvite atomically consumes an active invite and inserts a new member user.
func (s *AuthStore) RegisterWithInvite(ctx context.Context, codeHash string, now time.Time, user store.User) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin invite registration tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	var invID, expiresStr string
	var maxUses, usedCount int
	var revokedAt sql.NullString
	err = tx.QueryRowContext(ctx, `
		SELECT id, max_uses, used_count, expires_at, revoked_at
		FROM invites
		WHERE code_hash = ?
	`, codeHash).Scan(&invID, &maxUses, &usedCount, &expiresStr, &revokedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return store.ErrInvalidInvite
		}
		return fmt.Errorf("load invite: %w", err)
	}

	expiresAt, err := parseTime(expiresStr)
	if err != nil {
		return err
	}
	if revokedAt.Valid || !expiresAt.After(now) || usedCount >= maxUses {
		return store.ErrInvalidInvite
	}

	res, err := tx.ExecContext(ctx, `
		UPDATE invites
		SET used_count = used_count + 1
		WHERE id = ? AND revoked_at IS NULL AND used_count < max_uses
	`, invID)
	if err != nil {
		return fmt.Errorf("consume invite: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("rows affected consuming invite: %w", err)
	}
	if affected != 1 {
		return store.ErrInvalidInvite
	}

	_, err = tx.ExecContext(ctx, `
		INSERT INTO users (id, email, display_name, password_hash, role, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`, user.ID, user.Email, user.DisplayName, user.PasswordHash, store.RoleMember, formatTime(user.CreatedAt), formatTime(user.UpdatedAt))
	if err != nil {
		if isUniqueErr(err) {
			return store.ErrConflict
		}
		return fmt.Errorf("insert invited user: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit invite registration tx: %w", err)
	}
	return nil
}
