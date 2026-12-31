package httpapi_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"testing"
	"time"

	"coffeelog/internal/auth"
	"coffeelog/internal/httpapi"
	"coffeelog/internal/service"
	"coffeelog/internal/store"
	"coffeelog/internal/store/sqlite"
	"coffeelog/migrations"
)

func setupShopTestRouter(t *testing.T) (http.Handler, *http.Cookie) {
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
	// Fixed Monday 2026-01-05 14:00 UTC -> 09:00 EST (America/New_York).
	fixedNow := time.Date(2026, 1, 5, 14, 0, 0, 0, time.UTC)
	shopSvc := service.NewShopService(sqlite.NewShopStore(db), func() time.Time { return fixedNow })

	h := httpapi.NewRouter(httpapi.Dependencies{
		AppName:      "Coffee Log",
		DB:           db,
		Auth:         authSvc,
		Shops:        shopSvc,
		Revisions:    sqlite.NewRevisionStore(db),
		CookieSecure: false,
		Logger:       slog.New(slog.NewTextHandler(io.Discard, nil)),
	})

	rec := doJSON(t, h, http.MethodPost, "/api/v1/auth/bootstrap", map[string]string{
		"email": "admin@example.com", "display_name": "Admin", "password": "strong-admin-password",
	}, nil, "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("bootstrap = %d (%s)", rec.Code, rec.Body.String())
	}
	return h, findCookie(rec.Result(), "coffeelog_session")
}

func TestShopsHTTPFlow(t *testing.T) {
	h, cookie := setupShopTestRouter(t)

	// Unauthenticated list rejected.
	if rec := doJSON(t, h, http.MethodGet, "/api/v1/shops", nil, nil, ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauth GET /shops = %d, want 401", rec.Code)
	}

	// Create shop (Layer 1 canonical facts, no vibe tags).
	rec := doJSON(t, h, http.MethodPost, "/api/v1/shops", map[string]any{
		"name":         "Abraco",
		"neighborhood": "East Village",
		"city":         "New York",
		"timezone":     "America/New_York",
		"stay_format":  "quick_stop",
		"website_url":  "https://abraconyc.com",
		"facts": map[string]any{
			"has_wifi":            false,
			"has_outdoor_seating": true,
		},
	}, cookie, "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /shops = %d (%s), want 201", rec.Code, rec.Body.String())
	}
	var created store.Shop
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("unmarshal shop: %v", err)
	}
	if created.Version != 1 || created.OpenNow != nil {
		t.Fatalf("unexpected created shop: v=%d open_now=%v", created.Version, created.OpenNow)
	}

	// Set hours covering Monday 08:00-18:00 EST -> open_now should be true at 09:00 EST.
	rec = doJSON(t, h, http.MethodPut, "/api/v1/shops/"+created.ID+"/hours", map[string]any{
		"version": 1,
		"intervals": []map[string]any{
			{"day_of_week": 1, "open_minute": 480, "close_minute": 1080},
		},
		"special_hours_note": "Cash only on pastries",
	}, cookie, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT /hours = %d (%s), want 200", rec.Code, rec.Body.String())
	}
	var hrs struct {
		OpenNow *bool `json:"open_now"`
		Version int   `json:"version"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &hrs)
	if hrs.OpenNow == nil || !*hrs.OpenNow || hrs.Version != 2 {
		t.Fatalf("unexpected hours response: %+v", hrs)
	}

	// Filter open_now=true + stay_format + FTS5 q.
	rec = doJSON(t, h, http.MethodGet, "/api/v1/shops?open_now=true&stay_format=quick_stop&q=village", nil, cookie, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /shops filtered = %d (%s)", rec.Code, rec.Body.String())
	}
	var listResp struct {
		Items []store.Shop `json:"items"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &listResp)
	if len(listResp.Items) != 1 || listResp.Items[0].ID != created.ID {
		t.Fatalf("expected Abraco in filtered list, got %+v", listResp.Items)
	}

	// open_now=false excludes Abraco.
	rec = doJSON(t, h, http.MethodGet, "/api/v1/shops?open_now=false", nil, cookie, "")
	_ = json.Unmarshal(rec.Body.Bytes(), &listResp)
	if len(listResp.Items) != 0 {
		t.Fatalf("expected 0 closed shops, got %d", len(listResp.Items))
	}

	// Stale PATCH returns 409 Conflict.
	if rec := doJSON(t, h, http.MethodPatch, "/api/v1/shops/"+created.ID, map[string]any{
		"version": 1, "website_url": nil,
	}, cookie, ""); rec.Code != http.StatusConflict {
		t.Fatalf("stale PATCH = %d, want 409", rec.Code)
	}

	// Valid PATCH explicitly clears nullable website_url to null.
	rec = doJSON(t, h, http.MethodPatch, "/api/v1/shops/"+created.ID, map[string]any{
		"version": 2, "website_url": nil, "change_summary": "Cleared broken website URL",
	}, cookie, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH /shops = %d (%s)", rec.Code, rec.Body.String())
	}
	var patched store.Shop
	_ = json.Unmarshal(rec.Body.Bytes(), &patched)
	if patched.Version != 3 || patched.WebsiteURL != nil {
		t.Fatalf("expected v3 and cleared website_url, got v=%d url=%v", patched.Version, patched.WebsiteURL)
	}

	// Detail endpoint returns separated shop facts + empty review summary + null my_review/my_note.
	rec = doJSON(t, h, http.MethodGet, "/api/v1/shops/"+created.ID, nil, cookie, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /shops/{id} = %d (%s)", rec.Code, rec.Body.String())
	}

	// Revisions endpoint lists versions 3, 2, 1.
	rec = doJSON(t, h, http.MethodGet, "/api/v1/shops/"+created.ID+"/revisions", nil, cookie, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /revisions = %d (%s)", rec.Code, rec.Body.String())
	}
	var revResp struct {
		Items []store.EntityRevision `json:"items"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &revResp)
	if len(revResp.Items) != 3 || revResp.Items[0].Version != 3 {
		t.Fatalf("unexpected revisions: %d items, first version %v", len(revResp.Items), revResp.Items)
	}
}
