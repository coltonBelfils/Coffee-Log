package auth

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"

	"coffeelog/internal/id"
	"coffeelog/internal/store"
)

const (
	DefaultSessionTTL      = 30 * 24 * time.Hour
	DefaultAccessTokenTTL  = 15 * time.Minute
	DefaultRefreshTokenTTL = 30 * 24 * time.Hour
	DefaultInviteTTL       = 168 * time.Hour
)

var (
	// ErrInvalidCredentials is returned on wrong email or password.
	ErrInvalidCredentials = errors.New("invalid email or password")
)

// FieldError describes a validation error returned by auth service operations.
type FieldError struct {
	Field   string
	Message string
}

// ValidationError bundles field-level validation failures.
type ValidationError struct {
	Fields []FieldError
}

func (e *ValidationError) Error() string {
	if len(e.Fields) == 0 {
		return "validation failed"
	}
	return fmt.Sprintf("validation failed: %s (%s)", e.Fields[0].Field, e.Fields[0].Message)
}

// Options configures the auth Service.
type Options struct {
	Store           store.AuthStore
	TokenSecret     []byte
	PasswordParams  Argon2Params
	SessionTTL      time.Duration
	AccessTokenTTL  time.Duration
	RefreshTokenTTL time.Duration
	Now             func() time.Time
}

// Status reports instance bootstrap state.
type Status struct {
	NeedsBootstrap  bool `json:"needs_bootstrap"`
	InviteOnly      bool `json:"invite_only"`
	UserCount       int  `json:"user_count"`
	PasskeysEnabled bool `json:"passkeys_enabled"`
}

// TokenPair contains a signed Bearer access token and rotating opaque refresh token.
type TokenPair struct {
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token"`
	ExpiresAt    time.Time `json:"expires_at"`
}

// AuthResult holds an authenticated user, web session token, and optional native token pair.
type AuthResult struct {
	User         *store.User
	SessionToken string
	Tokens       *TokenPair
}

// Service implements authentication, bootstrap, token rotation, and invite management.
type Service struct {
	store           store.AuthStore
	signer          *JWTSigner
	passwordParams  Argon2Params
	dummyHash       string
	sessionTTL      time.Duration
	accessTokenTTL  time.Duration
	refreshTokenTTL time.Duration
	passkeysEnabled bool
	now             func() time.Time
}

// SetPasskeysEnabled toggles whether Status reports WebAuthn passkeys as available.
func (s *Service) SetPasskeysEnabled(enabled bool) {
	s.passkeysEnabled = enabled
}

