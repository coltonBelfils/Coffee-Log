package sqlite_test

import (
	"context"
	"testing"
	"time"

	"coffeelog/internal/store"
	"coffeelog/internal/store/sqlite"
	"coffeelog/migrations"
)

func TestSearchStoreEntitiesPrivacyAndSanitization(t *testing.T) {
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
	if _, err := db.ExecContext(ctx, `
		INSERT INTO users (id, email, display_name, password_hash, role, created_at, updated_at)
		VALUES
			('u1', 'u1@example.com', 'Owner', 'hash', 'admin', ?, ?),
			('u2', 'u2@example.com', 'Member', 'hash', 'member', ?, ?)
	`, now, now, now, now); err != nil {
		t.Fatalf("seed users: %v", err)
	}

	// Seed shop, roaster, bean containing a shared searchable token "bergamot".
	if _, err := db.ExecContext(ctx, `
		INSERT INTO roasters (id, slug, name, description, created_at, updated_at)
		VALUES ('r1', 'sey-roaster', 'Sey Roasters', 'bergamot driven seasonal lots', ?, ?)
	`, now, now); err != nil {
		t.Fatalf("seed roaster: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO shops (id, slug, name, neighborhood, city, created_at, updated_at)
		VALUES ('s1', 'bergamot-bar', 'Bergamot Espresso Bar', 'Bushwick', 'Brooklyn', ?, ?)
	`, now, now); err != nil {
		t.Fatalf("seed shop: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO beans (id, roaster_id, slug, name, processing_method, roaster_tasting_notes_json, created_at, updated_at)
		VALUES ('b1', 'r1', 'worka-sakaro', 'Worka Sakaro', 'washed', '["bergamot","jasmine"]', ?, ?)
	`, now, now); err != nil {
		t.Fatalf("seed bean: %v", err)
	}

	// Seed public + private shop reviews and public + private bean reviews.
	if _, err := db.ExecContext(ctx, `
		INSERT INTO shop_reviews (id, shop_id, user_id, visibility, body, created_at, updated_at)
		VALUES
			('sr1', 's1', 'u1', 'public', 'Bright bergamot espresso tonic', ?, ?),
			('sr2', 's1', 'u2', 'private', 'secretvaulttoken private shop review', ?, ?)
	`, now, now, now, now); err != nil {
		t.Fatalf("seed shop reviews: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO bean_reviews (id, bean_id, user_id, visibility, body, created_at, updated_at)
		VALUES
			('br1', 'b1', 'u1', 'public', 'Floral bergamot finish on V60', ?, ?),
			('br2', 'b1', 'u2', 'private', 'secretvaulttoken private bean review', ?, ?)
	`, now, now, now, now); err != nil {
		t.Fatalf("seed bean reviews: %v", err)
	}

	// Seed strictly private Layer 3 personal note.
	if _, err := db.ExecContext(ctx, `
		INSERT INTO user_notes (id, user_id, target_type, target_id, body, created_at, updated_at)
		VALUES ('n1', 'u1', 'shop', 's1', 'secretvaulttoken personal private note', ?, ?)
	`, now, now); err != nil {
		t.Fatalf("seed user note: %v", err)
	}

	searchStore := sqlite.NewSearchStore(db)

	hits, err := searchStore.Search(ctx, "bergamot", 20)
	if err != nil {
		t.Fatalf("Search bergamot: %v", err)
	}
	gotTypes := map[string]bool{}
	for _, h := range hits {
		gotTypes[h.EntityType] = true
		if h.Title == "" || h.EntityID == "" {
			t.Errorf("incomplete hit: %+v", h)
		}
	}
	for _, want := range []string{
		store.SearchEntityShop,
		store.SearchEntityRoaster,
		store.SearchEntityBean,
		store.SearchEntityShopReview,
		store.SearchEntityBeanReview,
	} {
		if !gotTypes[want] {
			t.Errorf("missing entity_type %q in hits: %+v", want, hits)
		}
	}

	// Negative privacy test: private reviews and user_notes must NEVER appear.
	leaks, err := searchStore.Search(ctx, "secretvaulttoken", 20)
	if err != nil {
		t.Fatalf("Search secretvaulttoken: %v", err)
	}
	if len(leaks) != 0 {
		t.Fatalf("private content leaked into search hits: %+v", leaks)
	}

	// FTS punctuation sanitization does not error.
	if _, err := searchStore.Search(ctx, `"bergamot"* (AND) OR :`, 10); err != nil {
		t.Fatalf("punctuation search failed: %v", err)
	}

	// Punctuation-only query returns empty slice safely.
	emptyHits, err := searchStore.Search(ctx, `*** " ---`, 10)
	if err != nil || len(emptyHits) != 0 {
		t.Fatalf("punctuation-only search = %+v, err=%v", emptyHits, err)
	}

	// Limit respected.
	limited, err := searchStore.Search(ctx, "bergamot", 2)
	if err != nil || len(limited) != 2 {
		t.Fatalf("limited search len=%d err=%v, want 2", len(limited), err)
	}
}
