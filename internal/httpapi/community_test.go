package httpapi_test

import (
	"net/http"
	"testing"

	"coffeelog/internal/store"
)

func TestReviewsAndVisitsNameTheirAuthor(t *testing.T) {
	h, cookieA, cookieB := setupVisitsNotesRouter(t)
	c := seedCatalog(t, h, cookieA)

	type authored struct {
		AuthorDisplayName string `json:"author_display_name"`
	}
	type page struct {
		Items []authored `json:"items"`
	}
	for _, tc := range []struct {
		name, method, write, list string
		status                    int
		body                      map[string]any
	}{
		{"shop review", http.MethodPut, "/api/v1/shops/" + c.shop.ID + "/reviews/me", "/api/v1/shops/" + c.shop.ID + "/reviews", 200, map[string]any{"overall_rating": 3}},
		{"bean review", http.MethodPut, "/api/v1/beans/" + c.bean.ID + "/reviews/me", "/api/v1/beans/" + c.bean.ID + "/reviews", 200, map[string]any{"overall_rating": 3}},
		{"menu item review", http.MethodPut, "/api/v1/menu-items/" + c.item.ID + "/reviews/me", "/api/v1/menu-items/" + c.item.ID + "/reviews", 200, map[string]any{"rating": 3}},
		{"visit", http.MethodPost, "/api/v1/shops/" + c.shop.ID + "/visits", "/api/v1/shops/" + c.shop.ID + "/visits", 201, map[string]any{"visited_at": "2026-02-01T14:00:00Z"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			saved := mustJSON[authored](t, doJSON(t, h, tc.method, tc.write, tc.body, cookieB, ""), tc.status)
			if saved.AuthorDisplayName != "User B" {
				t.Fatalf("saved author = %q, want User B", saved.AuthorDisplayName)
			}
			got := mustJSON[page](t, doJSON(t, h, http.MethodGet, tc.list, nil, cookieA, ""), http.StatusOK)
			if len(got.Items) != 1 || got.Items[0].AuthorDisplayName != "User B" {
				t.Fatalf("listed = %+v, want one by User B", got.Items)
			}
		})
	}
}

func shopSummary(t *testing.T, h http.Handler, shopID string, cookie *http.Cookie) store.ShopReviewSummary {
	t.Helper()
	return mustJSON[struct {
		ReviewSummary store.ShopReviewSummary `json:"review_summary"`
	}](t, doJSON(t, h, http.MethodGet, "/api/v1/shops/"+shopID, nil, cookie, ""), http.StatusOK).ReviewSummary
}

func TestShopSummaryCoversEveryCoarseDimension(t *testing.T) {
	h, cookieA, cookieB := setupVisitsNotesRouter(t)
	c := seedCatalog(t, h, cookieA)
	path := "/api/v1/shops/" + c.shop.ID + "/reviews/me"
	wantStatus(t, "PUT review A", doJSON(t, h, http.MethodPut, path, map[string]any{
		"overall_rating": 3, "coffee_quality": 2, "atmosphere": 1, "seating_comfort": 2, "workability": 3,
		"service": 1, "value": 2, "food_and_menu": 3,
	}, cookieA, ""), http.StatusOK)
	wantStatus(t, "PUT review B", doJSON(t, h, http.MethodPut, path, map[string]any{
		"visibility": "private", "atmosphere": 3, "service": 3,
	}, cookieB, ""), http.StatusOK)

	low, mid, high := store.CoarseCounts{Low: 1}, store.CoarseCounts{Medium: 1}, store.CoarseCounts{High: 1}
	got := shopSummary(t, h, c.shop.ID, cookieA)
	want := store.ShopReviewSummary{
		ReviewCount: 1, OverallRating: high, CoffeeQuality: mid, Atmosphere: low, SeatingComfort: mid,
		Workability: high, Service: low, Value: mid, FoodAndMenu: high,
		ObservationsByTimeOfDay: got.ObservationsByTimeOfDay,
	}
	if got != want {
		t.Fatalf("summary = %+v\nwant      %+v", got, want)
	}
}

func TestObservationsAreBucketedInTheShopsTimezone(t *testing.T) {
	h, cookieA, cookieB := setupVisitsNotesRouter(t)
	c := seedCatalog(t, h, cookieA) // America/New_York: UTC-5 in February, UTC-4 in July

	for _, v := range []map[string]any{
		{"visited_at": "2026-02-01T14:00:00Z", "noise_level": 1},                          // 09:00 morning
		{"visited_at": "2026-02-01T16:59:00Z", "noise_level": 2, "wifi_reliability": 3},   // 11:59 morning
		{"visited_at": "2026-02-01T17:00:00Z", "noise_level": 3},                          // 12:00 afternoon
		{"visited_at": "2026-07-01T20:59:00Z", "seating_availability": 1},                 // 16:59 EDT afternoon
		{"visited_at": "2026-07-01T21:00:00Z", "seating_availability": 2},                 // 17:00 EDT evening
		{"visited_at": "2026-02-02T04:00:00Z", "noise_level": 3},                          // 23:00 evening
		{"visited_at": "2026-02-02T06:00:00Z", "noise_level": 3},                          // 01:00, late night counts as evening
		{"visited_at": "2026-02-01T14:00:00Z"},                                            // nothing observed
		{"visited_at": "2026-02-01T14:00:00Z", "noise_level": 3, "visibility": "private"}, // never aggregated
	} {
		wantStatus(t, "POST visit", doJSON(t, h, http.MethodPost, "/api/v1/shops/"+c.shop.ID+"/visits", v, cookieB, ""), http.StatusCreated)
	}

	got := shopSummary(t, h, c.shop.ID, cookieA).ObservationsByTimeOfDay
	if got == nil {
		t.Fatal("observations_by_time_of_day missing")
	}
	want := store.ObservationsByTimeOfDay{
		Morning:   store.ObservationSummary{VisitCount: 2, NoiseLevel: store.CoarseCounts{Low: 1, Medium: 1}, WifiReliability: store.CoarseCounts{High: 1}},
		Afternoon: store.ObservationSummary{VisitCount: 2, NoiseLevel: store.CoarseCounts{High: 1}, SeatingAvailability: store.CoarseCounts{Low: 1}},
		Evening:   store.ObservationSummary{VisitCount: 3, NoiseLevel: store.CoarseCounts{High: 2}, SeatingAvailability: store.CoarseCounts{Medium: 1}},
	}
	if *got != want {
		t.Fatalf("observations = %+v\nwant           %+v", *got, want)
	}
}
