package httpapi_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"coffeelog/internal/auth"
	"coffeelog/internal/httpapi"
	"coffeelog/internal/service"
	"coffeelog/internal/store"
	"coffeelog/internal/store/sqlite"
	"coffeelog/migrations"
)

func setupVisitsNotesRouter(t *testing.T) (http.Handler, *http.Cookie, *http.Cookie) {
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
	nowFn := func() time.Time { return time.Date(2026, 2, 10, 15, 0, 0, 0, time.UTC) }

	h := httpapi.NewRouter(httpapi.Dependencies{
		AppName:      "Coffee Log",
		DB:           db,
		Auth:         authSvc,
		Shops:        service.NewShopService(sqlite.NewShopStore(db), nowFn),
		Catalog:      service.NewCatalogService(sqlite.NewCatalogStore(db), nowFn),
		Menu:         sqlite.NewMenuStore(db),
		Reviews:      sqlite.NewReviewStore(db),
		Visits:       sqlite.NewVisitStore(db),
		Notes:        sqlite.NewNoteStore(db),
		Lists:        sqlite.NewListStore(db),
		Revisions:    sqlite.NewRevisionStore(db),
		Search:       sqlite.NewSearchStore(db),
		CookieSecure: false,
		Logger:       slog.New(slog.NewTextHandler(io.Discard, nil)),
	})

	rec := doJSON(t, h, http.MethodPost, "/api/v1/auth/bootstrap", map[string]string{
		"email": "usera@example.com", "display_name": "User A", "password": "strong-usera-password",
	}, nil, "")
	userACookie := findCookie(rec.Result(), "coffeelog_session")

	invRec := doJSON(t, h, http.MethodPost, "/api/v1/auth/invites", map[string]any{"max_uses": 1}, userACookie, "")
	var inv struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(invRec.Body.Bytes(), &inv)

	regRec := doJSON(t, h, http.MethodPost, "/api/v1/auth/register", map[string]string{
		"invite_code": inv.Code, "email": "userb@example.com", "display_name": "User B", "password": "strong-userb-password",
	}, nil, "")
	userBCookie := findCookie(regRec.Result(), "coffeelog_session")
	return h, userACookie, userBCookie
}

