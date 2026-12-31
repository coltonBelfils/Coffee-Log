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

func strp(s string) *string { return &s }
func intp(v int) *int       { return &v }
func boolp(v bool) *bool    { return &v }

func TestCatalogStoreLifecycleAndFilters(t *testing.T) {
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
	cs := sqlite.NewCatalogStore(db)
	ss := sqlite.NewShopStore(db)

	// Create roaster + revision v1.
	roaster, err := cs.CreateRoaster(ctx, store.Roaster{
		ID:          id.MustNew(),
		Name:        "Sey Coffee",
		City:        strp("Brooklyn"),
		Region:      strp("NY"),
		CountryCode: strp("US"),
		WebsiteURL:  strp("https://seycoffee.com"),
		Description: strp("Light Nordic-inspired roaster."),
		Version:     1,
		CreatedAt:   now,
		UpdatedAt:   now,
	}, "", strp("Initial roaster"))
	if err != nil {
		t.Fatalf("CreateRoaster: %v", err)
	}
	if roaster.Version != 1 {
		t.Fatalf("version = %d, want 1", roaster.Version)
	}

	// Update roaster with optimistic concurrency.
	roaster.City = strp("New York")
	roaster.UpdatedAt = now.Add(time.Minute)
	updatedRoaster, err := cs.UpdateRoaster(ctx, 1, *roaster, "", strp("Update city"))
	if err != nil {
		t.Fatalf("UpdateRoaster: %v", err)
	}
	if updatedRoaster.Version != 2 || *updatedRoaster.City != "New York" {
		t.Fatalf("unexpected updated roaster: v=%d city=%v", updatedRoaster.Version, updatedRoaster.City)
	}
	if _, err := cs.UpdateRoaster(ctx, 1, *updatedRoaster, "", nil); !errors.Is(err, store.ErrConflict) {
		t.Fatalf("stale UpdateRoaster err = %v, want ErrConflict", err)
	}

	// Create two beans: single-origin washed Ethiopian and decaf Colombian.
	ethiopia, err := cs.CreateBean(ctx, store.Bean{
		ID:                  id.MustNew(),
		RoasterID:           roaster.ID,
		Name:                "Worka Sakaro",
		RoastLevel:          strp(store.RoastLevelLight),
		RoastStyle:          strp(store.RoastStyleFilter),
		ProcessingMethod:    strp(store.ProcessingWashed),
		Varietal:            strp("Heirloom"),
		IsBlend:             false,
		IsDecaf:             false,
		RoasterTastingNotes: []string{"Bergamot", "Peach", "Jasmine"},
		Origins: []store.BeanOrigin{{
			Country:            "Ethiopia",
			Region:             strp("Gedeb"),
			FarmOrProducer:     strp("Worka Sakaro"),
			ElevationMetersMin: intp(2050),
			ElevationMetersMax: intp(2150),
			Percentage:         intp(100),
		}},
		Status:      store.BeanStatusInStock,
		Description: strp("Floral and crisp."),
		Version:     1,
		CreatedAt:   now.Add(2 * time.Minute),
		UpdatedAt:   now.Add(2 * time.Minute),
	}, "", nil)
	if err != nil {
		t.Fatalf("CreateBean ethiopia: %v", err)
	}

	_, err = cs.CreateBean(ctx, store.Bean{
		ID:                  id.MustNew(),
		RoasterID:           roaster.ID,
		Name:                "Popayan Sugarcane Decaf",
		RoastLevel:          strp(store.RoastLevelMedium),
		RoastStyle:          strp(store.RoastStyleEspresso),
		ProcessingMethod:    strp(store.ProcessingWashed),
		IsBlend:             false,
		IsDecaf:             true,
		DecafMethod:         strp("EA Sugarcane"),
		RoasterTastingNotes: []string{"Caramel", "Green Apple"},
		Origins: []store.BeanOrigin{{
			Country: "Colombia",
			Region:  strp("Cauca"),
		}},
		Status:    store.BeanStatusSeasonal,
		Version:   1,
		CreatedAt: now.Add(3 * time.Minute),
		UpdatedAt: now.Add(3 * time.Minute),
	}, "", nil)
	if err != nil {
		t.Fatalf("CreateBean decaf: %v", err)
	}

	// Verify origin_country filter (case-insensitive substring).
	items, _, err := cs.ListBeans(ctx, store.BeanListFilter{OriginCountry: strp("ethiop"), Limit: 10})
	if err != nil {
		t.Fatalf("ListBeans origin: %v", err)
	}
	if len(items) != 1 || items[0].ID != ethiopia.ID {
		t.Fatalf("origin filter returned %d items, want only ethiopia", len(items))
	}

	// Verify tasting_note filter via json_each.
	items, _, err = cs.ListBeans(ctx, store.BeanListFilter{TastingNote: strp("bergam"), Limit: 10})
	if err != nil {
		t.Fatalf("ListBeans tasting_note: %v", err)
	}
	if len(items) != 1 || items[0].ID != ethiopia.ID {
		t.Fatalf("tasting_note filter returned %d items, want only ethiopia", len(items))
	}

	// Verify decaf & status filters.
	items, _, err = cs.ListBeans(ctx, store.BeanListFilter{IsDecaf: boolp(true), Status: strp(store.BeanStatusSeasonal), Limit: 10})
	if err != nil {
		t.Fatalf("ListBeans decaf: %v", err)
	}
	if len(items) != 1 || !items[0].IsDecaf {
		t.Fatalf("decaf filter returned %d items, want 1 decaf", len(items))
	}

	// Verify FTS5 query matches bean tasting notes and roaster name.
	items, _, err = cs.ListBeans(ctx, store.BeanListFilter{Query: "jasmine", Limit: 10})
	if err != nil {
		t.Fatalf("ListBeans FTS: %v", err)
	}
	if len(items) != 1 || items[0].ID != ethiopia.ID {
		t.Fatalf("FTS filter returned %d items, want ethiopia", len(items))
	}

	roasters, _, err := cs.ListRoasters(ctx, store.RoasterListFilter{Query: "sey", Limit: 10})
	if err != nil {
		t.Fatalf("ListRoasters FTS: %v", err)
	}
	if len(roasters) != 1 || roasters[0].ID != roaster.ID {
		t.Fatalf("ListRoasters FTS returned %d items, want sey", len(roasters))
	}

	// Link shop and bean.
	shop, err := ss.CreateShop(ctx, store.Shop{
		ID:        id.MustNew(),
		Name:      "Dayglow",
		City:      strp("Brooklyn"),
		Status:    store.ShopStatusOpen,
		Timezone:  "America/New_York",
		Version:   1,
		CreatedAt: now,
		UpdatedAt: now,
	}, "", nil)
	if err != nil {
		t.Fatalf("CreateShop: %v", err)
	}

	link, err := cs.UpsertShopBean(ctx, store.ShopBean{
		ShopID:        shop.ID,
		BeanID:        ethiopia.ID,
		Availability:  store.ShopBeanAvailabilityBoth,
		BagSizeGrams:  intp(250),
		BagPriceCents: intp(2400),
		Currency:      strp("USD"),
	}, "", now)
	if err != nil {
		t.Fatalf("UpsertShopBean: %v", err)
	}
	if link.Bean == nil || link.Bean.RoasterName != "Sey Coffee" {
		t.Fatalf("expected attached bean with roaster name, got %+v", link.Bean)
	}

	shopBeans, err := cs.ListShopBeans(ctx, shop.ID)
	if err != nil || len(shopBeans) != 1 || len(shopBeans[0].Bean.Origins) != 1 {
		t.Fatalf("ListShopBeans failed: err=%v len=%d", err, len(shopBeans))
	}

	beanShops, err := cs.ListBeanShops(ctx, ethiopia.ID)
	if err != nil || len(beanShops) != 1 || beanShops[0].ShopName != "Dayglow" {
		t.Fatalf("ListBeanShops failed: err=%v items=%+v", err, beanShops)
	}

	if err := cs.DeleteShopBean(ctx, shop.ID, ethiopia.ID); err != nil {
		t.Fatalf("DeleteShopBean: %v", err)
	}
	if err := cs.DeleteShopBean(ctx, shop.ID, ethiopia.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("second DeleteShopBean err = %v, want ErrNotFound", err)
	}

	// Verify entity_revisions recorded for roaster (v1, v2) and bean (v1).
	var revCount int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM entity_revisions WHERE entity_type = 'roaster' AND entity_id = ?`, roaster.ID).Scan(&revCount); err != nil || revCount != 2 {
		t.Fatalf("roaster revisions = %d (err=%v), want 2", revCount, err)
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM entity_revisions WHERE entity_type = 'bean' AND entity_id = ?`, ethiopia.ID).Scan(&revCount); err != nil || revCount != 1 {
		t.Fatalf("bean revisions = %d (err=%v), want 1", revCount, err)
	}
}
