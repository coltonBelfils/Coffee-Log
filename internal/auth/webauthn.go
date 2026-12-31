package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"

	"coffeelog/internal/config"
	"coffeelog/internal/id"
	"coffeelog/internal/store"
)

const DefaultWebAuthnChallengeTTL = 5 * time.Minute

var (
	// ErrPasskeyChallengeInvalid indicates a missing, expired, replayed, or mismatched challenge.
	ErrPasskeyChallengeInvalid = errors.New("passkey challenge is invalid or expired")
	// ErrPasskeyVerificationFailed indicates a failed WebAuthn registration or assertion verification.
	ErrPasskeyVerificationFailed = errors.New("passkey verification failed")
)

// PasskeyOptions configures PasskeyService.
type PasskeyOptions struct {
	RPDisplayName string
	RPID          string
	RPOrigins     []string
	PasskeyStore  store.PasskeyStore
	AuthStore     store.AuthStore
	AuthService   *Service
	ChallengeTTL  time.Duration
	Now           func() time.Time
}

// PasskeyBeginResult contains a single-use challenge handle and WebAuthn protocol options.
type PasskeyBeginResult struct {
	ChallengeID string `json:"challenge_id"`
	Options     any    `json:"options"`
}

// PasskeyService manages WebAuthn/FIDO2 passkey registration, login, and credential management.
type PasskeyService struct {
	wa           *webauthn.WebAuthn
	passkeys     store.PasskeyStore
	users        store.AuthStore
	auth         *Service
	challengeTTL time.Duration
	now          func() time.Time
}

