package sqlite

import (
	"context"
	"errors"
	"testing"
	"time"

	"coffeelog/internal/store"
	"coffeelog/migrations"
)

func TestShopStoreCRUDHoursAndRevisions(t *testing.T) {
	ctx := context.Background()
	db, err := Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer db.Close()
	if _, err := Migrate(ctx, db, migrations.FS); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	now := time.Date(2026, 12, 31, 3, 0, 0, 0, time.UTC)
	if err := NewAuthStore(db).BootstrapAdmin(ctx, store.User{
		ID: "u1", Email: "owner@example.com", DisplayName: "Owner", PasswordHash: "h", CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("BootstrapAdmin: %v", err)
	}

	ss := NewShopStore(db)
	wifi := true
	sf := store.StayFormatExtendedStay
	city := "Portland"
	summary := "Initial shop entry"
	created, err := ss.CreateShop(ctx, store.Shop{
		ID:         "01950000-0000-7000-8000-000000000001",
		Name:       "Heart Roasters",
		StayFormat: &sf,
		City:       &city,
		Timezone:   "America/Los_Angeles",
		Facts: store.ShopFacts{
			HasWifi:        &wifi,
			SeatingTypes:   []string{"tables", "counter"},
			PaymentMethods: []string{"card"},
		},
		Offerings: map[string]any{"pour_over": true},
		CreatedAt: now,
		UpdatedAt: now,
	}, "u1", &summary)
	if err != nil {
		t.Fatalf("CreateShop: %v", err)
	}
	if created.Version != 1 {
		t.Fatalf("version = %d, want 1", created.Version)
	}

	// FTS5 search and structured filters.
	list, _, err := ss.ListShops(ctx, store.ShopListFilter{
		StayFormat: &sf,
		HasWifi:    &wifi,
		Query:      "heart",
		Limit:      10,
	})
	if err != nil || len(list) != 1 {
		t.Fatalf("ListShops = %d items, err=%v; want 1", len(list), err)
	}

	// Stale version conflict rejected.
	if _, err := ss.UpdateShop(ctx, 99, *created, "u1", nil); !errors.Is(err, store.ErrConflict) {
		t.Fatalf("stale UpdateShop err = %v, want ErrConflict", err)
	}

	// Hours replace bumps version to 2 and logs revision 2.
	note := "Closed Thanksgiving"
	updated, err := ss.ReplaceShopHours(ctx, created.ID, 1, []store.ShopHoursInterval{
		{DayOfWeek: 1, OpenMinute: 420, CloseMinute: 960},
	}, &note, "u1", now.Add(time.Minute))
	if err != nil {
		t.Fatalf("ReplaceShopHours: %v", err)
	}
	if updated.Version != 2 || len(updated.Hours) != 1 {
		t.Fatalf("unexpected updated shop after hours: v=%d hours=%d", updated.Version, len(updated.Hours))
	}

	revs, _, err := NewRevisionStore(db).ListRevisions(ctx, store.EntityShop, created.ID, 10, nil)
	if err != nil || len(revs) != 2 || revs[0].Version != 2 || revs[1].Version != 1 {
		t.Fatalf("ListRevisions = %+v, err=%v", revs, err)
	}
}
