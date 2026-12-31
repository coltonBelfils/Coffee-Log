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

func setupCatalogTestRouter(t *testing.T) (http.Handler, *http.Cookie) {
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
	fixedNow := time.Date(2026, 2, 1, 14, 0, 0, 0, time.UTC)
	nowFn := func() time.Time { return fixedNow }

	h := httpapi.NewRouter(httpapi.Dependencies{
		AppName:      "Coffee Log",
		DB:           db,
		Auth:         authSvc,
		Shops:        service.NewShopService(sqlite.NewShopStore(db), nowFn),
		Catalog:      service.NewCatalogService(sqlite.NewCatalogStore(db), nowFn),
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
	return h, findCookie(rec.Result(), "coffeelog_session")
}

func TestCatalogHTTPFlow(t *testing.T) {
	h, cookie := setupCatalogTestRouter(t)

	// Create roaster.
	rec := doJSON(t, h, http.MethodPost, "/api/v1/roasters", map[string]any{
		"name":         "Heart Roasters",
		"city":         "Portland",
		"region":       "OR",
		"country_code": "us",
	}, cookie, "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /roasters = %d (%s)", rec.Code, rec.Body.String())
	}
	var roaster store.Roaster
	if err := json.Unmarshal(rec.Body.Bytes(), &roaster); err != nil {
		t.Fatalf("unmarshal roaster: %v", err)
	}
	if roaster.CountryCode == nil || *roaster.CountryCode != "US" {
		t.Fatalf("expected uppercased country_code US, got %v", roaster.CountryCode)
	}

	// Patch roaster + conflict on stale version.
	rec = doJSON(t, h, http.MethodPatch, "/api/v1/roasters/"+roaster.ID, map[string]any{
		"version":     1,
		"description": "Clean washed coffees.",
	}, cookie, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH /roasters = %d (%s)", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, h, http.MethodPatch, "/api/v1/roasters/"+roaster.ID, map[string]any{
		"version": 1,
		"city":    "Seattle",
	}, cookie, "")
	if rec.Code != http.StatusConflict {
		t.Fatalf("stale PATCH /roasters = %d, want 409", rec.Code)
	}

	// Create bean with invalid roaster_id -> 422.
	rec = doJSON(t, h, http.MethodPost, "/api/v1/beans", map[string]any{
		"roaster_id": "missing",
		"name":       "Orphan Bean",
	}, cookie, "")
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid roaster_id POST /beans = %d, want 422", rec.Code)
	}

	// Create bean.
	rec = doJSON(t, h, http.MethodPost, "/api/v1/beans", map[string]any{
		"roaster_id":            roaster.ID,
		"name":                  "Ethiopia Worka",
		"roast_level":           "light",
		"roast_style":           "filter",
		"processing_method":     "washed",
		"roaster_tasting_notes": []string{"Bergamot", "Black Tea"},
		"origins": []map[string]any{
			{"country": "Ethiopia", "region": "Yirgacheffe", "percentage": 100},
		},
		"status": "in_stock",
	}, cookie, "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /beans = %d (%s)", rec.Code, rec.Body.String())
	}
	var bean store.Bean
	if err := json.Unmarshal(rec.Body.Bytes(), &bean); err != nil {
		t.Fatalf("unmarshal bean: %v", err)
	}

	// Filter beans by origin_country and tasting_note.
	rec = doJSON(t, h, http.MethodGet, "/api/v1/beans?origin_country=ethiopia&tasting_note=bergamot", nil, cookie, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /beans = %d (%s)", rec.Code, rec.Body.String())
	}
	var list struct {
		Items []store.Bean `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatalf("unmarshal beans list: %v", err)
	}
	if len(list.Items) != 1 || list.Items[0].ID != bean.ID {
		t.Fatalf("filtered beans = %+v, want 1 item %s", list.Items, bean.ID)
	}

	// Unified FTS5 search finds roaster and bean.
	rec = doJSON(t, h, http.MethodGet, "/api/v1/search?q=bergamot", nil, cookie, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /search = %d (%s)", rec.Code, rec.Body.String())
	}
	var searchResp struct {
		Hits []store.SearchHit `json:"hits"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &searchResp); err != nil {
		t.Fatalf("unmarshal search: %v", err)
	}
	if len(searchResp.Hits) == 0 || searchResp.Hits[0].EntityType != store.SearchEntityBean {
		t.Fatalf("expected bean search hit, got %+v", searchResp.Hits)
	}

	// Create shop linked to roaster and verify shop detail includes roaster.
	rec = doJSON(t, h, http.MethodPost, "/api/v1/shops", map[string]any{
		"name":       "Heart Eastside",
		"roaster_id": roaster.ID,
		"city":       "Portland",
		"timezone":   "America/Los_Angeles",
	}, cookie, "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /shops = %d (%s)", rec.Code, rec.Body.String())
	}
	var shop store.Shop
	if err := json.Unmarshal(rec.Body.Bytes(), &shop); err != nil {
		t.Fatalf("unmarshal shop: %v", err)
	}
	rec = doJSON(t, h, http.MethodGet, "/api/v1/shops/"+shop.ID, nil, cookie, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /shops/{id} = %d (%s)", rec.Code, rec.Body.String())
	}
	var shopDetail struct {
		Roaster *store.Roaster `json:"roaster"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &shopDetail); err != nil {
		t.Fatalf("unmarshal shop detail: %v", err)
	}
	if shopDetail.Roaster == nil || shopDetail.Roaster.ID != roaster.ID {
		t.Fatalf("expected linked roaster in shop detail, got %+v", shopDetail.Roaster)
	}

	// Link, list, update, remove shop bean.
	rec = doJSON(t, h, http.MethodPost, "/api/v1/shops/"+shop.ID+"/beans", map[string]any{
		"bean_id":         bean.ID,
		"availability":    "retail_bag",
		"bag_size_grams":  250,
		"bag_price_cents": 2200,
		"currency":        "usd",
	}, cookie, "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /shops/{id}/beans = %d (%s)", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, h, http.MethodPut, "/api/v1/shops/"+shop.ID+"/beans/"+bean.ID, map[string]any{
		"availability":    "both",
		"bag_size_grams":  250,
		"bag_price_cents": 2400,
		"currency":        "USD",
	}, cookie, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT /shops/{id}/beans/{beanId} = %d (%s)", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, h, http.MethodGet, "/api/v1/shops/"+shop.ID+"/beans", nil, cookie, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /shops/{id}/beans = %d (%s)", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, h, http.MethodGet, "/api/v1/beans/"+bean.ID, nil, cookie, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /beans/{id} = %d (%s)", rec.Code, rec.Body.String())
	}
	var beanDetail struct {
		Bean  store.Bean       `json:"bean"`
		Shops []store.ShopBean `json:"shops"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &beanDetail); err != nil {
		t.Fatalf("unmarshal bean detail: %v", err)
	}
	if len(beanDetail.Shops) != 1 || beanDetail.Shops[0].Availability != "both" {
		t.Fatalf("unexpected beanDetail.Shops = %+v", beanDetail.Shops)
	}
	rec = doJSON(t, h, http.MethodDelete, "/api/v1/shops/"+shop.ID+"/beans/"+bean.ID, nil, cookie, "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE /shops/{id}/beans/{beanId} = %d, want 204", rec.Code)
	}
}