// NewPasskeyService constructs a PasskeyService backed by go-webauthn/webauthn.
func NewPasskeyService(opts PasskeyOptions) (*PasskeyService, error) {
	if opts.PasskeyStore == nil {
		return nil, errors.New("passkey store must not be nil")
	}
	if opts.AuthStore == nil {
		return nil, errors.New("auth store must not be nil")
	}
	if opts.AuthService == nil {
		return nil, errors.New("auth service must not be nil")
	}
	if strings.TrimSpace(opts.RPID) == "" || len(opts.RPOrigins) == 0 {
		return nil, errors.New("webauthn RP ID and origins are required")
	}
	displayName := strings.TrimSpace(opts.RPDisplayName)
	if displayName == "" {
		displayName = config.DefaultAppName
	}
	wa, err := webauthn.New(&webauthn.Config{
		RPDisplayName: displayName,
		RPID:          opts.RPID,
		RPOrigins:     opts.RPOrigins,
		AuthenticatorSelection: protocol.AuthenticatorSelection{
			ResidentKey:      protocol.ResidentKeyRequirementPreferred,
			UserVerification: protocol.VerificationPreferred,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("init webauthn: %w", err)
	}
	ttl := opts.ChallengeTTL
	if ttl <= 0 {
		ttl = DefaultWebAuthnChallengeTTL
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}

	opts.AuthService.SetPasskeysEnabled(true)

	return &PasskeyService{
		wa:           wa,
		passkeys:     opts.PasskeyStore,
		users:        opts.AuthStore,
		auth:         opts.AuthService,
		challengeTTL: ttl,
		now:          now,
	}, nil
}

type webAuthnUserAdapter struct {
	user  *store.User
	creds []webauthn.Credential
}

func (u webAuthnUserAdapter) WebAuthnID() []byte                         { return []byte(u.user.ID) }
func (u webAuthnUserAdapter) WebAuthnName() string                       { return u.user.Email }
func (u webAuthnUserAdapter) WebAuthnDisplayName() string                { return u.user.DisplayName }
func (u webAuthnUserAdapter) WebAuthnCredentials() []webauthn.Credential { return u.creds }

func (s *PasskeyService) loadUserAdapter(ctx context.Context, user *store.User) (webAuthnUserAdapter, []store.PasskeyCredential, error) {
	stored, err := s.passkeys.ListPasskeyCredentialsByUser(ctx, user.ID)
	if err != nil {
		return webAuthnUserAdapter{}, nil, err
	}
	waCreds := make([]webauthn.Credential, 0, len(stored))
	for _, sc := range stored {
		var transports []protocol.AuthenticatorTransport
		if sc.TransportsJSON != "" && sc.TransportsJSON != "[]" {
			_ = json.Unmarshal([]byte(sc.TransportsJSON), &transports)
		}
		var flags webauthn.CredentialFlags
		if sc.FlagsJSON != "" && sc.FlagsJSON != "{}" {
			_ = json.Unmarshal([]byte(sc.FlagsJSON), &flags)
		}
		waCreds = append(waCreds, webauthn.Credential{
			ID:              sc.CredentialID,
			PublicKey:       sc.PublicKey,
			AttestationType: sc.AttestationType,
			Transport:       transports,
			Flags:           flags,
			Authenticator: webauthn.Authenticator{
				AAGUID:       sc.AAGUID,
				SignCount:    sc.SignCount,
				CloneWarning: sc.CloneWarning,
			},
		})
	}
	return webAuthnUserAdapter{user: user, creds: waCreds}, stored, nil
}

// BeginRegistration starts a WebAuthn passkey registration ceremony for user.
func (s *PasskeyService) BeginRegistration(ctx context.Context, user *store.User) (*PasskeyBeginResult, error) {
	adapter, _, err := s.loadUserAdapter(ctx, user)
	if err != nil {
		return nil, err
	}
	exclusions := make([]protocol.CredentialDescriptor, 0, len(adapter.creds))
	for _, c := range adapter.creds {
		exclusions = append(exclusions, c.Descriptor())
	}

	creation, session, err := s.wa.BeginRegistration(
		adapter,
		webauthn.WithResidentKeyRequirement(protocol.ResidentKeyRequirementPreferred),
		webauthn.WithExclusions(exclusions),
	)
	if err != nil {
		return nil, fmt.Errorf("begin webauthn registration: %w", err)
	}

	challengeID, err := s.saveChallenge(ctx, &user.ID, store.ChallengeKindRegister, session)
	if err != nil {
		return nil, err
	}
	return &PasskeyBeginResult{
		ChallengeID: challengeID,
		Options:     creation,
	}, nil
}

// FinishRegistration verifies a credential creation response and saves the passkey.
func (s *PasskeyService) FinishRegistration(ctx context.Context, user *store.User, challengeID, nickname string, rawCredentialJSON []byte) (*store.PasskeyCredential, error) {
	ch, err := s.consumeChallenge(ctx, challengeID, store.ChallengeKindRegister)
	if err != nil {
		return nil, err
	}
	if ch.UserID == nil || *ch.UserID != user.ID {
		return nil, ErrPasskeyChallengeInvalid
	}

	var session webauthn.SessionData
	if err := json.Unmarshal([]byte(ch.SessionDataJSON), &session); err != nil {
		return nil, fmt.Errorf("unmarshal webauthn session: %w", err)
	}

	parsed, err := protocol.ParseCredentialCreationResponseBytes(rawCredentialJSON)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrPasskeyVerificationFailed, err)
	}

	adapter, _, err := s.loadUserAdapter(ctx, user)
	if err != nil {
		return nil, err
	}
	cred, err := s.wa.CreateCredential(adapter, session, parsed)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrPasskeyVerificationFailed, err)
	}

	transportsJSON, _ := json.Marshal(cred.Transport)
	if len(transportsJSON) == 0 || string(transportsJSON) == "null" {
		transportsJSON = []byte("[]")
	}
	flagsJSON, _ := json.Marshal(cred.Flags)
	if len(flagsJSON) == 0 || string(flagsJSON) == "null" {
		flagsJSON = []byte("{}")
	}

	cleanNickname := strings.TrimSpace(nickname)
	if len(cleanNickname) > 100 {
		cleanNickname = cleanNickname[:100]
	}
	credID, err := id.New()
	if err != nil {
		return nil, err
	}
	now := s.now().UTC()
	stored := store.PasskeyCredential{
		ID:              credID,
		UserID:          user.ID,
		CredentialID:    cred.ID,
		PublicKey:       cred.PublicKey,
		AttestationType: cred.AttestationType,
		AAGUID:          cred.Authenticator.AAGUID,
		SignCount:       cred.Authenticator.SignCount,
		CloneWarning:    cred.Authenticator.CloneWarning,
		TransportsJSON:  string(transportsJSON),
		FlagsJSON:       string(flagsJSON),
		Nickname:        cleanNickname,
		CreatedAt:       now,
	}
	if err := s.passkeys.CreatePasskeyCredential(ctx, stored); err != nil {
		return nil, err
	}
	return &stored, nil
}

