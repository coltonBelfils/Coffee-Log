package httpapi_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"testing"

	"coffeelog/internal/auth"
	"coffeelog/internal/httpapi"
	"coffeelog/internal/service"
	"coffeelog/internal/store"
	"coffeelog/internal/store/sqlite"
	"coffeelog/migrations"
)

func setupReviewTestRouter(t *testing.T) (http.Handler, *http.Cookie, *http.Cookie) {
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

	h := httpapi.NewRouter(httpapi.Dependencies{
		AppName:      "Coffee Log",
		DB:           db,
		Auth:         authSvc,
		Shops:        service.NewShopService(sqlite.NewShopStore(db), nil),
		Reviews:      sqlite.NewReviewStore(db),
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

	invRec := doJSON(t, h, http.MethodPost, "/api/v1/auth/invites", map[string]any{
		"label": "member", "max_uses": 1, "expires_in_hours": 24,
	}, adminCookie, "")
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

func TestShopReviewsHTTPFlow(t *testing.T) {
	h, adminCookie, memberCookie := setupReviewTestRouter(t)

	// Create shop.
	shopRec := doJSON(t, h, http.MethodPost, "/api/v1/shops", map[string]any{
		"name":     "Sey Coffee",
		"city":     "Brooklyn",
		"timezone": "America/New_York",
	}, adminCookie, "")
	if shopRec.Code != http.StatusCreated {
		t.Fatalf("POST /shops = %d (%s)", shopRec.Code, shopRec.Body.String())
	}
	var shop store.Shop
	if err := json.Unmarshal(shopRec.Body.Bytes(), &shop); err != nil {
		t.Fatalf("unmarshal shop: %v", err)
	}

	// Reject out-of-range coarse ratings (0, 4, 5) and unknown visibility.
	for _, tc := range []struct {
		name string
		body map[string]any
	}{
		{"rating 0", map[string]any{"overall_rating": 0}},
		{"rating 4", map[string]any{"coffee_quality": 4}},
		{"rating 5", map[string]any{"overall_rating": 5}},
		{"bad visibility", map[string]any{"visibility": "friends"}},
	} {
		rec := doJSON(t, h, http.MethodPut, "/api/v1/shops/"+shop.ID+"/reviews/me", tc.body, adminCookie, "")
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("%s: PUT /reviews/me = %d (%s), want 422", tc.name, rec.Code, rec.Body.String())
		}
	}

	// Missing shop -> 404.
	if rec := doJSON(t, h, http.MethodPut, "/api/v1/shops/nonexistent/reviews/me", map[string]any{"overall_rating": 3}, adminCookie, ""); rec.Code != http.StatusNotFound {
		t.Fatalf("missing shop PUT = %d, want 404", rec.Code)
	}

	// Admin saves public review with binary false/true, coarse 1..3, and nulls.
	rec := doJSON(t, h, http.MethodPut, "/api/v1/shops/"+shop.ID+"/reviews/me", map[string]any{
		"visibility":     "public",
		"overall_rating": 3,
		"coffee_quality": 3,
		"would_return":   true,
		"worth_a_detour": false,
		"noise_level":    1,
		"body":           "Bright washed lots.",
	}, adminCookie, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("admin PUT review = %d (%s), want 200", rec.Code, rec.Body.String())
	}

	// Member saves private review.
	rec = doJSON(t, h, http.MethodPut, "/api/v1/shops/"+shop.ID+"/reviews/me", map[string]any{
		"visibility":     "private",
		"overall_rating": 1,
		"would_return":   false,
		"body":           "Private member draft.",
	}, memberCookie, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("member PUT review = %d (%s), want 200", rec.Code, rec.Body.String())
	}

	// Admin GET /reviews sees only 1 public review; member sees both.
	rec = doJSON(t, h, http.MethodGet, "/api/v1/shops/"+shop.ID+"/reviews", nil, adminCookie, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("admin GET /reviews = %d (%s)", rec.Code, rec.Body.String())
	}
	var listResp struct {
		Items []store.ShopReview `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("unmarshal list: %v", err)
	}
	if len(listResp.Items) != 1 || listResp.Items[0].Visibility != "public" {
		t.Fatalf("admin visible reviews = %+v, want 1 public", listResp.Items)
	}

	rec = doJSON(t, h, http.MethodGet, "/api/v1/shops/"+shop.ID+"/reviews", nil, memberCookie, "")
	if err := json.Unmarshal(rec.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("unmarshal member list: %v", err)
	}
	if len(listResp.Items) != 2 {
		t.Fatalf("member visible reviews len = %d, want 2", len(listResp.Items))
	}

	// GET /shops/{shopId} returns aggregated public review_summary + caller-scoped my_review.
	detailRec := doJSON(t, h, http.MethodGet, "/api/v1/shops/"+shop.ID, nil, memberCookie, "")
	if detailRec.Code != http.StatusOK {
		t.Fatalf("GET /shops/{id} = %d (%s)", detailRec.Code, detailRec.Body.String())
	}
	var detail struct {
		ReviewSummary store.ShopReviewSummary `json:"review_summary"`
		MyReview      *store.ShopReview       `json:"my_review"`
	}
	if err := json.Unmarshal(detailRec.Body.Bytes(), &detail); err != nil {
		t.Fatalf("unmarshal detail: %v", err)
	}
	if detail.ReviewSummary.ReviewCount != 1 {
		t.Fatalf("summary review_count = %d, want 1", detail.ReviewSummary.ReviewCount)
	}
	if detail.ReviewSummary.OverallRating != (store.CoarseCounts{High: 1}) {
		t.Fatalf("summary overall_rating = %+v, want {High:1}", detail.ReviewSummary.OverallRating)
	}
	if detail.ReviewSummary.WouldReturn != (store.BinaryCounts{Positive: 1}) || detail.ReviewSummary.WorthADetour != (store.BinaryCounts{Negative: 1}) {
		t.Fatalf("summary binary counts = return:%+v detour:%+v", detail.ReviewSummary.WouldReturn, detail.ReviewSummary.WorthADetour)
	}
	if detail.MyReview == nil || detail.MyReview.Visibility != "private" {
		t.Fatalf("member my_review = %+v, want private review", detail.MyReview)
	}

	// Delete admin's public review -> 204, summary drops to 0.
	if rec := doJSON(t, h, http.MethodDelete, "/api/v1/shops/"+shop.ID+"/reviews/me", nil, adminCookie, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE /reviews/me = %d, want 204", rec.Code)
	}
	if rec := doJSON(t, h, http.MethodGet, "/api/v1/shops/"+shop.ID+"/reviews/me", nil, adminCookie, ""); rec.Code != http.StatusNotFound {
		t.Fatalf("GET deleted /reviews/me = %d, want 404", rec.Code)
	}
	detailRec = doJSON(t, h, http.MethodGet, "/api/v1/shops/"+shop.ID, nil, adminCookie, "")
	if err := json.Unmarshal(detailRec.Body.Bytes(), &detail); err != nil {
		t.Fatalf("unmarshal detail after delete: %v", err)
	}
	if detail.ReviewSummary.ReviewCount != 0 || detail.MyReview != nil {
		t.Fatalf("post-delete detail unexpected: count=%d my=%v", detail.ReviewSummary.ReviewCount, detail.MyReview)
	}
}
