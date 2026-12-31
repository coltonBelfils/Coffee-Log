package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"coffeelog/internal/store"
)

// PasskeyStore implements store.PasskeyStore on SQLite.
type PasskeyStore struct {
	db *sql.DB
}

// NewPasskeyStore constructs a SQLite-backed PasskeyStore.
func NewPasskeyStore(db *sql.DB) *PasskeyStore {
	return &PasskeyStore{db: db}
}

// CreatePasskeyCredential inserts a new WebAuthn credential row.
func (s *PasskeyStore) CreatePasskeyCredential(ctx context.Context, cred store.PasskeyCredential) error {
	cloneWarning := 0
	if cred.CloneWarning {
		cloneWarning = 1
	}
	var lastUsed sql.NullString
	if cred.LastUsedAt != nil {
		lastUsed = sql.NullString{String: formatTime(*cred.LastUsedAt), Valid: true}
	}
	aaguid := cred.AAGUID
	if aaguid == nil {
		aaguid = []byte{}
	}
	transports := cred.TransportsJSON
	if transports == "" {
		transports = "[]"
	}
	flags := cred.FlagsJSON
	if flags == "" {
		flags = "{}"
	}
	attType := cred.AttestationType
	if attType == "" {
		attType = "none"
	}

	_, err := s.db.ExecContext(ctx, `
		INSERT INTO webauthn_credentials (
			id, user_id, credential_id, public_key, attestation_type, aaguid,
			sign_count, clone_warning, transports_json, flags_json, nickname,
			created_at, last_used_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, cred.ID, cred.UserID, cred.CredentialID, cred.PublicKey, attType, aaguid,
		int64(cred.SignCount), cloneWarning, transports, flags, cred.Nickname,
		formatTime(cred.CreatedAt), lastUsed)
	if err != nil {
		if isUniqueErr(err) {
			return store.ErrConflict
		}
		return fmt.Errorf("insert passkey credential: %w", err)
	}
	return nil
}

// ListPasskeyCredentialsByUser returns all passkeys owned by userID, newest first.
func (s *PasskeyStore) ListPasskeyCredentialsByUser(ctx context.Context, userID string) ([]store.PasskeyCredential, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, user_id, credential_id, public_key, attestation_type, aaguid,
		       sign_count, clone_warning, transports_json, flags_json, nickname,
		       created_at, last_used_at
		FROM webauthn_credentials
		WHERE user_id = ?
		ORDER BY created_at DESC, id DESC
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("list passkey credentials: %w", err)
	}
	defer rows.Close()

	out := make([]store.PasskeyCredential, 0)
	for rows.Next() {
		c, err := scanPasskeyCredential(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate passkey credentials: %w", err)
	}
	return out, nil
}

// GetPasskeyCredentialByID fetches a single passkey scoped to userID.
func (s *PasskeyStore) GetPasskeyCredentialByID(ctx context.Context, userID, id string) (*store.PasskeyCredential, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, user_id, credential_id, public_key, attestation_type, aaguid,
		       sign_count, clone_warning, transports_json, flags_json, nickname,
		       created_at, last_used_at
		FROM webauthn_credentials
		WHERE id = ? AND user_id = ?
	`, id, userID)
	return scanPasskeyCredential(row)
}

