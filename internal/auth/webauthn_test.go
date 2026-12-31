package auth_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/go-webauthn/webauthn/protocol"

	"coffeelog/internal/auth"
	"coffeelog/internal/store"
	"coffeelog/internal/store/sqlite"
	"coffeelog/migrations"
)

type virtualAuthenticator struct {
	rpID       string
	origin     string
	credID     []byte
	userHandle []byte
	priv       *ecdsa.PrivateKey
	signCount  uint32
}

func newVirtualAuthenticator(t *testing.T, rpID, origin string) *virtualAuthenticator {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate p256 key: %v", err)
	}
	credID := make([]byte, 32)
	if _, err := rand.Read(credID); err != nil {
		t.Fatalf("generate cred id: %v", err)
	}
	return &virtualAuthenticator{
		rpID:   rpID,
		origin: origin,
		credID: credID,
		priv:   priv,
	}
}

func cborBytes(b []byte) []byte {
	n := len(b)
	var hdr []byte
	switch {
	case n < 24:
		hdr = []byte{0x40 | byte(n)}
	case n < 256:
		hdr = []byte{0x58, byte(n)}
	default:
		hdr = []byte{0x59, byte(n >> 8), byte(n)}
	}
	return append(hdr, b...)
}

func cborText(s string) []byte {
	return append([]byte{0x60 | byte(len(s))}, s...)
}

func (va *virtualAuthenticator) createCredentialJSON(t *testing.T, options any) []byte {
	t.Helper()
	rawOpts, err := json.Marshal(options)
	if err != nil {
		t.Fatalf("marshal creation options: %v", err)
	}
	var creation protocol.CredentialCreation
	if err := json.Unmarshal(rawOpts, &creation); err != nil {
		t.Fatalf("unmarshal creation options: %v", err)
	}
	userHandleStr, ok := creation.Response.User.ID.(string)
	if !ok {
		t.Fatalf("unexpected user.id type %T", creation.Response.User.ID)
	}
	userHandle, err := base64.RawURLEncoding.DecodeString(userHandleStr)
	if err != nil {
		t.Fatalf("decode user.id: %v", err)
	}
	va.userHandle = userHandle

	clientData, err := json.Marshal(map[string]any{
		"type":        "webauthn.create",
		"challenge":   creation.Response.Challenge.String(),
		"origin":      va.origin,
		"crossOrigin": false,
	})
	if err != nil {
		t.Fatalf("marshal clientData: %v", err)
	}

	x := make([]byte, 32)
	y := make([]byte, 32)
	va.priv.PublicKey.X.FillBytes(x)
	va.priv.PublicKey.Y.FillBytes(y)

	// COSE EC2 P-256 ES256 key: {1: 2, 3: -7, -1: 1, -2: x, -3: y}
	var cose []byte
	cose = append(cose, 0xa5)
	cose = append(cose, 0x01, 0x02)
	cose = append(cose, 0x03, 0x26)
	cose = append(cose, 0x20, 0x01)
	cose = append(cose, 0x21)
	cose = append(cose, cborBytes(x)...)
	cose = append(cose, 0x22)
	cose = append(cose, cborBytes(y)...)

	rpHash := sha256.Sum256([]byte(va.rpID))
	var authData []byte
	authData = append(authData, rpHash[:]...)
	authData = append(authData, 0x45) // UP | UV | AT
	var sc [4]byte
	binary.BigEndian.PutUint32(sc[:], va.signCount)
	authData = append(authData, sc[:]...)
	authData = append(authData, make([]byte, 16)...) // AAGUID
	var cl [2]byte
	binary.BigEndian.PutUint16(cl[:], uint16(len(va.credID)))
	authData = append(authData, cl[:]...)
	authData = append(authData, va.credID...)
	authData = append(authData, cose...)

	// Attestation object: {"fmt": "none", "attStmt": {}, "authData": authData}
	var attObj []byte
	attObj = append(attObj, 0xa3)
	attObj = append(attObj, cborText("fmt")...)
	attObj = append(attObj, cborText("none")...)
	attObj = append(attObj, cborText("attStmt")...)
	attObj = append(attObj, 0xa0)
	attObj = append(attObj, cborText("authData")...)
	attObj = append(attObj, cborBytes(authData)...)

	idB64 := base64.RawURLEncoding.EncodeToString(va.credID)
	payload, err := json.Marshal(map[string]any{
		"id":    idB64,
		"rawId": idB64,
		"type":  "public-key",
		"response": map[string]any{
			"clientDataJSON":    base64.RawURLEncoding.EncodeToString(clientData),
			"attestationObject": base64.RawURLEncoding.EncodeToString(attObj),
			"transports":        []string{"internal"},
		},
	})
	if err != nil {
		t.Fatalf("marshal credential creation payload: %v", err)
	}
	return payload
}