// BeginLogin starts either a discoverable passkey login (empty email) or an email-hinted login.
func (s *PasskeyService) BeginLogin(ctx context.Context, email string) (*PasskeyBeginResult, error) {
	normEmail := strings.ToLower(strings.TrimSpace(email))
	if normEmail == "" {
		assertion, session, err := s.wa.BeginDiscoverableLogin(
			webauthn.WithUserVerification(protocol.VerificationPreferred),
		)
		if err != nil {
			return nil, fmt.Errorf("begin discoverable webauthn login: %w", err)
		}
		challengeID, err := s.saveChallenge(ctx, nil, store.ChallengeKindLogin, session)
		if err != nil {
			return nil, err
		}
		return &PasskeyBeginResult{
			ChallengeID: challengeID,
			Options:     assertion,
		}, nil
	}

	user, err := s.users.GetUserByEmail(ctx, normEmail)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, ErrInvalidCredentials
		}
		return nil, err
	}
	adapter, _, err := s.loadUserAdapter(ctx, user)
	if err != nil {
		return nil, err
	}
	if len(adapter.creds) == 0 {
		return nil, ErrInvalidCredentials
	}
	assertion, session, err := s.wa.BeginLogin(
		adapter,
		webauthn.WithUserVerification(protocol.VerificationPreferred),
	)
	if err != nil {
		return nil, fmt.Errorf("begin webauthn login: %w", err)
	}
	challengeID, err := s.saveChallenge(ctx, &user.ID, store.ChallengeKindLogin, session)
	if err != nil {
		return nil, err
	}
	return &PasskeyBeginResult{
		ChallengeID: challengeID,
		Options:     assertion,
	}, nil
}

