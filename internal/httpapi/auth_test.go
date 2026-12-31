package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"coffeelog/internal/auth"
	"coffeelog/internal/httpapi"
	"coffeelog/internal/store"
	"coffeelog/internal/store/sqlite"
	"coffeelog/migrations"
)

func setupAuthTestRouter(t *testing.T) http.Handler {
	t.Helper()
	ctx := context.Background()
	db, err := sqlite.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := sqlite.Migrate(ctx, db, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	authSvc, err := auth.NewService(auth.Options{
		Store:          sqlite.NewAuthStore(db),
		TokenSecret:    []byte("0123456789abcdef0123456789abcdef"),
		PasswordParams: auth.FastTestArgon2Params,
	})
	if err != nil {
		t.Fatalf("new auth service: %v", err)
	}
	return httpapi.NewRouter(httpapi.Dependencies{
		AppName:      "Coffee Log",
		DB:           db,
		Auth:         authSvc,
		CookieSecure: false,
		Logger:       slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
}

func doJSON(t *testing.T, h http.Handler, method, path string, body any, cookie *http.Cookie, bearer string) *httptest.ResponseRecorder {
	t.Helper()
	var buf io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal request: %v", err)
		}
		buf = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, buf)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func findCookie(res *http.Response, name string) *http.Cookie {
	for _, c := range res.Cookies() {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func TestAuthEndToEndFlow(t *testing.T) {
	h := setupAuthTestRouter(t)

	// 1. Before bootstrap.
	rec := doJSON(t, h, http.MethodGet, "/api/v1/auth/status", nil, nil, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status code = %d, want 200", rec.Code)
	}
	var status auth.Status
	if err := json.Unmarshal(rec.Body.Bytes(), &status); err != nil {
		t.Fatalf("unmarshal status: %v", err)
	}
	if !status.NeedsBootstrap || status.UserCount != 0 || !status.InviteOnly {
		t.Fatalf("unexpected initial status: %+v", status)
	}

	// 2. Unauthenticated /me rejected.
	if rec := doJSON(t, h, http.MethodGet, "/api/v1/auth/me", nil, nil, ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauth /me = %d, want 401", rec.Code)
	}

	// 3. Validation error on weak bootstrap password.
	if rec := doJSON(t, h, http.MethodPost, "/api/v1/auth/bootstrap", map[string]string{
		"email": "owner@example.com", "display_name": "Owner", "password": "short",
	}, nil, ""); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("weak bootstrap = %d, want 422", rec.Code)
	}

	// 4. First bootstrap succeeds and sets HttpOnly cookie.
	rec = doJSON(t, h, http.MethodPost, "/api/v1/auth/bootstrap", map[string]string{
		"email": "Owner@Example.com", "display_name": "Owner", "password": "strong-admin-password",
	}, nil, "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("bootstrap = %d (%s), want 201", rec.Code, rec.Body.String())
	}
	adminCookie := findCookie(rec.Result(), "coffeelog_session")
	if adminCookie == nil || !adminCookie.HttpOnly || adminCookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("unexpected session cookie: %+v", adminCookie)
	}

	// 5. Second bootstrap permanently closed (409).
	if rec := doJSON(t, h, http.MethodPost, "/api/v1/auth/bootstrap", map[string]string{
		"email": "other@example.com", "display_name": "Other", "password": "another-strong-password",
	}, nil, ""); rec.Code != http.StatusConflict {
		t.Fatalf("second bootstrap = %d, want 409", rec.Code)
	}

	// 6. Status updated and /me works via cookie.
	rec = doJSON(t, h, http.MethodGet, "/api/v1/auth/status", nil, nil, "")
	_ = json.Unmarshal(rec.Body.Bytes(), &status)
	if status.NeedsBootstrap || status.UserCount != 1 {
		t.Fatalf("unexpected post-bootstrap status: %+v", status)
	}
	rec = doJSON(t, h, http.MethodGet, "/api/v1/auth/me", nil, adminCookie, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("cookie /me = %d, want 200", rec.Code)
	}

	// 7. Login with issue_tokens=true returns Bearer access + refresh pair.
	rec = doJSON(t, h, http.MethodPost, "/api/v1/auth/login", map[string]any{
		"email": "owner@example.com", "password": "strong-admin-password", "issue_tokens": true,
	}, nil, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("login = %d (%s), want 200", rec.Code, rec.Body.String())
	}
	var loginResp struct {
		User   store.User     `json:"user"`
		Tokens auth.TokenPair `json:"tokens"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &loginResp); err != nil {
		t.Fatalf("unmarshal login: %v", err)
	}
	if loginResp.Tokens.AccessToken == "" || loginResp.Tokens.RefreshToken == "" {
		t.Fatalf("expected non-empty token pair, got %+v", loginResp.Tokens)
	}

	// /me works with Bearer token.
	if rec := doJSON(t, h, http.MethodGet, "/api/v1/auth/me", nil, nil, loginResp.Tokens.AccessToken); rec.Code != http.StatusOK {
		t.Fatalf("bearer /me = %d, want 200", rec.Code)
	}

	// 8. Refresh rotates tokens; replaying old token returns 401 AND kills the new token.
	rec = doJSON(t, h, http.MethodPost, "/api/v1/auth/refresh", map[string]string{
		"refresh_token": loginResp.Tokens.RefreshToken,
	}, nil, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("refresh = %d (%s), want 200", rec.Code, rec.Body.String())
	}
	var rotated auth.TokenPair
	if err := json.Unmarshal(rec.Body.Bytes(), &rotated); err != nil {
		t.Fatalf("unmarshal rotated: %v", err)
	}
	if rotated.RefreshToken == loginResp.Tokens.RefreshToken {
		t.Fatal("expected rotated refresh token to differ")
	}

	// Replay old token -> 401.
	if rec := doJSON(t, h, http.MethodPost, "/api/v1/auth/refresh", map[string]string{
		"refresh_token": loginResp.Tokens.RefreshToken,
	}, nil, ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("replayed refresh = %d, want 401", rec.Code)
	}
	// New token in compromised family -> 401.
	if rec := doJSON(t, h, http.MethodPost, "/api/v1/auth/refresh", map[string]string{
		"refresh_token": rotated.RefreshToken,
	}, nil, ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("family-revoked refresh = %d, want 401", rec.Code)
	}

	// 9. Admin creates & lists invite; member registers; reused invite fails; member forbidden from invites.
	rec = doJSON(t, h, http.MethodPost, "/api/v1/auth/invites", map[string]any{
		"label": "Coffee friend", "max_uses": 1, "expires_in_hours": 24,
	}, adminCookie, "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("create invite = %d (%s), want 201", rec.Code, rec.Body.String())
	}
	var invCreated struct {
		Invite store.Invite `json:"invite"`
		Code   string       `json:"code"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &invCreated); err != nil {
		t.Fatalf("unmarshal invite: %v", err)
	}
	if rec := doJSON(t, h, http.MethodGet, "/api/v1/auth/invites", nil, adminCookie, ""); rec.Code != http.StatusOK {
		t.Fatalf("list invites = %d, want 200", rec.Code)
	}

	rec = doJSON(t, h, http.MethodPost, "/api/v1/auth/register", map[string]string{
		"invite_code": invCreated.Code, "email": "friend@example.com", "display_name": "Friend", "password": "strong-member-password",
	}, nil, "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("register = %d (%s), want 201", rec.Code, rec.Body.String())
	}
	memberCookie := findCookie(rec.Result(), "coffeelog_session")
	if memberCookie == nil {
		t.Fatal("expected session cookie on register")
	}
	if rec := doJSON(t, h, http.MethodPost, "/api/v1/auth/register", map[string]string{
		"invite_code": invCreated.Code, "email": "second@example.com", "display_name": "Second", "password": "strong-member-password",
	}, nil, ""); rec.Code != http.StatusForbidden {
		t.Fatalf("reused invite register = %d, want 403", rec.Code)
	}
	if rec := doJSON(t, h, http.MethodGet, "/api/v1/auth/invites", nil, memberCookie, ""); rec.Code != http.StatusForbidden {
		t.Fatalf("member list invites = %d, want 403", rec.Code)
	}
	if rec := doJSON(t, h, http.MethodPost, "/api/v1/auth/invites", map[string]any{}, memberCookie, ""); rec.Code != http.StatusForbidden {
		t.Fatalf("member create invite = %d, want 403", rec.Code)
	}

	// 10. Logout invalidates session and clears cookie.
	rec = doJSON(t, h, http.MethodPost, "/api/v1/auth/logout", nil, adminCookie, "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("logout = %d, want 204", rec.Code)
	}
	cleared := findCookie(rec.Result(), "coffeelog_session")
	if cleared == nil || cleared.MaxAge != -1 {
		t.Fatalf("expected cleared cookie on logout, got %+v", cleared)
	}
	if rec := doJSON(t, h, http.MethodGet, "/api/v1/auth/me", nil, adminCookie, ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("logged-out /me = %d, want 401", rec.Code)
	}
}

func TestInviteRevocation(t *testing.T) {
	h, admin, member := setupVisitsNotesRouter(t)
	type created struct {
		Invite store.Invite `json:"invite"`
		Code   string       `json:"code"`
	}
	inv := mustJSON[created](t, doJSON(t, h, http.MethodPost, "/api/v1/auth/invites", map[string]any{"max_uses": 2}, admin, ""), http.StatusCreated)
	path := "/api/v1/auth/invites/" + inv.Invite.ID

	revokedAt := func() any {
		t.Helper()
		list := mustJSON[struct {
			Items []map[string]any `json:"items"`
		}](t, doJSON(t, h, http.MethodGet, "/api/v1/auth/invites", nil, admin, ""), http.StatusOK)
		for _, i := range list.Items {
			if i["id"] == inv.Invite.ID {
				at, ok := i["revoked_at"]
				if !ok {
					t.Fatalf("invite has no revoked_at field: %+v", i)
				}
				return at
			}
		}
		t.Fatalf("invite %s not listed", inv.Invite.ID)
		return nil
	}

	wantStatus(t, "member revoke", doJSON(t, h, http.MethodDelete, path, nil, member, ""), http.StatusForbidden)
	if at := revokedAt(); at != nil {
		t.Fatalf("active invite revoked_at = %v, want null", at)
	}
	wantStatus(t, "admin revoke", doJSON(t, h, http.MethodDelete, path, nil, admin, ""), http.StatusNoContent)
	first := revokedAt()
	if first == nil {
		t.Fatal("revoked invite has null revoked_at")
	}
	wantStatus(t, "revoke again", doJSON(t, h, http.MethodDelete, path, nil, admin, ""), http.StatusNoContent)
	if again := revokedAt(); again != first {
		t.Fatalf("second revoke moved revoked_at from %v to %v", first, again)
	}
	wantStatus(t, "register with revoked code", doJSON(t, h, http.MethodPost, "/api/v1/auth/register", map[string]string{
		"invite_code": inv.Code, "email": "late@example.com", "display_name": "Late", "password": "strong-late-password",
	}, nil, ""), http.StatusForbidden)
	wantStatus(t, "revoke unknown", doJSON(t, h, http.MethodDelete, "/api/v1/auth/invites/nope", nil, admin, ""), http.StatusNotFound)
}
