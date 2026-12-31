package httpapi_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"coffeelog/internal/store"
)

func TestBeanReviewsPrivacyFTSAndSummary(t *testing.T) {
	h, adminCookie, memberCookie := setupMenuAndReviewRouter(t)

	// Seed shop, roaster, bean.
	shopRec := doJSON(t, h, http.MethodPost, "/api/v1/shops", map[string]any{
		"name": "La Cabra NYC", "city": "New York", "timezone": "America/New_York",
	}, adminCookie, "")
	var shop store.Shop
	_ = json.Unmarshal(shopRec.Body.Bytes(), &shop)

	rRec := doJSON(t, h, http.MethodPost, "/api/v1/roasters", map[string]any{
		"name": "La Cabra",
	}, adminCookie, "")
	var roaster store.Roaster
	_ = json.Unmarshal(rRec.Body.Bytes(), &roaster)

	bRec := doJSON(t, h, http.MethodPost, "/api/v1/beans", map[string]any{
		"roaster_id": roaster.ID, "name": "Potrerillos", "status": "in_stock",
	}, adminCookie, "")
	var bean store.Bean
	_ = json.Unmarshal(bRec.Body.Bytes(), &bean)

	// Reject out-of-range sensory rating (ADR-0003).
	if rec := doJSON(t, h, http.MethodPut, "/api/v1/beans/"+bean.ID+"/reviews/me", map[string]any{
		"sensory_acidity": 4,
	}, adminCookie, ""); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("sensory_acidity=4 = %d, want 422", rec.Code)
	}
	// Reject invalid roast_date and unknown purchased_at_shop_id.
	if rec := doJSON(t, h, http.MethodPut, "/api/v1/beans/"+bean.ID+"/reviews/me", map[string]any{
		"roast_date": "02/01/2026",
	}, adminCookie, ""); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("bad roast_date = %d, want 422", rec.Code)
	}
	if rec := doJSON(t, h, http.MethodPut, "/api/v1/beans/"+bean.ID+"/reviews/me", map[string]any{
		"purchased_at_shop_id": "missing-shop",
	}, adminCookie, ""); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("missing purchased_at_shop_id = %d, want 422", rec.Code)
	}

	// Admin saves public bean review with brew recipe and unique searchable token.
	if rec := doJSON(t, h, http.MethodPut, "/api/v1/beans/"+bean.ID+"/reviews/me", map[string]any{
		"visibility":             "public",
		"overall_rating":         3,
		"would_buy_again":        true,
		"sensory_acidity":        3,
		"sensory_sweetness":      2,
		"personal_tasting_notes": []string{"Nectarine", "nectarine", "Raw Honey"},
		"brew_method":            "V60",
		"recipe_notes":           "15g / 250g @ 94C, 2m50s",
		"purchased_at_shop_id":   shop.ID,
		"roast_date":             "2026-01-20",
		"body":                   "uniquetopsecretpubtoken vibrant cup",
	}, adminCookie, ""); rec.Code != http.StatusOK {
		t.Fatalf("admin PUT bean review = %d (%s)", rec.Code, rec.Body.String())
	}

	// Member saves private bean review with secret token.
	if rec := doJSON(t, h, http.MethodPut, "/api/v1/beans/"+bean.ID+"/reviews/me", map[string]any{
		"visibility":      "private",
		"overall_rating":  1,
		"would_buy_again": false,
		"body":            "neverleakprivbeanword",
	}, memberCookie, ""); rec.Code != http.StatusOK {
		t.Fatalf("member PUT bean review = %d (%s)", rec.Code, rec.Body.String())
	}

	// Search finds public review token, never private review token.
	if rec := doJSON(t, h, http.MethodGet, "/api/v1/search?q=uniquetopsecretpubtoken", nil, memberCookie, ""); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), bean.ID) {
		t.Fatalf("expected public bean review in search: code=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec := doJSON(t, h, http.MethodGet, "/api/v1/search?q=neverleakprivbeanword", nil, adminCookie, ""); rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), bean.ID) {
		t.Fatalf("private bean review leaked in search: code=%d body=%s", rec.Code, rec.Body.String())
	}

	// Bean detail returns public-only review_summary and caller my_review.
	detRec := doJSON(t, h, http.MethodGet, "/api/v1/beans/"+bean.ID, nil, adminCookie, "")
	if detRec.Code != http.StatusOK {
		t.Fatalf("GET bean detail = %d (%s)", detRec.Code, detRec.Body.String())
	}
	var detail struct {
		ReviewSummary store.BeanReviewSummary `json:"review_summary"`
		MyReview      *store.BeanReview       `json:"my_review"`
	}
	_ = json.Unmarshal(detRec.Body.Bytes(), &detail)
	if detail.ReviewSummary.ReviewCount != 1 || detail.ReviewSummary.OverallRating.Low != 0 || detail.ReviewSummary.SensoryAcidity.High != 1 {
		t.Fatalf("unexpected bean review_summary: %+v", detail.ReviewSummary)
	}
	if detail.MyReview == nil || len(detail.MyReview.PersonalTastingNotes) != 2 {
		t.Fatalf("expected deduped 2 personal_tasting_notes on my_review, got %+v", detail.MyReview)
	}

	// Flipping admin's review from public -> private removes it from reviews_fts and summary.
	if rec := doJSON(t, h, http.MethodPut, "/api/v1/beans/"+bean.ID+"/reviews/me", map[string]any{
		"visibility":     "private",
		"overall_rating": 3,
		"body":           "uniquetopsecretpubtoken vibrant cup",
	}, adminCookie, ""); rec.Code != http.StatusOK {
		t.Fatalf("admin flip to private = %d (%s)", rec.Code, rec.Body.String())
	}
	if rec := doJSON(t, h, http.MethodGet, "/api/v1/search?q=uniquetopsecretpubtoken", nil, memberCookie, ""); rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), bean.ID) {
		t.Fatalf("flipped-private bean review still in FTS search: code=%d body=%s", rec.Code, rec.Body.String())
	}

	// Delete works cleanly.
	if rec := doJSON(t, h, http.MethodDelete, "/api/v1/beans/"+bean.ID+"/reviews/me", nil, adminCookie, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE bean review = %d, want 204", rec.Code)
	}
}
