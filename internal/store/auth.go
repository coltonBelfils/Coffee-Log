package store

import (
	"context"
	"time"
)

const (
	RoleAdmin  = "admin"
	RoleMember = "member"
)

// User represents a registered account.
type User struct {
	ID           string    `json:"id"`
	Email        string    `json:"email"`
	DisplayName  string    `json:"display_name"`
	PasswordHash string    `json:"-"`
	Role         string    `json:"role"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// Session represents a web HttpOnly cookie session.
type Session struct {
	ID         string
	UserID     string
	TokenHash  string
	ExpiresAt  time.Time
	CreatedAt  time.Time
	LastSeenAt time.Time
	UserAgent  string
}

// RefreshToken represents a rotating native-client refresh token.
type RefreshToken struct {
	ID           string
	UserID       string
	FamilyID     string
	TokenHash    string
	ExpiresAt    time.Time
	RevokedAt    *time.Time
	ReplacedByID *string
	CreatedAt    time.Time
	DeviceName   string
}

// Invite represents an invite code record (only its hash is stored).
type Invite struct {
	ID        string     `json:"id"`
	CodeHash  string     `json:"-"`
	Label     *string    `json:"label"`
	CreatedBy string     `json:"-"`
	MaxUses   int        `json:"max_uses"`
	UsedCount int        `json:"used_count"`
	ExpiresAt time.Time  `json:"expires_at"`
	RevokedAt *time.Time `json:"revoked_at"`
	CreatedAt time.Time  `json:"created_at"`
}

// AuthStore isolates user, session, refresh token, and invite persistence.
type AuthStore interface {
	CountUsers(ctx context.Context) (int, error)
	BootstrapAdmin(ctx context.Context, user User) error
	GetUserByEmail(ctx context.Context, email string) (*User, error)
	GetUserByID(ctx context.Context, id string) (*User, error)

	CreateSession(ctx context.Context, session Session) error
	GetSessionByTokenHash(ctx context.Context, tokenHash string) (*Session, error)
	TouchSession(ctx context.Context, id string, now time.Time) error
	DeleteSessionByTokenHash(ctx context.Context, tokenHash string) error

	CreateRefreshToken(ctx context.Context, rt RefreshToken) error
	RotateRefreshToken(ctx context.Context, oldTokenHash string, next RefreshToken, now time.Time) (*User, error)
	RevokeRefreshTokenByHash(ctx context.Context, tokenHash string, now time.Time) error

	CreateInvite(ctx context.Context, inv Invite) error
	ListInvites(ctx context.Context) ([]Invite, error)
	RevokeInvite(ctx context.Context, inviteID string, now time.Time) error
	RegisterWithInvite(ctx context.Context, codeHash string, now time.Time, user User) error
}
