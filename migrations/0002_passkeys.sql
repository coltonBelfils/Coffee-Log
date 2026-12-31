-- WebAuthn / FIDO2 Passkey credentials and single-use ceremony challenges (COFFEE-17).
-- Supports multiple passkeys per user alongside email/password auth.

CREATE TABLE webauthn_credentials (
    id               TEXT PRIMARY KEY,
    user_id          TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    credential_id    BLOB NOT NULL UNIQUE,
    public_key       BLOB NOT NULL,
    attestation_type TEXT NOT NULL DEFAULT 'none',
    aaguid           BLOB NOT NULL DEFAULT X'',
    sign_count       INTEGER NOT NULL DEFAULT 0 CHECK (sign_count >= 0),
    clone_warning    INTEGER NOT NULL DEFAULT 0 CHECK (clone_warning IN (0, 1)),
    transports_json  TEXT NOT NULL DEFAULT '[]',
    flags_json       TEXT NOT NULL DEFAULT '{}',
    nickname         TEXT NOT NULL DEFAULT '',
    created_at       TEXT NOT NULL,
    last_used_at     TEXT
) STRICT;

CREATE INDEX idx_webauthn_credentials_user_id ON webauthn_credentials(user_id);

CREATE TABLE webauthn_challenges (
    id                TEXT PRIMARY KEY,
    user_id           TEXT REFERENCES users(id) ON DELETE CASCADE,
    kind              TEXT NOT NULL CHECK (kind IN ('register', 'login')),
    session_data_json TEXT NOT NULL,
    expires_at        TEXT NOT NULL,
    created_at        TEXT NOT NULL
) STRICT;

CREATE INDEX idx_webauthn_challenges_expires_at ON webauthn_challenges(expires_at);
