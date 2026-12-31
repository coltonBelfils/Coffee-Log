package sqlite_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"coffeelog/internal/store"
	"coffeelog/internal/store/sqlite"
	"coffeelog/migrations"
)

func intVal(v int) *int       { return &v }
func boolVal(v bool) *bool    { return &v }
func strVal(v string) *string { return &v }

func TestReviewStoreLifecycleVisibilityAndSummary(t *testing.T) {
	ctx := context.Background()
	db, err := sqlite.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := sqlite.Migrate(ctx, db, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	now := time.Now().UTC().Format(time.RFC3339Nano)
	for _, u := range []struct{ id, email string }{
		{"u1", "u1@example.com"},
		{"u2", "u2@example.com"},
	} {
		if _, err := db.ExecContext(ctx, `
			INSERT INTO users (id, email, display_name, password_hash, role, created_at, updated_at)
			VALUES (?, ?, ?, 'hash', 'member', ?, ?)
		`, u.id, u.email, u.id, now, now); err != nil {
			t.Fatalf("seed user %s: %v", u.id, err)
		}
	}

	shopStore := sqlite.NewShopStore(db)
	shop, err := shopStore.CreateShop(ctx, store.Shop{
		Name:     "Dayglow",
		Status:   store.ShopStatusOpen,
		Timezone: "UTC",
	}, "u1", strVal("init"))
	if err != nil {
		t.Fatalf("create shop: %v", err)
	}

	reviewStore := sqlite.NewReviewStore(db)

	// Missing shop returns ErrNotFound.
	if _, err := reviewStore.GetShopReviewSummary(ctx, "missing"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("missing shop summary err = %v, want ErrNotFound", err)
	}

	// u1 creates public review with partial ratings (some nil / not yet rated).
	r1, err := reviewStore.UpsertShopReview(ctx, &store.ShopReview{
		ShopID:        shop.ID,
		UserID:        "u1",
		Visibility:    store.VisibilityPublic,
		OverallRating: intVal(3),
		CoffeeQuality: intVal(2),
		WouldReturn:   boolVal(true),
		WorthADetour:  boolVal(false),
		NoiseLevel:    intVal(2),
		Body:          strVal("Crisp filter pour-over"),
	})
	if err != nil {
		t.Fatalf("upsert r1: %v", err)
	}
	if r1.Version != 1 {
		t.Fatalf("r1.Version = %d, want 1", r1.Version)
	}

	// u2 creates private review (must NOT appear in summary, FTS, or u1's list).
	_, err = reviewStore.UpsertShopReview(ctx, &store.ShopReview{
		ShopID:              shop.ID,
		UserID:              "u2",
		Visibility:          store.VisibilityPrivate,
		OverallRating:       intVal(1),
		WouldReturn:         boolVal(false),
		SeatingAvailability: intVal(1),
		Body:                strVal("secretprivateword"),
	})
	if err != nil {
		t.Fatalf("upsert r2: %v", err)
	}

	// Seed one public visit and one private visit with observations.
	if _, err := db.ExecContext(ctx, `
		INSERT INTO visits (id, shop_id, user_id, visited_at, noise_level, seating_availability, wifi_reliability, visibility, created_at, updated_at)
		VALUES
			('v1', ?, 'u1', ?, 3, 2, 1, 'public', ?, ?),
			('v2', ?, 'u2', ?, 1, 1, 3, 'private', ?, ?)
	`, shop.ID, now, now, now, shop.ID, now, now, now); err != nil {
		t.Fatalf("seed visits: %v", err)
	}

	// u1 sees only their public review; u2 sees both.
	u1List, _, err := reviewStore.ListVisibleShopReviews(ctx, shop.ID, "u1", 10, nil)
	if err != nil || len(u1List) != 1 {
		t.Fatalf("u1List len=%d err=%v, want 1", len(u1List), err)
	}
	u2List, _, err := reviewStore.ListVisibleShopReviews(ctx, shop.ID, "u2", 10, nil)
	if err != nil || len(u2List) != 2 {
		t.Fatalf("u2List len=%d err=%v, want 2", len(u2List), err)
	}

	// Summary includes public review + public visit, excluding nulls and private rows.
	sum, err := reviewStore.GetShopReviewSummary(ctx, shop.ID)
	if err != nil {
		t.Fatalf("summary: %v", err)
	}
	if sum.ReviewCount != 1 || sum.VisitCount != 1 {
		t.Fatalf("counts = (%d,%d), want (1,1)", sum.ReviewCount, sum.VisitCount)
	}
	if sum.OverallRating != (store.CoarseCounts{High: 1}) {
		t.Fatalf("overall = %+v, want {High:1}", sum.OverallRating)
	}
	if sum.CoffeeQuality != (store.CoarseCounts{Medium: 1}) {
		t.Fatalf("coffee = %+v, want {Medium:1}", sum.CoffeeQuality)
	}
	if sum.WouldReturn != (store.BinaryCounts{Positive: 1}) || sum.WorthADetour != (store.BinaryCounts{Negative: 1}) {
		t.Fatalf("binary = return:%+v detour:%+v", sum.WouldReturn, sum.WorthADetour)
	}
	if sum.NoiseLevel != (store.CoarseCounts{Medium: 1, High: 1}) {
		t.Fatalf("noise = %+v, want {Medium:1 High:1}", sum.NoiseLevel)
	}
	if sum.SeatingAvailability != (store.CoarseCounts{Medium: 1}) {
		t.Fatalf("seating = %+v, want {Medium:1}", sum.SeatingAvailability)
	}
	if sum.WifiReliability != (store.CoarseCounts{Low: 1}) {
		t.Fatalf("wifi = %+v, want {Low:1}", sum.WifiReliability)
	}

	// FTS trigger indexes public review only.
	var ftsCount int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM reviews_fts WHERE reviews_fts MATCH 'secretprivateword'`).Scan(&ftsCount); err != nil {
		t.Fatalf("fts private check: %v", err)
	}
	if ftsCount != 0 {
		t.Fatalf("private review leaked into reviews_fts: %d", ftsCount)
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM reviews_fts WHERE reviews_fts MATCH 'filter'`).Scan(&ftsCount); err != nil {
		t.Fatalf("fts public check: %v", err)
	}
	if ftsCount != 1 {
		t.Fatalf("public review missing from reviews_fts: %d", ftsCount)
	}

	// Updating r1 increments version, clears nullable rating back to NULL, and flips visibility to private (removes from FTS).
	r1Updated, err := reviewStore.UpsertShopReview(ctx, &store.ShopReview{
		ShopID:        shop.ID,
		UserID:        "u1",
		Visibility:    store.VisibilityPrivate,
		OverallRating: nil,
		WouldReturn:   nil,
		Body:          strVal("filter moved private"),
	})
	if err != nil {
		t.Fatalf("update r1: %v", err)
	}
	if r1Updated.ID != r1.ID || r1Updated.Version != 2 || r1Updated.OverallRating != nil || r1Updated.WouldReturn != nil {
		t.Fatalf("unexpected updated review: %+v", r1Updated)
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM reviews_fts WHERE reviews_fts MATCH 'filter'`).Scan(&ftsCount); err != nil {
		t.Fatalf("fts after privatize: %v", err)
	}
	if ftsCount != 0 {
		t.Fatalf("privatized review still in reviews_fts: %d", ftsCount)
	}

	// Re-publish r1 so u2 can see both reviews and paginate across them with limit=1.
	if _, err := reviewStore.UpsertShopReview(ctx, &store.ShopReview{
		ShopID:        shop.ID,
		UserID:        "u1",
		Visibility:    store.VisibilityPublic,
		OverallRating: nil,
		WouldReturn:   nil,
		Body:          strVal("filter back public"),
	}); err != nil {
		t.Fatalf("republish r1: %v", err)
	}

	// Pagination with limit=1 returns next cursor.
	page1, cursor, err := reviewStore.ListVisibleShopReviews(ctx, shop.ID, "u2", 1, nil)
	if err != nil || len(page1) != 1 || cursor == nil {
		t.Fatalf("page1 len=%d cursor=%v err=%v", len(page1), cursor, err)
	}
	page2, cursor2, err := reviewStore.ListVisibleShopReviews(ctx, shop.ID, "u2", 1, cursor)
	if err != nil || len(page2) != 1 || cursor2 != nil {
		t.Fatalf("page2 len=%d cursor=%v err=%v", len(page2), cursor2, err)
	}
	if page1[0].ID == page2[0].ID {
		t.Fatalf("cursor pagination returned duplicate id %s", page1[0].ID)
	}

	// Delete removes review and returns ErrNotFound on repeat.
	if err := reviewStore.DeleteShopReview(ctx, shop.ID, "u1"); err != nil {
		t.Fatalf("delete r1: %v", err)
	}
	if err := reviewStore.DeleteShopReview(ctx, shop.ID, "u1"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("repeat delete err = %v, want ErrNotFound", err)
	}
}