// NewService constructs an auth Service.
func NewService(opts Options) (*Service, error) {
	if opts.Store == nil {
		return nil, errors.New("auth store must not be nil")
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	signer, err := NewJWTSigner(opts.TokenSecret, now)
	if err != nil {
		return nil, err
	}
	params := opts.PasswordParams
	if params.MemoryKiB == 0 {
		params = DefaultArgon2Params
	}
	sessionTTL := opts.SessionTTL
	if sessionTTL <= 0 {
		sessionTTL = DefaultSessionTTL
	}
	accessTTL := opts.AccessTokenTTL
	if accessTTL <= 0 {
		accessTTL = DefaultAccessTokenTTL
	}
	refreshTTL := opts.RefreshTokenTTL
	if refreshTTL <= 0 {
		refreshTTL = DefaultRefreshTokenTTL
	}

	dummyHash, err := HashPassword("dummy-password-for-timing-mitigation", params)
	if err != nil {
		return nil, fmt.Errorf("init dummy password hash: %w", err)
	}

	return &Service{
		store:           opts.Store,
		signer:          signer,
		passwordParams:  params,
		dummyHash:       dummyHash,
		sessionTTL:      sessionTTL,
		accessTokenTTL:  accessTTL,
		refreshTokenTTL: refreshTTL,
		now:             now,
	}, nil
}

// Status reports whether initial admin bootstrap is required.
func (s *Service) Status(ctx context.Context) (*Status, error) {
	count, err := s.store.CountUsers(ctx)
	if err != nil {
		return nil, err
	}
	return &Status{
		NeedsBootstrap:  count == 0,
		InviteOnly:      true,
		UserCount:       count,
		PasskeysEnabled: s.passkeysEnabled,
	}, nil
}

// Bootstrap creates the first admin user and starts a web session.
func (s *Service) Bootstrap(ctx context.Context, email, displayName, password, userAgent string) (*AuthResult, error) {
	normEmail, normName, verr := validateAccountFields(email, displayName, password)
	if verr != nil {
		return nil, verr
	}
	hash, err := HashPassword(password, s.passwordParams)
	if err != nil {
		return nil, &ValidationError{Fields: []FieldError{{Field: "password", Message: err.Error()}}}
	}

	userID, err := id.New()
	if err != nil {
		return nil, err
	}
	now := s.now().UTC()
	user := store.User{
		ID:           userID,
		Email:        normEmail,
		DisplayName:  normName,
		PasswordHash: hash,
		Role:         store.RoleAdmin,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if err := s.store.BootstrapAdmin(ctx, user); err != nil {
		return nil, err
	}

	sessToken, err := s.newSession(ctx, user.ID, userAgent, now)
	if err != nil {
		return nil, err
	}
	return &AuthResult{User: &user, SessionToken: sessToken}, nil
}

// Login verifies email/password, creates a web session, and optionally issues native tokens.
func (s *Service) Login(ctx context.Context, email, password, userAgent string, issueTokens bool) (*AuthResult, error) {
	normEmail := strings.ToLower(strings.TrimSpace(email))
	if normEmail == "" || password == "" {
		return nil, ErrInvalidCredentials
	}

	user, err := s.store.GetUserByEmail(ctx, normEmail)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			_, _ = VerifyPassword(password, s.dummyHash)
			return nil, ErrInvalidCredentials
		}
		return nil, err
	}

	ok, err := VerifyPassword(password, user.PasswordHash)
	if err != nil || !ok {
		return nil, ErrInvalidCredentials
	}

	return s.IssueSessionForUser(ctx, user, userAgent, issueTokens)
}

// IssueSessionForUser creates a web session (and optional native token pair) for an already-authenticated user.
func (s *Service) IssueSessionForUser(ctx context.Context, user *store.User, userAgent string, issueTokens bool) (*AuthResult, error) {
	now := s.now().UTC()
	sessToken, err := s.newSession(ctx, user.ID, userAgent, now)
	if err != nil {
		return nil, err
	}

	result := &AuthResult{User: user, SessionToken: sessToken}
	if issueTokens {
		pair, err := s.issueTokenPair(ctx, user, userAgent, now)
		if err != nil {
			return nil, err
		}
		result.Tokens = pair
	}
	return result, nil
}

// Logout revokes the active session cookie and optional refresh token.
func (s *Service) Logout(ctx context.Context, sessionTokenHash, rawRefreshToken string) error {
	now := s.now().UTC()
	if sessionTokenHash != "" {
		if err := s.store.DeleteSessionByTokenHash(ctx, sessionTokenHash); err != nil {
			return err
		}
	}
	if strings.TrimSpace(rawRefreshToken) != "" {
		if err := s.store.RevokeRefreshTokenByHash(ctx, HashToken(strings.TrimSpace(rawRefreshToken)), now); err != nil {
			return err
		}
	}
	return nil
}

// Refresh rotates a refresh token and issues a fresh access/refresh token pair.
func (s *Service) Refresh(ctx context.Context, rawRefreshToken string) (*TokenPair, error) {
	raw := strings.TrimSpace(rawRefreshToken)
	if raw == "" {
		return nil, ErrInvalidToken
	}

	nextID, err := id.New()
	if err != nil {
		return nil, err
	}
	nextRaw, err := GenerateOpaqueToken(32)
	if err != nil {
		return nil, err
	}
	now := s.now().UTC()

	user, err := s.store.RotateRefreshToken(ctx, HashToken(raw), store.RefreshToken{
		ID:        nextID,
		TokenHash: HashToken(nextRaw),
		ExpiresAt: now.Add(s.refreshTokenTTL),
		CreatedAt: now,
	}, now)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) || errors.Is(err, store.ErrTokenReused) {
			return nil, ErrInvalidToken
		}
		return nil, err
	}

	access, exp, err := s.signer.IssueAccessToken(user.ID, user.Role, s.accessTokenTTL)
	if err != nil {
		return nil, err
	}
	return &TokenPair{
		AccessToken:  access,
		RefreshToken: nextRaw,
		ExpiresAt:    exp,
	}, nil
}

