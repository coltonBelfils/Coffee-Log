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

func setupMenuAndReviewRouter(t *testing.T) (http.Handler, *http.Cookie, *http.Cookie) {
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
	nowFn := func() time.Time { return time.Date(2026, 2, 1, 14, 0, 0, 0, time.UTC) }

	h := httpapi.NewRouter(httpapi.Dependencies{
		AppName:      "Coffee Log",
		DB:           db,
		Auth:         authSvc,
		Shops:        service.NewShopService(sqlite.NewShopStore(db), nowFn),
		Catalog:      service.NewCatalogService(sqlite.NewCatalogStore(db), nowFn),
		Menu:         sqlite.NewMenuStore(db),
		Reviews:      sqlite.NewReviewStore(db),
		Search:       sqlite.NewSearchStore(db),
		CookieSecure: false,
		Logger:       slog.New(slog.NewTextHandler(io.Discard, nil)),
	})

	rec := doJSON(t, h, http.MethodPost, "/api/v1/auth/bootstrap", map[string]string{
		"email": "admin@example.com", "display_name": "Admin", "password": "strong-admin-password",
	}, nil, "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("bootstrap = %d (%s)", rec.Code, rec.Body.String())
	}
	adminCookie := findCookie(rec.Result(), "coffeelog_session")

	// Invite and register a second member user.
	invRec := doJSON(t, h, http.MethodPost, "/api/v1/auth/invites", map[string]any{"max_uses": 1}, adminCookie, "")
	if invRec.Code != http.StatusCreated {
		t.Fatalf("create invite = %d (%s)", invRec.Code, invRec.Body.String())
	}
	var inv struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(invRec.Body.Bytes(), &inv); err != nil {
		t.Fatalf("unmarshal invite: %v", err)
	}
	regRec := doJSON(t, h, http.MethodPost, "/api/v1/auth/register", map[string]string{
		"invite_code": inv.Code, "email": "member@example.com", "display_name": "Member", "password": "strong-member-password",
	}, nil, "")
	if regRec.Code != http.StatusCreated {
		t.Fatalf("register member = %d (%s)", regRec.Code, regRec.Body.String())
	}
	memberCookie := findCookie(regRec.Result(), "coffeelog_session")
	return h, adminCookie, memberCookie
}

func TestMenuItemsAndReviewsHTTPFlow(t *testing.T) {
	h, adminCookie, memberCookie := setupMenuAndReviewRouter(t)

	// Seed shop.
	shopRec := doJSON(t, h, http.MethodPost, "/api/v1/shops", map[string]any{
		"name": "Monogram", "city": "Calgary", "timezone": "America/Edmonton",
	}, adminCookie, "")
	var shop store.Shop
	_ = json.Unmarshal(shopRec.Body.Bytes(), &shop)

	// Admin creates menu item.
	rec := doJSON(t, h, http.MethodPost, "/api/v1/shops/"+shop.ID+"/menu-items", map[string]any{
		"category":     "espresso",
		"name":         "Warm Spiced Cortado",
		"price_cents":  575,
		"currency":     "usd",
		"availability": "seasonal",
	}, adminCookie, "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST menu item = %d (%s)", rec.Code, rec.Body.String())
	}
	var item store.MenuItem
	_ = json.Unmarshal(rec.Body.Bytes(), &item)
	if item.Currency == nil || *item.Currency != "USD" {
		t.Fatalf("expected USD currency, got %v", item.Currency)
	}

	// Non-creator member cannot delete admin's item (403).
	if delRec := doJSON(t, h, http.MethodDelete, "/api/v1/menu-items/"+item.ID, nil, memberCookie, ""); delRec.Code != http.StatusForbidden {
		t.Fatalf("member DELETE menu item = %d, want 403", delRec.Code)
	}

	// Optimistic concurrency on PATCH.
	rec = doJSON(t, h, http.MethodPatch, "/api/v1/menu-items/"+item.ID, map[string]any{
		"version": 1, "price_cents": 600,
	}, adminCookie, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH menu item = %d (%s)", rec.Code, rec.Body.String())
	}
	if rec = doJSON(t, h, http.MethodPatch, "/api/v1/menu-items/"+item.ID, map[string]any{
		"version": 1, "price_cents": 650,
	}, adminCookie, ""); rec.Code != http.StatusConflict {
		t.Fatalf("stale PATCH menu item = %d, want 409", rec.Code)
	}

	// ADR-0003 rejects out-of-range rating.
	if rec = doJSON(t, h, http.MethodPut, "/api/v1/menu-items/"+item.ID+"/reviews/me", map[string]any{
		"rating": 5,
	}, adminCookie, ""); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("rating=5 PUT menu item review = %d, want 422", rec.Code)
	}

	// Admin posts public review; member posts private review.
	if rec = doJSON(t, h, http.MethodPut, "/api/v1/menu-items/"+item.ID+"/reviews/me", map[string]any{
		"visibility": "public", "rating": 3, "would_order_again": true, "body": "Balanced cardamom note",
	}, adminCookie, ""); rec.Code != http.StatusOK {
		t.Fatalf("admin PUT menu review = %d (%s)", rec.Code, rec.Body.String())
	}
	if rec = doJSON(t, h, http.MethodPut, "/api/v1/menu-items/"+item.ID+"/reviews/me", map[string]any{
		"visibility": "private", "rating": 1, "would_order_again": false, "body": "secretmenuitemnote",
	}, memberCookie, ""); rec.Code != http.StatusOK {
		t.Fatalf("member PUT menu review = %d (%s)", rec.Code, rec.Body.String())
	}

	// Shop menu list returns public-only review_summaries and caller-scoped my_reviews.
	rec = doJSON(t, h, http.MethodGet, "/api/v1/shops/"+shop.ID+"/menu-items", nil, adminCookie, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET shop menu items = %d (%s)", rec.Code, rec.Body.String())
	}
	var listResp struct {
		Items           []store.MenuItem                      `json:"items"`
		ReviewSummaries map[string]store.MenuItemReviewSummary `json:"review_summaries"`
		MyReviews       map[string]store.MenuItemReview       `json:"my_reviews"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("unmarshal menu list: %v", err)
	}
	sum := listResp.ReviewSummaries[item.ID]
	if sum.ReviewCount != 1 || sum.Rating.High != 1 || sum.Rating.Low != 0 || sum.WouldOrderAgain.Negative != 0 {
		t.Fatalf("unexpected review summary (private leaked?): %+v", sum)
	}
	if listResp.MyReviews[item.ID].Rating == nil || *listResp.MyReviews[item.ID].Rating != 3 {
		t.Fatalf("expected caller my_review rating=3, got %+v", listResp.MyReviews[item.ID])
	}

	// Creator deletes menu item cleanly.
	if delRec := doJSON(t, h, http.MethodDelete, "/api/v1/menu-items/"+item.ID, nil, adminCookie, ""); delRec.Code != http.StatusNoContent {
		t.Fatalf("admin DELETE menu item = %d, want 204", delRec.Code)
	}
}
