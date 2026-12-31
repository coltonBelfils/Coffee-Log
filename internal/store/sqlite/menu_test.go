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

func TestMenuStoreCRUDAndRevisions(t *testing.T) {
	ctx := context.Background()
	db, err := sqlite.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := sqlite.Migrate(ctx, db, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	now := time.Date(2026, 2, 1, 12, 0, 0, 0, time.UTC)
	ss := sqlite.NewShopStore(db)
	cs := sqlite.NewCatalogStore(db)
	ms := sqlite.NewMenuStore(db)

	shop, err := ss.CreateShop(ctx, store.Shop{
		ID: id.MustNew(), Name: "Koffee Mameya", Status: store.ShopStatusOpen,
		Timezone: "Asia/Tokyo", Version: 1, CreatedAt: now, UpdatedAt: now,
	}, "", nil)
	if err != nil {
		t.Fatalf("CreateShop: %v", err)
	}
	roaster, err := cs.CreateRoaster(ctx, store.Roaster{
		ID: id.MustNew(), Name: "Leaves Coffee", Version: 1, CreatedAt: now, UpdatedAt: now,
	}, "", nil)
	if err != nil {
		t.Fatalf("CreateRoaster: %v", err)
	}
	bean, err := cs.CreateBean(ctx, store.Bean{
		ID: id.MustNew(), RoasterID: roaster.ID, Name: "Kenya Nyeri",
		Status: store.BeanStatusInStock, Version: 1, CreatedAt: now, UpdatedAt: now,
	}, "", nil)
	if err != nil {
		t.Fatalf("CreateBean: %v", err)
	}

	item, err := ms.CreateMenuItem(ctx, store.MenuItem{
		ID:           id.MustNew(),
		ShopID:       shop.ID,
		BeanID:       &bean.ID,
		Category:     "pour_over",
		Name:         "V60 Kenya Nyeri",
		PriceCents:   intp(900),
		Currency:     strp("USD"),
		Availability: store.MenuAvailabilitySeasonal,
		Version:      1,
		CreatedAt:    now,
		UpdatedAt:    now,
	}, "", strp("Added pour-over"))
	if err != nil {
		t.Fatalf("CreateMenuItem: %v", err)
	}
	if item.BeanName == nil || *item.BeanName != "Kenya Nyeri" {
		t.Fatalf("expected attached bean_name Kenya Nyeri, got %v", item.BeanName)
	}

	item.PriceCents = intp(950)
	item.UpdatedAt = now.Add(time.Minute)
	updated, err := ms.UpdateMenuItem(ctx, 1, *item, "", nil)
	if err != nil {
		t.Fatalf("UpdateMenuItem: %v", err)
	}
	if updated.Version != 2 || *updated.PriceCents != 950 {
		t.Fatalf("unexpected updated item: v=%d price=%v", updated.Version, updated.PriceCents)
	}
	if _, err := ms.UpdateMenuItem(ctx, 1, *updated, "", nil); !errors.Is(err, store.ErrConflict) {
		t.Fatalf("stale UpdateMenuItem err = %v, want ErrConflict", err)
	}

	items, err := ms.ListShopMenuItems(ctx, shop.ID)
	if err != nil || len(items) != 1 {
		t.Fatalf("ListShopMenuItems err=%v len=%d", err, len(items))
	}

	var revs int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM entity_revisions WHERE entity_type = 'menu_item' AND entity_id = ?`, item.ID).Scan(&revs); err != nil || revs != 2 {
		t.Fatalf("menu_item revisions = %d (err=%v), want 2", revs, err)
	}

	if err := ms.DeleteMenuItem(ctx, item.ID); err != nil {
		t.Fatalf("DeleteMenuItem: %v", err)
	}
	if _, err := ms.GetMenuItemByID(ctx, item.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("GetMenuItemByID after delete err = %v, want ErrNotFound", err)
	}
}