// Register creates a member account using a valid invite code and starts a web session.
func (s *Service) Register(ctx context.Context, inviteCode, email, displayName, password, userAgent string) (*AuthResult, error) {
	normEmail, normName, verr := validateAccountFields(email, displayName, password)
	code := strings.TrimSpace(inviteCode)
	if code == "" {
		if verr == nil {
			verr = &ValidationError{}
		}
		verr.Fields = append(verr.Fields, FieldError{Field: "invite_code", Message: "is required"})
	}
	if verr != nil {
		return nil, verr
	}

	hash, err := HashPassword(password, s.passwordParams)
	if err != nil {
		return nil, &ValidationError{Fields: []FieldError{{Field: "password", Message: err.Error()}}}
	}

	userID, err := id.New()
	if err != nil {
		return nil, err
	}
	now := s.now().UTC()
	user := store.User{
		ID:           userID,
		Email:        normEmail,
		DisplayName:  normName,
		PasswordHash: hash,
		Role:         store.RoleMember,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if err := s.store.RegisterWithInvite(ctx, HashToken(code), now, user); err != nil {
		return nil, err
	}

	sessToken, err := s.newSession(ctx, user.ID, userAgent, now)
	if err != nil {
		return nil, err
	}
	return &AuthResult{User: &user, SessionToken: sessToken}, nil
}

// CreateInvite creates a new invite code and returns both metadata and the one-time raw code.
func (s *Service) CreateInvite(ctx context.Context, createdBy string, label *string, maxUses, expiresInHours int) (*store.Invite, string, error) {
	var fields []FieldError
	if maxUses == 0 {
		maxUses = 1
	}
	if maxUses < 1 {
		fields = append(fields, FieldError{Field: "max_uses", Message: "must be at least 1"})
	}
	if expiresInHours == 0 {
		expiresInHours = int(DefaultInviteTTL.Hours())
	}
	if expiresInHours < 1 || expiresInHours > 720 {
		fields = append(fields, FieldError{Field: "expires_in_hours", Message: "must be between 1 and 720"})
	}
	if len(fields) > 0 {
		return nil, "", &ValidationError{Fields: fields}
	}

	invID, err := id.New()
	if err != nil {
		return nil, "", err
	}
	code, err := GenerateOpaqueToken(18)
	if err != nil {
		return nil, "", err
	}
	var cleanLabel *string
	if label != nil {
		trimmed := strings.TrimSpace(*label)
		if trimmed != "" {
			cleanLabel = &trimmed
		}
	}
	now := s.now().UTC()
	inv := store.Invite{
		ID:        invID,
		CodeHash:  HashToken(code),
		Label:     cleanLabel,
		CreatedBy: createdBy,
		MaxUses:   maxUses,
		UsedCount: 0,
		ExpiresAt: now.Add(time.Duration(expiresInHours) * time.Hour),
		CreatedAt: now,
	}
	if err := s.store.CreateInvite(ctx, inv); err != nil {
		return nil, "", err
	}
	return &inv, code, nil
}

// ListInvites returns all invites for admin management.
func (s *Service) ListInvites(ctx context.Context) ([]store.Invite, error) {
	return s.store.ListInvites(ctx)
}

// RevokeInvite stops an invite code from being used again.
func (s *Service) RevokeInvite(ctx context.Context, inviteID string) error {
	return s.store.RevokeInvite(ctx, inviteID, s.now().UTC())
}

// AuthenticateBearer validates a Bearer JWT access token and returns the current user.
func (s *Service) AuthenticateBearer(ctx context.Context, rawToken string) (*store.User, error) {
	claims, err := s.signer.VerifyAccessToken(rawToken)
	if err != nil {
		return nil, ErrInvalidToken
	}
	user, err := s.store.GetUserByID(ctx, claims.UserID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, ErrInvalidToken
		}
		return nil, err
	}
	return user, nil
}