// FinishLogin verifies a WebAuthn assertion and issues a web session (plus optional native tokens).
func (s *PasskeyService) FinishLogin(ctx context.Context, challengeID string, rawCredentialJSON []byte, userAgent string, issueTokens bool) (*AuthResult, error) {
	ch, err := s.consumeChallenge(ctx, challengeID, store.ChallengeKindLogin)
	if err != nil {
		return nil, err
	}

	var session webauthn.SessionData
	if err := json.Unmarshal([]byte(ch.SessionDataJSON), &session); err != nil {
		return nil, fmt.Errorf("unmarshal webauthn session: %w", err)
	}

	parsed, err := protocol.ParseCredentialRequestResponseBytes(rawCredentialJSON)
	if err != nil {
		return nil, ErrInvalidCredentials
	}

	var matchedUser *store.User
	var storedCreds []store.PasskeyCredential
	var validatedCred *webauthn.Credential

	if ch.UserID == nil {
		validatedCred, err = s.wa.ValidateDiscoverableLogin(func(_, userHandle []byte) (webauthn.User, error) {
			u, loadErr := s.users.GetUserByID(ctx, string(userHandle))
			if loadErr != nil {
				return nil, loadErr
			}
			adapter, sc, loadErr := s.loadUserAdapter(ctx, u)
			if loadErr != nil {
				return nil, loadErr
			}
			matchedUser = u
			storedCreds = sc
			return adapter, nil
		}, session, parsed)
		if err != nil || matchedUser == nil || validatedCred == nil {
			return nil, ErrInvalidCredentials
		}
	} else {
		u, loadErr := s.users.GetUserByID(ctx, *ch.UserID)
		if loadErr != nil {
			return nil, ErrInvalidCredentials
		}
		adapter, sc, loadErr := s.loadUserAdapter(ctx, u)
		if loadErr != nil {
			return nil, loadErr
		}
		validatedCred, err = s.wa.ValidateLogin(adapter, session, parsed)
		if err != nil || validatedCred == nil {
			return nil, ErrInvalidCredentials
		}
		matchedUser = u
		storedCreds = sc
	}

	var storedID string
	for _, sc := range storedCreds {
		if bytes.Equal(sc.CredentialID, validatedCred.ID) {
			storedID = sc.ID
			break
		}
	}
	if storedID == "" {
		return nil, ErrInvalidCredentials
	}

	flagsJSON, _ := json.Marshal(validatedCred.Flags)
	if len(flagsJSON) == 0 || string(flagsJSON) == "null" {
		flagsJSON = []byte("{}")
	}
	if err := s.passkeys.UpdatePasskeyUsage(
		ctx,
		storedID,
		validatedCred.Authenticator.SignCount,
		validatedCred.Authenticator.CloneWarning,
		string(flagsJSON),
		s.now().UTC(),
	); err != nil {
		return nil, err
	}

	return s.auth.IssueSessionForUser(ctx, matchedUser, userAgent, issueTokens)
}

// ListCredentials returns passkey metadata owned by userID.
func (s *PasskeyService) ListCredentials(ctx context.Context, userID string) ([]store.PasskeyCredential, error) {
	return s.passkeys.ListPasskeyCredentialsByUser(ctx, userID)
}

// RenameCredential updates a passkey's nickname.
func (s *PasskeyService) RenameCredential(ctx context.Context, userID, credID, nickname string) (*store.PasskeyCredential, error) {
	clean := strings.TrimSpace(nickname)
	if clean == "" || len(clean) > 100 {
		return nil, &ValidationError{Fields: []FieldError{{Field: "nickname", Message: "must be between 1 and 100 characters"}}}
	}
	return s.passkeys.UpdatePasskeyNickname(ctx, userID, credID, clean)
}

// DeleteCredential removes a passkey while preventing lockout if it is the user's last factor.
func (s *PasskeyService) DeleteCredential(ctx context.Context, userID, credID string) error {
	return s.passkeys.DeletePasskeyCredential(ctx, userID, credID)
}

func (s *PasskeyService) saveChallenge(ctx context.Context, userID *string, kind string, session *webauthn.SessionData) (string, error) {
	challengeID, err := id.New()
	if err != nil {
		return "", err
	}
	raw, err := json.Marshal(session)
	if err != nil {
		return "", fmt.Errorf("marshal webauthn session: %w", err)
	}
	now := s.now().UTC()
	if err := s.passkeys.CreateWebAuthnChallenge(ctx, store.WebAuthnChallenge{
		ID:              challengeID,
		UserID:          userID,
		Kind:            kind,
		SessionDataJSON: string(raw),
		ExpiresAt:       now.Add(s.challengeTTL),
		CreatedAt:       now,
	}, now); err != nil {
		return "", err
	}
	return challengeID, nil
}

func (s *PasskeyService) consumeChallenge(ctx context.Context, challengeID, kind string) (*store.WebAuthnChallenge, error) {
	cid := strings.TrimSpace(challengeID)
	if cid == "" {
		return nil, ErrPasskeyChallengeInvalid
	}
	ch, err := s.passkeys.ConsumeWebAuthnChallenge(ctx, cid, kind, s.now().UTC())
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, ErrPasskeyChallengeInvalid
		}
		return nil, err
	}
	return ch, nil
}