func (va *virtualAuthenticator) assertionJSON(t *testing.T, options any) []byte {
	t.Helper()
	va.signCount++
	rawOpts, err := json.Marshal(options)
	if err != nil {
		t.Fatalf("marshal assertion options: %v", err)
	}
	var req protocol.CredentialAssertion
	if err := json.Unmarshal(rawOpts, &req); err != nil {
		t.Fatalf("unmarshal assertion options: %v", err)
	}

	clientData, err := json.Marshal(map[string]any{
		"type":        "webauthn.get",
		"challenge":   req.Response.Challenge.String(),
		"origin":      va.origin,
		"crossOrigin": false,
	})
	if err != nil {
		t.Fatalf("marshal clientData: %v", err)
	}

	rpHash := sha256.Sum256([]byte(va.rpID))
	var authData []byte
	authData = append(authData, rpHash[:]...)
	authData = append(authData, 0x05) // UP | UV
	var sc [4]byte
	binary.BigEndian.PutUint32(sc[:], va.signCount)
	authData = append(authData, sc[:]...)

	cdHash := sha256.Sum256(clientData)
	signed := append(append([]byte(nil), authData...), cdHash[:]...)
	digest := sha256.Sum256(signed)
	sig, err := ecdsa.SignASN1(rand.Reader, va.priv, digest[:])
	if err != nil {
		t.Fatalf("sign assertion: %v", err)
	}

	idB64 := base64.RawURLEncoding.EncodeToString(va.credID)
	payload, err := json.Marshal(map[string]any{
		"id":    idB64,
		"rawId": idB64,
		"type":  "public-key",
		"response": map[string]any{
			"clientDataJSON":    base64.RawURLEncoding.EncodeToString(clientData),
			"authenticatorData": base64.RawURLEncoding.EncodeToString(authData),
			"signature":         base64.RawURLEncoding.EncodeToString(sig),
			"userHandle":        base64.RawURLEncoding.EncodeToString(va.userHandle),
		},
	})
	if err != nil {
		t.Fatalf("marshal assertion payload: %v", err)
	}
	return payload
}

