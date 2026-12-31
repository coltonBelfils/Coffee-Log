package store

import (
	"context"
	"time"
)

const (
	ChallengeKindRegister = "register"
	ChallengeKindLogin    = "login"
)

// PasskeyCredential represents a stored WebAuthn/FIDO2 public key credential.
type PasskeyCredential struct {
	ID              string     `json:"id"`
	UserID          string     `json:"-"`
	CredentialID    []byte     `json:"-"`
	PublicKey       []byte     `json:"-"`
	AttestationType string     `json:"-"`
	AAGUID          []byte     `json:"-"`
	SignCount       uint32     `json:"-"`
	CloneWarning    bool       `json:"clone_warning"`
	TransportsJSON  string     `json:"-"`
	FlagsJSON       string     `json:"-"`
	Nickname        string     `json:"nickname"`
	CreatedAt       time.Time  `json:"created_at"`
	LastUsedAt      *time.Time `json:"last_used_at"`
}

// WebAuthnChallenge represents a single-use serialized WebAuthn ceremony session.
type WebAuthnChallenge struct {
	ID              string
	UserID          *string
	Kind            string
	SessionDataJSON string
	ExpiresAt       time.Time
	CreatedAt       time.Time
}

// PasskeyStore isolates WebAuthn credential and challenge persistence.
type PasskeyStore interface {
	CreatePasskeyCredential(ctx context.Context, cred PasskeyCredential) error
	ListPasskeyCredentialsByUser(ctx context.Context, userID string) ([]PasskeyCredential, error)
	GetPasskeyCredentialByID(ctx context.Context, userID, id string) (*PasskeyCredential, error)
	GetPasskeyCredentialByRawID(ctx context.Context, rawID []byte) (*PasskeyCredential, error)
	UpdatePasskeyUsage(ctx context.Context, id string, signCount uint32, cloneWarning bool, flagsJSON string, usedAt time.Time) error
	UpdatePasskeyNickname(ctx context.Context, userID, id, nickname string) (*PasskeyCredential, error)
	DeletePasskeyCredential(ctx context.Context, userID, id string) error

	CreateWebAuthnChallenge(ctx context.Context, ch WebAuthnChallenge, now time.Time) error
	ConsumeWebAuthnChallenge(ctx context.Context, id, kind string, now time.Time) (*WebAuthnChallenge, error)
}