// GetPasskeyCredentialByRawID looks up a credential by raw WebAuthn credential ID bytes.
func (s *PasskeyStore) GetPasskeyCredentialByRawID(ctx context.Context, rawID []byte) (*store.PasskeyCredential, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, user_id, credential_id, public_key, attestation_type, aaguid,
		       sign_count, clone_warning, transports_json, flags_json, nickname,
		       created_at, last_used_at
		FROM webauthn_credentials
		WHERE credential_id = ?
	`, rawID)
	return scanPasskeyCredential(row)
}

// UpdatePasskeyUsage updates counter, clone warning, flags, and last_used_at after an assertion.
func (s *PasskeyStore) UpdatePasskeyUsage(ctx context.Context, id string, signCount uint32, cloneWarning bool, flagsJSON string, usedAt time.Time) error {
	cw := 0
	if cloneWarning {
		cw = 1
	}
	res, err := s.db.ExecContext(ctx, `
		UPDATE webauthn_credentials
		SET sign_count = ?, clone_warning = ?, flags_json = ?, last_used_at = ?
		WHERE id = ?
	`, int64(signCount), cw, flagsJSON, formatTime(usedAt), id)
	if err != nil {
		return fmt.Errorf("update passkey usage: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("update passkey usage rows affected: %w", err)
	}
	if affected == 0 {
		return store.ErrNotFound
	}
	return nil
}

// UpdatePasskeyNickname renames a passkey owned by userID and returns the updated record.
func (s *PasskeyStore) UpdatePasskeyNickname(ctx context.Context, userID, id, nickname string) (*store.PasskeyCredential, error) {
	res, err := s.db.ExecContext(ctx, `
		UPDATE webauthn_credentials SET nickname = ? WHERE id = ? AND user_id = ?
	`, nickname, id, userID)
	if err != nil {
		return nil, fmt.Errorf("rename passkey credential: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return nil, fmt.Errorf("rename passkey rows affected: %w", err)
	}
	if affected == 0 {
		return nil, store.ErrNotFound
	}
	return s.GetPasskeyCredentialByID(ctx, userID, id)
}

// DeletePasskeyCredential deletes a user's passkey atomically while preventing lockout
// if the user has no password hash and this is their last passkey.
func (s *PasskeyStore) DeletePasskeyCredential(ctx context.Context, userID, id string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin delete passkey tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var exists int
	err = tx.QueryRowContext(ctx, `SELECT 1 FROM webauthn_credentials WHERE id = ? AND user_id = ?`, id, userID).Scan(&exists)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return store.ErrNotFound
		}
		return fmt.Errorf("check passkey ownership: %w", err)
	}

	var passwordHash string
	if err := tx.QueryRowContext(ctx, `SELECT password_hash FROM users WHERE id = ?`, userID).Scan(&passwordHash); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return store.ErrNotFound
		}
		return fmt.Errorf("check user password hash: %w", err)
	}

	if passwordHash == "" {
		var count int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM webauthn_credentials WHERE user_id = ?`, userID).Scan(&count); err != nil {
			return fmt.Errorf("count user passkeys: %w", err)
		}
		if count <= 1 {
			return store.ErrLastAuthFactor
		}
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM webauthn_credentials WHERE id = ? AND user_id = ?`, id, userID); err != nil {
		return fmt.Errorf("delete passkey credential: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit delete passkey tx: %w", err)
	}
	return nil
}

// CreateWebAuthnChallenge prunes expired challenges and inserts a new ceremony challenge.
func (s *PasskeyStore) CreateWebAuthnChallenge(ctx context.Context, ch store.WebAuthnChallenge, now time.Time) error {
	nowStr := formatTime(now)
	if _, err := s.db.ExecContext(ctx, `DELETE FROM webauthn_challenges WHERE expires_at <= ?`, nowStr); err != nil {
		return fmt.Errorf("prune expired webauthn challenges: %w", err)
	}
	var userID sql.NullString
	if ch.UserID != nil && *ch.UserID != "" {
		userID = sql.NullString{String: *ch.UserID, Valid: true}
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO webauthn_challenges (id, user_id, kind, session_data_json, expires_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?)
	`, ch.ID, userID, ch.Kind, ch.SessionDataJSON, formatTime(ch.ExpiresAt), formatTime(ch.CreatedAt))
	if err != nil {
		return fmt.Errorf("insert webauthn challenge: %w", err)
	}
	return nil
}

// ConsumeWebAuthnChallenge atomically fetches and deletes a matching unexpired challenge.
func (s *PasskeyStore) ConsumeWebAuthnChallenge(ctx context.Context, id, kind string, now time.Time) (*store.WebAuthnChallenge, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin consume challenge tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var ch store.WebAuthnChallenge
	var userID sql.NullString
	var expiresStr, createdStr string
	err = tx.QueryRowContext(ctx, `
		SELECT id, user_id, kind, session_data_json, expires_at, created_at
		FROM webauthn_challenges
		WHERE id = ?
	`, id).Scan(&ch.ID, &userID, &ch.Kind, &ch.SessionDataJSON, &expiresStr, &createdStr)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, store.ErrNotFound
		}
		return nil, fmt.Errorf("load webauthn challenge: %w", err)
	}

	// Always delete single-use challenge once looked up to prevent replay.
	if _, err := tx.ExecContext(ctx, `DELETE FROM webauthn_challenges WHERE id = ?`, id); err != nil {
		return nil, fmt.Errorf("delete webauthn challenge: %w", err)
	}

	ch.ExpiresAt, err = parseTime(expiresStr)
	if err != nil {
		return nil, err
	}
	ch.CreatedAt, err = parseTime(createdStr)
	if err != nil {
		return nil, err
	}
	if userID.Valid {
		v := userID.String
		ch.UserID = &v
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit consume challenge tx: %w", err)
	}

	if ch.Kind != kind || !ch.ExpiresAt.After(now) {
		return nil, store.ErrNotFound
	}
	return &ch, nil
}

func scanPasskeyCredential(row rowScanner) (*store.PasskeyCredential, error) {
	var c store.PasskeyCredential
	var signCount int64
	var cloneWarning int
	var createdStr string
	var lastUsed sql.NullString

	err := row.Scan(
		&c.ID, &c.UserID, &c.CredentialID, &c.PublicKey, &c.AttestationType, &c.AAGUID,
		&signCount, &cloneWarning, &c.TransportsJSON, &c.FlagsJSON, &c.Nickname,
		&createdStr, &lastUsed,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, store.ErrNotFound
		}
		return nil, fmt.Errorf("scan passkey credential: %w", err)
	}
	c.SignCount = uint32(signCount)
	c.CloneWarning = cloneWarning != 0
	if c.CreatedAt, err = parseTime(createdStr); err != nil {
		return nil, err
	}
	if lastUsed.Valid {
		t, err := parseTime(lastUsed.String)
		if err != nil {
			return nil, err
		}
		c.LastUsedAt = &t
	}
	return &c, nil
}