func TestPasskeyServiceFullCeremony(t *testing.T) {
	ctx := context.Background()
	db, err := sqlite.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer db.Close()
	if _, err := sqlite.Migrate(ctx, db, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	authStore := sqlite.NewAuthStore(db)
	passkeyStore := sqlite.NewPasskeyStore(db)
	now := time.Date(2026, 12, 31, 3, 0, 0, 0, time.UTC)
	nowFn := func() time.Time { return now }

	authSvc, err := auth.NewService(auth.Options{
		Store:          authStore,
		TokenSecret:    []byte("0123456789abcdef0123456789abcdef"),
		PasswordParams: auth.FastTestArgon2Params,
		Now:            nowFn,
	})
	if err != nil {
		t.Fatalf("new auth service: %v", err)
	}
	pkSvc, err := auth.NewPasskeyService(auth.PasskeyOptions{
		RPDisplayName: "Coffee Log",
		RPID:          "localhost",
		RPOrigins:     []string{"http://localhost:5173"},
		PasskeyStore:  passkeyStore,
		AuthStore:     authStore,
		AuthService:   authSvc,
		Now:           nowFn,
	})
	if err != nil {
		t.Fatalf("new passkey service: %v", err)
	}

	st, err := authSvc.Status(ctx)
	if err != nil || !st.PasskeysEnabled {
		t.Fatalf("expected PasskeysEnabled=true, got %+v err=%v", st, err)
	}

	boot, err := authSvc.Bootstrap(ctx, "owner@example.com", "Owner", "strong-admin-password", "test")
	if err != nil {
		t.Fatalf("bootstrap: %v", err)
	}

	va := newVirtualAuthenticator(t, "localhost", "http://localhost:5173")

	// Register passkey.
	regBegin, err := pkSvc.BeginRegistration(ctx, boot.User)
	if err != nil {
		t.Fatalf("BeginRegistration: %v", err)
	}
	regJSON := va.createCredentialJSON(t, regBegin.Options)
	cred, err := pkSvc.FinishRegistration(ctx, boot.User, regBegin.ChallengeID, "Laptop Touch ID", regJSON)
	if err != nil {
		t.Fatalf("FinishRegistration: %v", err)
	}
	if cred.Nickname != "Laptop Touch ID" {
		t.Errorf("nickname = %q", cred.Nickname)
	}

	// Challenge replay fails.
	if _, err := pkSvc.FinishRegistration(ctx, boot.User, regBegin.ChallengeID, "Replay", regJSON); !errors.Is(err, auth.ErrPasskeyChallengeInvalid) {
		t.Fatalf("replay err = %v, want ErrPasskeyChallengeInvalid", err)
	}

	// Discoverable login (empty email) succeeds and increments sign count.
	loginBegin, err := pkSvc.BeginLogin(ctx, "")
	if err != nil {
		t.Fatalf("BeginLogin discoverable: %v", err)
	}
	assertJSON := va.assertionJSON(t, loginBegin.Options)
	res, err := pkSvc.FinishLogin(ctx, loginBegin.ChallengeID, assertJSON, "safari", true)
	if err != nil {
		t.Fatalf("FinishLogin discoverable: %v", err)
	}
	if res.User.ID != boot.User.ID || res.SessionToken == "" || res.Tokens == nil {
		t.Fatalf("unexpected login result: %+v", res)
	}
	stored, err := passkeyStore.GetPasskeyCredentialByID(ctx, boot.User.ID, cred.ID)
	if err != nil || stored.SignCount != 1 || stored.LastUsedAt == nil {
		t.Fatalf("expected sign count 1 and last_used_at set, got %+v err=%v", stored, err)
	}

	// Email-hinted login succeeds and increments sign count again.
	hintBegin, err := pkSvc.BeginLogin(ctx, "OWNER@example.com")
	if err != nil {
		t.Fatalf("BeginLogin hinted: %v", err)
	}
	hintAssert := va.assertionJSON(t, hintBegin.Options)
	if _, err := pkSvc.FinishLogin(ctx, hintBegin.ChallengeID, hintAssert, "chrome", false); err != nil {
		t.Fatalf("FinishLogin hinted: %v", err)
	}
	stored, _ = passkeyStore.GetPasskeyCredentialByID(ctx, boot.User.ID, cred.ID)
	if stored.SignCount != 2 {
		t.Errorf("sign count = %d, want 2", stored.SignCount)
	}

	// Rename & delete passkey.
	renamed, err := pkSvc.RenameCredential(ctx, boot.User.ID, cred.ID, "My MacBook")
	if err != nil || renamed.Nickname != "My MacBook" {
		t.Fatalf("RenameCredential = %+v err=%v", renamed, err)
	}
	if err := pkSvc.DeleteCredential(ctx, boot.User.ID, cred.ID); err != nil {
		t.Fatalf("DeleteCredential: %v", err)
	}
	if err := pkSvc.DeleteCredential(ctx, boot.User.ID, cred.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("second DeleteCredential err = %v, want ErrNotFound", err)
	}
}
