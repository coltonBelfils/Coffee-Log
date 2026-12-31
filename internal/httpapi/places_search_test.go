package httpapi_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"coffeelog/internal/auth"
	"coffeelog/internal/httpapi"
	"coffeelog/internal/places"
	"coffeelog/internal/service"
	"coffeelog/internal/store"
	"coffeelog/internal/store/sqlite"
	"coffeelog/migrations"
)

func setupPlacesSearchRouter(t *testing.T, nominatimURL string) (http.Handler, *http.Cookie) {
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

	reg := places.NewRegistry(
		places.ProviderNominatim,
		places.NewNominatimProvider(places.NominatimOptions{
			BaseURL:   nominatimURL,
			UserAgent: "CoffeeLogTest/1.0",
		}),
	)

	h := httpapi.NewRouter(httpapi.Dependencies{
		AppName:      "Coffee Log",
		DB:           db,
		Auth:         authSvc,
		Shops:        service.NewShopService(sqlite.NewShopStore(db), nil),
		Search:       sqlite.NewSearchStore(db),
		Places:       reg,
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

func TestPlacesAndSearchHTTPFlow(t *testing.T) {
	nomSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/search":
			if r.URL.Query().Get("q") == "failupstream" {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			_ = json.NewEncoder(w).Encode([]map[string]any{
				{
					"osm_type":     "node",
					"osm_id":       42,
					"name":         "Heart Roasters",
					"display_name": "Heart Roasters, Portland, OR",
					"lat":          "45.522",
					"lon":          "-122.658",
				},
			})
		case "/lookup":
			if r.URL.Query().Get("osm_ids") == "N999" {
				_ = json.NewEncoder(w).Encode([]map[string]any{})
				return
			}
			_ = json.NewEncoder(w).Encode([]map[string]any{
				{
					"osm_type":     "node",
					"osm_id":       42,
					"name":         "Heart Roasters",
					"display_name": "Heart Roasters, Portland, OR",
					"lat":          "45.522",
					"lon":          "-122.658",
					"address": map[string]string{
						"house_number": "2211",
						"road":         "E Burnside St",
						"city":         "Portland",
						"state":        "Oregon",
						"postcode":     "97214",
						"country_code": "us",
					},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer nomSrv.Close()

	h, cookie := setupPlacesSearchRouter(t, nomSrv.URL)

	// Auth required.
	if rec := doJSON(t, h, http.MethodGet, "/api/v1/search?q=heart", nil, nil, ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauth /search = %d, want 401", rec.Code)
	}
	if rec := doJSON(t, h, http.MethodGet, "/api/v1/places/search?q=heart", nil, nil, ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauth /places/search = %d, want 401", rec.Code)
	}

	// Create shop and search via /api/v1/search.
	if rec := doJSON(t, h, http.MethodPost, "/api/v1/shops", map[string]any{
		"name": "Heart Roasters", "city": "Portland", "timezone": "America/Los_Angeles",
	}, cookie, ""); rec.Code != http.StatusCreated {
		t.Fatalf("POST /shops = %d (%s)", rec.Code, rec.Body.String())
	}
	searchRec := doJSON(t, h, http.MethodGet, "/api/v1/search?q=heart&limit=5", nil, cookie, "")
	if searchRec.Code != http.StatusOK {
		t.Fatalf("GET /search = %d (%s)", searchRec.Code, searchRec.Body.String())
	}
	var searchResp struct {
		Hits []store.SearchHit `json:"hits"`
	}
	if err := json.Unmarshal(searchRec.Body.Bytes(), &searchResp); err != nil {
		t.Fatalf("unmarshal search: %v", err)
	}
	if len(searchResp.Hits) != 1 || searchResp.Hits[0].EntityType != "shop" {
		t.Fatalf("unexpected search hits: %+v", searchResp.Hits)
	}

	// Search validation errors.
	for _, url := range []string{
		"/api/v1/search?q=",
		"/api/v1/search?q=heart&limit=99",
		"/api/v1/places/search?q=a",
		"/api/v1/places/search?q=heart&provider=unknown",
		"/api/v1/places/search?q=heart&lat=45.5",
		"/api/v1/places/search?q=heart&lat=999&lng=-122",
	} {
		if rec := doJSON(t, h, http.MethodGet, url, nil, cookie, ""); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("GET %s = %d (%s), want 422", url, rec.Code, rec.Body.String())
		}
	}

	// Unconfigured google_places returns 503.
	if rec := doJSON(t, h, http.MethodGet, "/api/v1/places/search?q=heart&provider=google_places", nil, cookie, ""); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("google_places unconfigured = %d, want 503", rec.Code)
	}

	// Default Nominatim search returns candidate.
	placesRec := doJSON(t, h, http.MethodGet, "/api/v1/places/search?q=heart&lat=45.5&lng=-122.6", nil, cookie, "")
	if placesRec.Code != http.StatusOK {
		t.Fatalf("GET /places/search = %d (%s)", placesRec.Code, placesRec.Body.String())
	}
	var placesResp struct {
		Items []places.PlaceCandidate `json:"items"`
	}
	if err := json.Unmarshal(placesRec.Body.Bytes(), &placesResp); err != nil {
		t.Fatalf("unmarshal places: %v", err)
	}
	if len(placesResp.Items) != 1 || placesResp.Items[0].ExternalID != "N42" {
		t.Fatalf("unexpected candidates: %+v", placesResp.Items)
	}

	// Upstream error -> 502.
	if rec := doJSON(t, h, http.MethodGet, "/api/v1/places/search?q=failupstream", nil, cookie, ""); rec.Code != http.StatusBadGateway {
		t.Fatalf("upstream fail = %d, want 502", rec.Code)
	}

	// Detail 200 and 404.
	detailRec := doJSON(t, h, http.MethodGet, "/api/v1/places/nominatim/N42", nil, cookie, "")
	if detailRec.Code != http.StatusOK {
		t.Fatalf("GET place detail = %d (%s)", detailRec.Code, detailRec.Body.String())
	}
	if rec := doJSON(t, h, http.MethodGet, "/api/v1/places/nominatim/N999", nil, cookie, ""); rec.Code != http.StatusNotFound {
		t.Fatalf("GET missing place = %d, want 404", rec.Code)
	}
}