// AuthenticateSession validates a web session cookie token and returns the current user and token hash.
func (s *Service) AuthenticateSession(ctx context.Context, rawCookie string) (*store.User, string, error) {
	if strings.TrimSpace(rawCookie) == "" {
		return nil, "", ErrInvalidToken
	}
	tokenHash := HashToken(rawCookie)
	sess, err := s.store.GetSessionByTokenHash(ctx, tokenHash)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, "", ErrInvalidToken
		}
		return nil, "", err
	}
	now := s.now().UTC()
	if !sess.ExpiresAt.After(now) {
		_ = s.store.DeleteSessionByTokenHash(ctx, tokenHash)
		return nil, "", ErrInvalidToken
	}
	user, err := s.store.GetUserByID(ctx, sess.UserID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, "", ErrInvalidToken
		}
		return nil, "", err
	}
	if now.Sub(sess.LastSeenAt) >= 5*time.Minute {
		_ = s.store.TouchSession(ctx, sess.ID, now)
	}
	return user, tokenHash, nil
}

// SessionTTL returns the configured web session lifetime.
func (s *Service) SessionTTL() time.Duration {
	return s.sessionTTL
}

func (s *Service) newSession(ctx context.Context, userID, userAgent string, now time.Time) (string, error) {
	sessID, err := id.New()
	if err != nil {
		return "", err
	}
	raw, err := GenerateOpaqueToken(32)
	if err != nil {
		return "", err
	}
	if len(userAgent) > 512 {
		userAgent = userAgent[:512]
	}
	err = s.store.CreateSession(ctx, store.Session{
		ID:         sessID,
		UserID:     userID,
		TokenHash:  HashToken(raw),
		ExpiresAt:  now.Add(s.sessionTTL),
		CreatedAt:  now,
		LastSeenAt: now,
		UserAgent:  userAgent,
	})
	if err != nil {
		return "", err
	}
	return raw, nil
}

func (s *Service) issueTokenPair(ctx context.Context, user *store.User, deviceName string, now time.Time) (*TokenPair, error) {
	rtID, err := id.New()
	if err != nil {
		return nil, err
	}
	famID, err := id.New()
	if err != nil {
		return nil, err
	}
	rawRefresh, err := GenerateOpaqueToken(32)
	if err != nil {
		return nil, err
	}
	if len(deviceName) > 256 {
		deviceName = deviceName[:256]
	}
	err = s.store.CreateRefreshToken(ctx, store.RefreshToken{
		ID:         rtID,
		UserID:     user.ID,
		FamilyID:   famID,
		TokenHash:  HashToken(rawRefresh),
		ExpiresAt:  now.Add(s.refreshTokenTTL),
		CreatedAt:  now,
		DeviceName: deviceName,
	})
	if err != nil {
		return nil, err
	}
	access, exp, err := s.signer.IssueAccessToken(user.ID, user.Role, s.accessTokenTTL)
	if err != nil {
		return nil, err
	}
	return &TokenPair{
		AccessToken:  access,
		RefreshToken: rawRefresh,
		ExpiresAt:    exp,
	}, nil
}

func validateAccountFields(email, displayName, password string) (string, string, *ValidationError) {
	var fields []FieldError
	normEmail := strings.ToLower(strings.TrimSpace(email))
	if _, err := mail.ParseAddress(normEmail); err != nil {
		fields = append(fields, FieldError{Field: "email", Message: "must be a valid email address"})
	}
	normName := strings.TrimSpace(displayName)
	if normName == "" || len(normName) > 100 {
		fields = append(fields, FieldError{Field: "display_name", Message: "must be between 1 and 100 characters"})
	}
	if len(password) < MinPasswordLength {
		fields = append(fields, FieldError{Field: "password", Message: fmt.Sprintf("must be at least %d characters", MinPasswordLength)})
	} else if len(password) > MaxPasswordLength {
		fields = append(fields, FieldError{Field: "password", Message: fmt.Sprintf("must be at most %d characters", MaxPasswordLength)})
	}
	if len(fields) > 0 {
		return "", "", &ValidationError{Fields: fields}
	}
	return normEmail, normName, nil
}