func TestVisitsAndPrivateNotesStrictPrivacy(t *testing.T) {
	h, cookieA, cookieB := setupVisitsNotesRouter(t)

	// Seed shop, roaster, bean, and menu item.
	var shop store.Shop
	_ = json.Unmarshal(doJSON(t, h, http.MethodPost, "/api/v1/shops", map[string]any{
		"name": "Devocion", "city": "Brooklyn", "timezone": "America/New_York",
	}, cookieA, "").Body.Bytes(), &shop)

	var roaster store.Roaster
	_ = json.Unmarshal(doJSON(t, h, http.MethodPost, "/api/v1/roasters", map[string]any{
		"name": "Devocion Roasters",
	}, cookieA, "").Body.Bytes(), &roaster)

	var bean store.Bean
	_ = json.Unmarshal(doJSON(t, h, http.MethodPost, "/api/v1/beans", map[string]any{
		"roaster_id": roaster.ID, "name": "Toro", "status": "in_stock",
	}, cookieA, "").Body.Bytes(), &bean)

	var menuItem store.MenuItem
	_ = json.Unmarshal(doJSON(t, h, http.MethodPost, "/api/v1/shops/"+shop.ID+"/menu-items", map[string]any{
		"category": "pour_over", "name": "Finca El Para",
	}, cookieA, "").Body.Bytes(), &menuItem)

	// Invalid note targetType rejected.
	if rec := doJSON(t, h, http.MethodPut, "/api/v1/notes/visit/123", map[string]any{"body": "nope"}, cookieA, ""); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid targetType = %d, want 422", rec.Code)
	}

	// User A stores strictly private notes across all 4 target types.
	targets := []struct {
		targetType string
		targetID   string
		detailURL  string
		secret     string
	}{
		{"shop", shop.ID, "/api/v1/shops/" + shop.ID, "secretshopnotealpha"},
		{"roaster", roaster.ID, "/api/v1/roasters/" + roaster.ID, "secretroasternotebeta"},
		{"bean", bean.ID, "/api/v1/beans/" + bean.ID, "secretbeannotegamma"},
		{"menu_item", menuItem.ID, "/api/v1/menu-items/" + menuItem.ID, "secretmenuitemnotedelta"},
	}

	for _, tgt := range targets {
		rec := doJSON(t, h, http.MethodPut, "/api/v1/notes/"+tgt.targetType+"/"+tgt.targetID, map[string]any{
			"body": tgt.secret,
		}, cookieA, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("User A PUT note %s = %d (%s)", tgt.targetType, rec.Code, rec.Body.String())
		}
		// Never contains a visibility field.
		if strings.Contains(rec.Body.String(), "visibility") {
			t.Fatalf("note response must not expose visibility: %s", rec.Body.String())
		}

		// User A sees my_note on detail endpoint.
		detA := doJSON(t, h, http.MethodGet, tgt.detailURL, nil, cookieA, "")
		if !strings.Contains(detA.Body.String(), tgt.secret) {
			t.Fatalf("User A detail %s missing own note: %s", tgt.detailURL, detA.Body.String())
		}

		// User B NEVER sees User A's note on /notes/*, detail endpoint, or /search.
		if recB := doJSON(t, h, http.MethodGet, "/api/v1/notes/"+tgt.targetType+"/"+tgt.targetID, nil, cookieB, ""); recB.Code != http.StatusNotFound {
			t.Fatalf("User B GET User A note %s = %d, want 404", tgt.targetType, recB.Code)
		}
		detB := doJSON(t, h, http.MethodGet, tgt.detailURL, nil, cookieB, "")
		if strings.Contains(detB.Body.String(), tgt.secret) {
			t.Fatalf("User B detail %s leaked User A note: %s", tgt.detailURL, detB.Body.String())
		}
		searchB := doJSON(t, h, http.MethodGet, "/api/v1/search?q="+tgt.secret, nil, cookieB, "")
		if strings.Contains(searchB.Body.String(), tgt.targetID) {
			t.Fatalf("search leaked private note %s: %s", tgt.targetType, searchB.Body.String())
		}
		// User B deleting does not affect User A's note.
		if delB := doJSON(t, h, http.MethodDelete, "/api/v1/notes/"+tgt.targetType+"/"+tgt.targetID, nil, cookieB, ""); delB.Code != http.StatusNotFound {
			t.Fatalf("User B DELETE User A note %s = %d, want 404", tgt.targetType, delB.Code)
		}
	}

	// Optimistic concurrency on User A's shop note.
	if rec := doJSON(t, h, http.MethodPut, "/api/v1/notes/shop/"+shop.ID, map[string]any{
		"body": "stale overwrite", "version": 99,
	}, cookieA, ""); rec.Code != http.StatusConflict {
		t.Fatalf("stale note PUT = %d, want 409", rec.Code)
	}
	if rec := doJSON(t, h, http.MethodPut, "/api/v1/notes/shop/"+shop.ID, map[string]any{
		"body": "updated note", "version": 1,
	}, cookieA, ""); rec.Code != http.StatusOK {
		t.Fatalf("valid versioned note PUT = %d (%s)", rec.Code, rec.Body.String())
	}

	// User B creates own note on shop without affecting User A's note.
	if rec := doJSON(t, h, http.MethodPut, "/api/v1/notes/shop/"+shop.ID, map[string]any{
		"body": "User B personal note",
	}, cookieB, ""); rec.Code != http.StatusOK {
		t.Fatalf("User B PUT own note = %d (%s)", rec.Code, rec.Body.String())
	}
	noteA := doJSON(t, h, http.MethodGet, "/api/v1/notes/shop/"+shop.ID, nil, cookieA, "")
	if !strings.Contains(noteA.Body.String(), "updated note") {
		t.Fatalf("User A note altered by User B: %s", noteA.Body.String())
	}

	// Visits: ADR-0003 validation rejects noise_level=4.
	if rec := doJSON(t, h, http.MethodPost, "/api/v1/shops/"+shop.ID+"/visits", map[string]any{
		"visited_at": "2026-02-01T14:00:00Z", "noise_level": 4,
	}, cookieA, ""); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("noise_level=4 visit = %d, want 422", rec.Code)
	}

	// User A logs a public visit and a private visit.
	pubRec := doJSON(t, h, http.MethodPost, "/api/v1/shops/"+shop.ID+"/visits", map[string]any{
		"visited_at":           "2026-02-01T14:00:00Z",
		"stay_duration":        "extended",
		"what_ordered":         "Filter pour-over",
		"noise_level":          2,
		"seating_availability": 3,
		"wifi_reliability":     2,
		"note":                 "Sunny atrium morning",
		"visibility":           "public",
	}, cookieA, "")
	if pubRec.Code != http.StatusCreated {
		t.Fatalf("POST public visit = %d (%s)", pubRec.Code, pubRec.Body.String())
	}
	var pubVisit store.Visit
	_ = json.Unmarshal(pubRec.Body.Bytes(), &pubVisit)

	privRec := doJSON(t, h, http.MethodPost, "/api/v1/shops/"+shop.ID+"/visits", map[string]any{
		"visited_at":   "2026-02-02T14:00:00Z",
		"noise_level":  3,
		"note":         "privatevisitsecret",
		"visibility":   "private",
	}, cookieA, "")
	if privRec.Code != http.StatusCreated {
		t.Fatalf("POST private visit = %d (%s)", privRec.Code, privRec.Body.String())
	}

	// User B sees only the public visit on shop visits and cannot edit/delete User A's visit (403).
	listB := doJSON(t, h, http.MethodGet, "/api/v1/shops/"+shop.ID+"/visits", nil, cookieB, "")
	if strings.Contains(listB.Body.String(), "privatevisitsecret") {
		t.Fatalf("private visit leaked to User B: %s", listB.Body.String())
	}
	if rec := doJSON(t, h, http.MethodPatch, "/api/v1/visits/"+pubVisit.ID, map[string]any{
		"note": "hijack",
	}, cookieB, ""); rec.Code != http.StatusForbidden {
		t.Fatalf("User B PATCH User A visit = %d, want 403", rec.Code)
	}
	if rec := doJSON(t, h, http.MethodDelete, "/api/v1/visits/"+pubVisit.ID, nil, cookieB, ""); rec.Code != http.StatusForbidden {
		t.Fatalf("User B DELETE User A visit = %d, want 403", rec.Code)
	}

	// ShopReviewSummary aggregates public visit only (visit_count=1, noise medium=1, high=0).
	detShop := doJSON(t, h, http.MethodGet, "/api/v1/shops/"+shop.ID, nil, cookieB, "")
	var shopDet struct {
		ReviewSummary store.ShopReviewSummary `json:"review_summary"`
	}
	_ = json.Unmarshal(detShop.Body.Bytes(), &shopDet)
	if shopDet.ReviewSummary.VisitCount != 1 || shopDet.ReviewSummary.NoiseLevel.Medium != 1 || shopDet.ReviewSummary.NoiseLevel.High != 0 {
		t.Fatalf("unexpected ShopReviewSummary (private visit leaked?): %+v", shopDet.ReviewSummary)
	}

	// Cross-shop diary /api/v1/visits returns User A's 2 visits and User B's 0 visits.
	diaryA := doJSON(t, h, http.MethodGet, "/api/v1/visits", nil, cookieA, "")
	var diaryResp struct {
		Items []store.Visit `json:"items"`
	}
	_ = json.Unmarshal(diaryA.Body.Bytes(), &diaryResp)
	if len(diaryResp.Items) != 2 || diaryResp.Items[0].ShopName != "Devocion" {
		t.Fatalf("unexpected User A diary: %+v", diaryResp.Items)
	}
	diaryB := doJSON(t, h, http.MethodGet, "/api/v1/visits", nil, cookieB, "")
	_ = json.Unmarshal(diaryB.Body.Bytes(), &diaryResp)
	if len(diaryResp.Items) != 0 {
		t.Fatalf("expected 0 visits in User B diary, got %d", len(diaryResp.Items))
	}

	// Owner can PATCH and clear nullable observation to null.
	patchRec := doJSON(t, h, http.MethodPatch, "/api/v1/visits/"+pubVisit.ID, map[string]any{
		"noise_level": nil,
	}, cookieA, "")
	if patchRec.Code != http.StatusOK {
		t.Fatalf("owner PATCH visit = %d (%s)", patchRec.Code, patchRec.Body.String())
	}
	var patched store.Visit
	_ = json.Unmarshal(patchRec.Body.Bytes(), &patched)
	if patched.NoiseLevel != nil {
		t.Fatalf("expected cleared noise_level=nil, got %v", *patched.NoiseLevel)
	}
}
