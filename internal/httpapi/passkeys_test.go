package httpapi_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"testing"

	"github.com/go-webauthn/webauthn/protocol"

	"coffeelog/internal/auth"
	"coffeelog/internal/httpapi"
	"coffeelog/internal/store"
	"coffeelog/internal/store/sqlite"
	"coffeelog/migrations"
)

type httpTestAuth struct {
	rpID       string
	origin     string
	credID     []byte
	userHandle []byte
	priv       *ecdsa.PrivateKey
	signCount  uint32
}

func newHTTPTestAuth(t *testing.T, rpID, origin string) *httpTestAuth {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	cid := make([]byte, 32)
	_, _ = rand.Read(cid)
	return &httpTestAuth{rpID: rpID, origin: origin, credID: cid, priv: priv}
}

func encodeCBORBytes(b []byte) []byte {
	n := len(b)
	switch {
	case n < 24:
		return append([]byte{0x40 | byte(n)}, b...)
	case n < 256:
		return append([]byte{0x58, byte(n)}, b...)
	default:
		return append([]byte{0x59, byte(n >> 8), byte(n)}, b...)
	}
}

func encodeCBORText(s string) []byte {
	return append([]byte{0x60 | byte(len(s))}, s...)
}

func (a *httpTestAuth) registerPayload(t *testing.T, rawOpts json.RawMessage) json.RawMessage {
	t.Helper()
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
	a.userHandle = userHandle
	clientData, _ := json.Marshal(map[string]any{
		"type":        "webauthn.create",
		"challenge":   creation.Response.Challenge.String(),
		"origin":      a.origin,
		"crossOrigin": false,
	})
	x, y := make([]byte, 32), make([]byte, 32)
	a.priv.PublicKey.X.FillBytes(x)
	a.priv.PublicKey.Y.FillBytes(y)
	cose := []byte{0xa5, 0x01, 0x02, 0x03, 0x26, 0x20, 0x01, 0x21}
	cose = append(cose, encodeCBORBytes(x)...)
	cose = append(cose, 0x22)
	cose = append(cose, encodeCBORBytes(y)...)
	rpHash := sha256.Sum256([]byte(a.rpID))
	var ad []byte
	ad = append(ad, rpHash[:]...)
	ad = append(ad, 0x45, 0, 0, 0, 0)
	ad = append(ad, make([]byte, 16)...)
	var cl [2]byte
	binary.BigEndian.PutUint16(cl[:], uint16(len(a.credID)))
	ad = append(ad, cl[:]...)
	ad = append(ad, a.credID...)
	ad = append(ad, cose...)

	att := []byte{0xa3}
	att = append(att, encodeCBORText("fmt")...)
	att = append(att, encodeCBORText("none")...)
	att = append(att, encodeCBORText("attStmt")...)
	att = append(att, 0xa0)
	att = append(att, encodeCBORText("authData")...)
	att = append(att, encodeCBORBytes(ad)...)
	idB64 := base64.RawURLEncoding.EncodeToString(a.credID)
	out, _ := json.Marshal(map[string]any{
		"id":    idB64,
		"rawId": idB64,
		"type":  "public-key",
		"response": map[string]any{
			"clientDataJSON":    base64.RawURLEncoding.EncodeToString(clientData),
			"attestationObject": base64.RawURLEncoding.EncodeToString(att),
		},
	})
	return out
}

func (a *httpTestAuth) loginPayload(t *testing.T, rawOpts json.RawMessage) json.RawMessage {
	t.Helper()
	a.signCount++
	var req protocol.CredentialAssertion
	if err := json.Unmarshal(rawOpts, &req); err != nil {
		t.Fatalf("unmarshal assertion options: %v", err)
	}
	clientData, _ := json.Marshal(map[string]any{
		"type":        "webauthn.get",
		"challenge":   req.Response.Challenge.String(),
		"origin":      a.origin,
		"crossOrigin": false,
	})
	rpHash := sha256.Sum256([]byte(a.rpID))
	var ad []byte
	ad = append(ad, rpHash[:]...)
	ad = append(ad, 0x05)
	var sc [4]byte
	binary.BigEndian.PutUint32(sc[:], a.signCount)
	ad = append(ad, sc[:]...)
	cdHash := sha256.Sum256(clientData)
	signed := append(append([]byte(nil), ad...), cdHash[:]...)
	digest := sha256.Sum256(signed)
	sig, err := ecdsa.SignASN1(rand.Reader, a.priv, digest[:])
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	idB64 := base64.RawURLEncoding.EncodeToString(a.credID)
	out, _ := json.Marshal(map[string]any{
		"id":    idB64,
		"rawId": idB64,
		"type":  "public-key",
		"response": map[string]any{
			"clientDataJSON":    base64.RawURLEncoding.EncodeToString(clientData),
			"authenticatorData": base64.RawURLEncoding.EncodeToString(ad),
			"signature":         base64.RawURLEncoding.EncodeToString(sig),
			"userHandle":        base64.RawURLEncoding.EncodeToString(a.userHandle),
		},
	})
	return out
}

