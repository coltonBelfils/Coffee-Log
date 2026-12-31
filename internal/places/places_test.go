package places

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"coffeelog/internal/store"
)

func floatPtr(v float64) *float64 { return &v }

func TestNominatimProviderSearchDetailAndCache(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if got := r.Header.Get("User-Agent"); got != "CoffeeLogTest/1.0" {
			t.Errorf("User-Agent = %q, want CoffeeLogTest/1.0", got)
		}
		if r.URL.Path == "/search" {
			if r.URL.Query().Get("format") != "jsonv2" {
				t.Errorf("format = %q, want jsonv2", r.URL.Query().Get("format"))
			}
			if r.URL.Query().Get("viewbox") == "" {
				t.Errorf("expected viewbox bias when lat/lng supplied")
			}
			_ = json.NewEncoder(w).Encode([]map[string]any{
				{
					"osm_type":     "node",
					"osm_id":       12345,
					"name":         "Sey Coffee",
					"display_name": "Sey Coffee, Grattan Street, Brooklyn, NY",
					"lat":          "40.7052",
					"lon":          "-73.9324",
				},
			})
			return
		}
		if r.URL.Path == "/lookup" {
			if r.URL.Query().Get("osm_ids") != "N12345" {
				t.Errorf("osm_ids = %q, want N12345", r.URL.Query().Get("osm_ids"))
			}
			_ = json.NewEncoder(w).Encode([]map[string]any{
				{
					"osm_type":     "node",
					"osm_id":       12345,
					"name":         "Sey Coffee",
					"display_name": "Sey Coffee, Brooklyn, NY",
					"lat":          "40.7052",
					"lon":          "-73.9324",
					"address": map[string]string{
						"house_number": "18",
						"road":         "Grattan Street",
						"city":         "Brooklyn",
						"state":        "New York",
						"postcode":     "11206",
						"country_code": "us",
					},
					"extratags": map[string]string{
						"contact:website": "https://www.seycoffee.com",
					},
				},
			})
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	now := time.Date(2026, 1, 5, 12, 0, 0, 0, time.UTC)
	p := NewNominatimProvider(NominatimOptions{
		BaseURL:   srv.URL,
		UserAgent: "CoffeeLogTest/1.0",
		CacheTTL:  time.Minute,
		Now:       func() time.Time { return now },
	})

	ctx := context.Background()
	candidates, err := p.Search(ctx, SearchOptions{Query: "Sey", Lat: floatPtr(40.7), Lng: floatPtr(-73.9)})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(candidates) != 1 || candidates[0].ExternalID != "N12345" || candidates[0].Provider != ProviderNominatim {
		t.Fatalf("unexpected candidates: %+v", candidates)
	}

	// Repeated identical search hits cache.
	if _, err := p.Search(ctx, SearchOptions{Query: "Sey", Lat: floatPtr(40.7), Lng: floatPtr(-73.9)}); err != nil {
		t.Fatalf("cached Search: %v", err)
	}
	if hits.Load() != 1 {
		t.Fatalf("expected 1 HTTP call after cache hit, got %d", hits.Load())
	}

	detail, err := p.GetDetail(ctx, "n12345")
	if err != nil {
		t.Fatalf("GetDetail: %v", err)
	}
	if detail.AddressLine1 == nil || *detail.AddressLine1 != "18 Grattan Street" ||
		detail.City == nil || *detail.City != "Brooklyn" ||
		detail.CountryCode == nil || *detail.CountryCode != "US" ||
		detail.WebsiteURL == nil || *detail.WebsiteURL != "https://www.seycoffee.com" ||
		detail.MapsURL == nil || !strings.Contains(*detail.MapsURL, "/node/12345") ||
		detail.Hours == nil || len(detail.Hours) != 0 {
		t.Fatalf("unexpected detail: %+v", detail)
	}

	if _, err := p.GetDetail(ctx, "bad-id"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("invalid id err = %v, want ErrNotFound", err)
	}
}

func TestGooglePlacesProviderSearchDetailAndHours(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Goog-Api-Key") != "secret-key" {
			t.Errorf("missing/wrong X-Goog-Api-Key: %q", r.Header.Get("X-Goog-Api-Key"))
		}
		if r.Method == http.MethodPost && r.URL.Path == "/v1/places:searchText" {
			if !strings.Contains(r.Header.Get("X-Goog-FieldMask"), "places.id") {
				t.Errorf("unexpected search field mask: %q", r.Header.Get("X-Goog-FieldMask"))
			}
			var req googleSearchRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Fatalf("decode search body: %v", err)
			}
			if req.LocationBias == nil || req.LocationBias.Circle.Center.Latitude != 40.7 {
				t.Errorf("expected locationBias, got %+v", req.LocationBias)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"places": []map[string]any{
					{
						"id":               "ChIJabc123",
						"displayName":      map[string]string{"text": "Abraco"},
						"formattedAddress": "81 E 7th St, New York, NY 10003, USA",
						"location":         map[string]float64{"latitude": 40.727, "longitude": -73.986},
					},
				},
			})
			return
		}
		if r.Method == http.MethodGet && r.URL.Path == "/v1/places/ChIJabc123" {
			if !strings.Contains(r.Header.Get("X-Goog-FieldMask"), "regularOpeningHours") {
				t.Errorf("unexpected detail field mask: %q", r.Header.Get("X-Goog-FieldMask"))
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":          "ChIJabc123",
				"displayName": map[string]string{"text": "Abraco"},
				"addressComponents": []map[string]any{
					{"longText": "81", "shortText": "81", "types": []string{"street_number"}},
					{"longText": "East 7th Street", "shortText": "E 7th St", "types": []string{"route"}},
					{"longText": "New York", "shortText": "New York", "types": []string{"locality"}},
					{"longText": "New York", "shortText": "NY", "types": []string{"administrative_area_level_1"}},
					{"longText": "10003", "shortText": "10003", "types": []string{"postal_code"}},
					{"longText": "United States", "shortText": "US", "types": []string{"country"}},
				},
				"location":      map[string]float64{"latitude": 40.727, "longitude": -73.986},
				"websiteUri":    "https://abraconyc.com",
				"googleMapsUri": "https://maps.google.com/?cid=1",
				"timeZone":      map[string]string{"id": "America/New_York"},
				"regularOpeningHours": map[string]any{
					"periods": []map[string]any{
						// Same-day morning + evening split shift on Monday.
						{"open": map[string]int{"day": 1, "hour": 8, "minute": 0}, "close": map[string]int{"day": 1, "hour": 12, "minute": 0}},
						{"open": map[string]int{"day": 1, "hour": 18, "minute": 0}, "close": map[string]int{"day": 2, "hour": 2, "minute": 0}},
					},
				},
			})
			return
		}
		if r.URL.Path == "/v1/places/missing" {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer srv.Close()

	p := NewGooglePlacesProvider(GooglePlacesOptions{APIKey: "secret-key", BaseURL: srv.URL})
	ctx := context.Background()

	items, err := p.Search(ctx, SearchOptions{Query: "Abraco", Lat: floatPtr(40.7), Lng: floatPtr(-73.9)})
	if err != nil || len(items) != 1 || items[0].ExternalID != "ChIJabc123" {
		t.Fatalf("Search items=%+v err=%v", items, err)
	}

	detail, err := p.GetDetail(ctx, "ChIJabc123")
	if err != nil {
		t.Fatalf("GetDetail: %v", err)
	}
	if detail.AddressLine1 == nil || *detail.AddressLine1 != "81 East 7th Street" ||
		detail.Region == nil || *detail.Region != "NY" ||
		detail.Timezone == nil || *detail.Timezone != "America/New_York" {
		t.Fatalf("unexpected detail: %+v", detail)
	}
	wantHours := []store.ShopHoursInterval{
		{DayOfWeek: 1, OpenMinute: 480, CloseMinute: 720},
		{DayOfWeek: 1, OpenMinute: 1080, CloseMinute: 1560},
	}
	if !reflect.DeepEqual(detail.Hours, wantHours) {
		t.Fatalf("hours = %+v, want %+v", detail.Hours, wantHours)
	}

	// 24/7 entry expands to 7 full days.
	allDay := parseGoogleOpeningHours(&googleOpeningHours{
		Periods: []googleOpeningPeriod{{Open: &googleOpeningPoint{Day: 0, Hour: 0, Minute: 0}}},
	})
	if len(allDay) != 7 || allDay[0].CloseMinute != 1440 || allDay[6].DayOfWeek != 6 {
		t.Fatalf("unexpected 24/7 expansion: %+v", allDay)
	}

	if _, err := p.GetDetail(ctx, "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("404 err = %v, want ErrNotFound", err)
	}
	if _, err := p.GetDetail(ctx, "../evil"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("traversal err = %v, want ErrNotFound", err)
	}
	if _, err := p.GetDetail(ctx, "boom"); !errors.Is(err, ErrUpstream) {
		t.Fatalf("502 err = %v, want ErrUpstream", err)
	}
}

func TestRegistryErrors(t *testing.T) {
	reg := NewRegistry(ProviderNominatim, NewNominatimProvider(NominatimOptions{}))
	if _, err := reg.DefaultProvider(); err != nil {
		t.Fatalf("DefaultProvider: %v", err)
	}
	if _, err := reg.Get(ProviderGooglePlaces); !errors.Is(err, ErrProviderNotConfigured) {
		t.Fatalf("unconfigured google err = %v, want ErrProviderNotConfigured", err)
	}
	if _, err := reg.Get("yelp"); !errors.Is(err, ErrUnknownProvider) {
		t.Fatalf("unknown provider err = %v, want ErrUnknownProvider", err)
	}
}
