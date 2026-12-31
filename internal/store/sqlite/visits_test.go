package sqlite_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"coffeelog/internal/id"
	"coffeelog/internal/store"
	"coffeelog/internal/store/sqlite"
	"coffeelog/migrations"
)

func TestVisitStoreLifecycleAndVisibility(t *testing.T) {
	ctx := context.Background()
	db, err := sqlite.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := sqlite.Migrate(ctx, db, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	nowStr := time.Now().UTC().Format(time.RFC3339)
	for _, u := range []string{"u1", "u2"} {
		_, _ = db.ExecContext(ctx, `
			INSERT INTO users (id, email, display_name, password_hash, role, created_at, updated_at)
			VALUES (?, ?, ?, 'h', 'member', ?, ?)
		`, u, u+"@example.com", u, nowStr, nowStr)
	}
	ss := sqlite.NewShopStore(db)
	shop, err := ss.CreateShop(ctx, store.Shop{
		ID: id.MustNew(), Name: "Heart", Status: store.ShopStatusOpen,
		Timezone: "America/Los_Angeles", Version: 1, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}, "u1", nil)
	if err != nil {
		t.Fatalf("CreateShop: %v", err)
	}

	vs := sqlite.NewVisitStore(db)
	v1, err := vs.CreateVisit(ctx, store.Visit{
		ShopID: shop.ID, UserID: "u1", VisitedAt: time.Date(2026, 2, 1, 16, 0, 0, 0, time.UTC),
		StayDuration: strp(store.StayDurationExtended), NoiseLevel: intp(2), Visibility: store.VisibilityPublic,
	})
	if err != nil {
		t.Fatalf("CreateVisit v1: %v", err)
	}
	if v1.ShopName != "Heart" || v1.ShopTimezone == nil || *v1.ShopTimezone != "America/Los_Angeles" {
		t.Fatalf("expected joined shop metadata, got %+v", v1)
	}

	_, err = vs.CreateVisit(ctx, store.Visit{
		ShopID: shop.ID, UserID: "u2", VisitedAt: time.Date(2026, 2, 2, 16, 0, 0, 0, time.UTC),
		NoiseLevel: intp(3), Visibility: store.VisibilityPrivate,
	})
	if err != nil {
		t.Fatalf("CreateVisit v2: %v", err)
	}

	// u1 sees only public v1; u2 sees both.
	u1List, _, err := vs.ListShopVisits(ctx, shop.ID, "u1", 10, nil)
	if err != nil || len(u1List) != 1 || u1List[0].ID != v1.ID {
		t.Fatalf("u1 shop visits = %+v (err=%v), want only v1", u1List, err)
	}
	u2List, _, err := vs.ListShopVisits(ctx, shop.ID, "u2", 10, nil)
	if err != nil || len(u2List) != 2 {
		t.Fatalf("u2 shop visits len = %d (err=%v), want 2", len(u2List), err)
	}

	// User cross-shop diary returns only caller's visits.
	u1Diary, _, err := vs.ListUserVisits(ctx, "u1", 10, nil)
	if err != nil || len(u1Diary) != 1 || u1Diary[0].ID != v1.ID {
		t.Fatalf("u1 diary = %+v (err=%v)", u1Diary, err)
	}

	// ShopReviewSummary includes only public visit.
	rs := sqlite.NewReviewStore(db)
	sum, err := rs.GetShopReviewSummary(ctx, shop.ID)
	if err != nil || sum.VisitCount != 1 || sum.NoiseLevel.Medium != 1 || sum.NoiseLevel.High != 0 {
		t.Fatalf("unexpected ShopReviewSummary (private visit leaked?): %+v err=%v", sum, err)
	}

	if err := vs.DeleteVisit(ctx, v1.ID); err != nil {
		t.Fatalf("DeleteVisit: %v", err)
	}
	if _, err := vs.GetVisitByID(ctx, v1.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("GetVisitByID after delete = %v, want ErrNotFound", err)
	}
}