func TestPasskeysHTTPFlow(t *testing.T) {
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
	authSvc, err := auth.NewService(auth.Options{
		Store:          authStore,
		TokenSecret:    []byte("0123456789abcdef0123456789abcdef"),
		PasswordParams: auth.FastTestArgon2Params,
	})
	if err != nil {
		t.Fatalf("new auth service: %v", err)
	}
	pkSvc, err := auth.NewPasskeyService(auth.PasskeyOptions{
		RPDisplayName: "Coffee Log",
		RPID:          "localhost",
		RPOrigins:     []string{"http://localhost:5173"},
		PasskeyStore:  sqlite.NewPasskeyStore(db),
		AuthStore:     authStore,
		AuthService:   authSvc,
	})
	if err != nil {
		t.Fatalf("new passkey service: %v", err)
	}
	h := httpapi.NewRouter(httpapi.Dependencies{
		AppName:      "Coffee Log",
		DB:           db,
		Auth:         authSvc,
		Passkeys:     pkSvc,
		CookieSecure: false,
		Logger:       slog.New(slog.NewTextHandler(io.Discard, nil)),
	})

	// auth/status reports passkeys_enabled: true.
	rec := doJSON(t, h, http.MethodGet, "/api/v1/auth/status", nil, nil, "")
	var st auth.Status
	_ = json.Unmarshal(rec.Body.Bytes(), &st)
	if !st.PasskeysEnabled {
		t.Fatalf("expected passkeys_enabled=true, got %+v", st)
	}

	// Bootstrap admin + register a member for cross-user authorization check.
	rec = doJSON(t, h, http.MethodPost, "/api/v1/auth/bootstrap", map[string]string{
		"email": "admin@example.com", "display_name": "Admin", "password": "strong-admin-password",
	}, nil, "")
	adminCookie := findCookie(rec.Result(), "coffeelog_session")

	rec = doJSON(t, h, http.MethodPost, "/api/v1/auth/invites", map[string]any{"max_uses": 1}, adminCookie, "")
	var inv struct{ Code string `json:"code"` }
	_ = json.Unmarshal(rec.Body.Bytes(), &inv)
	rec = doJSON(t, h, http.MethodPost, "/api/v1/auth/register", map[string]string{
		"invite_code": inv.Code, "email": "member@example.com", "display_name": "Member", "password": "strong-member-password",
	}, nil, "")
	memberCookie := findCookie(rec.Result(), "coffeelog_session")

	// Registration begin/finish.
	rec = doJSON(t, h, http.MethodPost, "/api/v1/auth/passkeys/register/begin", nil, adminCookie, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("register/begin = %d (%s)", rec.Code, rec.Body.String())
	}
	var begin struct {
		ChallengeID string          `json:"challenge_id"`
		Options     json.RawMessage `json:"options"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &begin)

	va := newHTTPTestAuth(t, "localhost", "http://localhost:5173")
	credJSON := va.registerPayload(t, begin.Options)
	rec = doJSON(t, h, http.MethodPost, "/api/v1/auth/passkeys/register/finish", map[string]any{
		"challenge_id": begin.ChallengeID,
		"nickname":     "Desk Key",
		"credential":   credJSON,
	}, adminCookie, "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("register/finish = %d (%s)", rec.Code, rec.Body.String())
	}
	var created store.PasskeyCredential
	_ = json.Unmarshal(rec.Body.Bytes(), &created)

	// List & rename.
	rec = doJSON(t, h, http.MethodGet, "/api/v1/auth/passkeys", nil, adminCookie, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("list passkeys = %d", rec.Code)
	}
	rec = doJSON(t, h, http.MethodPatch, "/api/v1/auth/passkeys/"+created.ID, map[string]string{"nickname": "Home Mac"}, adminCookie, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("rename passkey = %d (%s)", rec.Code, rec.Body.String())
	}

	// Discoverable passkey login returns cookie + native token pair.
	rec = doJSON(t, h, http.MethodPost, "/api/v1/auth/passkeys/login/begin", map[string]string{}, nil, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("login/begin = %d (%s)", rec.Code, rec.Body.String())
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &begin)
	assertJSON := va.loginPayload(t, begin.Options)
	rec = doJSON(t, h, http.MethodPost, "/api/v1/auth/passkeys/login/finish", map[string]any{
		"challenge_id": begin.ChallengeID,
		"issue_tokens": true,
		"credential":   assertJSON,
	}, nil, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("login/finish = %d (%s)", rec.Code, rec.Body.String())
	}
	if findCookie(rec.Result(), "coffeelog_session") == nil {
		t.Fatal("expected session cookie on passkey login")
	}
	var loginResp struct {
		User   store.User     `json:"user"`
		Tokens auth.TokenPair `json:"tokens"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &loginResp)
	if loginResp.Tokens.AccessToken == "" || loginResp.Tokens.RefreshToken == "" {
		t.Fatalf("expected native token pair on passkey login, got %+v", loginResp.Tokens)
	}

	// Cross-user delete returns 404.
	if rec := doJSON(t, h, http.MethodDelete, "/api/v1/auth/passkeys/"+created.ID, nil, memberCookie, ""); rec.Code != http.StatusNotFound {
		t.Fatalf("cross-user delete = %d, want 404", rec.Code)
	}
	// Owner delete succeeds.
	if rec := doJSON(t, h, http.MethodDelete, "/api/v1/auth/passkeys/"+created.ID, nil, adminCookie, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("owner delete = %d, want 204", rec.Code)
	}
}
