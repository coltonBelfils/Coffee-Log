package sqlite

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"coffeelog/migrations"
)

func TestOpenPragmasAndFTS5(t *testing.T) {
	ctx := context.Background()

	t.Run("in-memory", func(t *testing.T) {
		db, err := Open(ctx, ":memory:")
		if err != nil {
			t.Fatalf("Open(:memory:) failed: %v", err)
		}
		defer db.Close()

		var fk int
		if err := db.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&fk); err != nil {
			t.Fatalf("query foreign_keys: %v", err)
		}
		if fk != 1 {
			t.Errorf("PRAGMA foreign_keys = %d, want 1", fk)
		}

		// Verify FTS5 works out of the box with no build tags.
		if _, err := db.ExecContext(ctx, `
			CREATE VIRTUAL TABLE docs_fts USING fts5(title, body);
			INSERT INTO docs_fts (title, body) VALUES ('Sey', 'Bright washed Ethiopian filter coffee');
		`); err != nil {
			t.Fatalf("FTS5 setup failed: %v", err)
		}
		var title string
		if err := db.QueryRowContext(ctx, `SELECT title FROM docs_fts WHERE docs_fts MATCH 'ethiopian'`).Scan(&title); err != nil {
			t.Fatalf("FTS5 query failed: %v", err)
		}
		if title != "Sey" {
			t.Errorf("FTS5 matched title %q, want %q", title, "Sey")
		}
	})

	t.Run("file db uses WAL and creates parent dir", func(t *testing.T) {
		dbPath := filepath.Join(t.TempDir(), "nested", "test.db")
		db, err := Open(ctx, dbPath)
		if err != nil {
			t.Fatalf("Open(%q) failed: %v", dbPath, err)
		}
		defer db.Close()

		var mode string
		if err := db.QueryRowContext(ctx, "PRAGMA journal_mode").Scan(&mode); err != nil {
			t.Fatalf("query journal_mode: %v", err)
		}
		if !strings.EqualFold(mode, "wal") {
			t.Errorf("PRAGMA journal_mode = %q, want wal", mode)
		}

		var fk int
		if err := db.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&fk); err != nil {
			t.Fatalf("query foreign_keys: %v", err)
		}
		if fk != 1 {
			t.Errorf("PRAGMA foreign_keys = %d, want 1", fk)
		}
	})
}

func TestMigrateApplyAndIdempotency(t *testing.T) {
	ctx := context.Background()
	db, err := Open(ctx, filepath.Join(t.TempDir(), "migrate.db"))
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer db.Close()

	ver, err := CurrentVersion(ctx, db)
	if err != nil {
		t.Fatalf("CurrentVersion before migrate: %v", err)
	}
	if ver != 0 {
		t.Fatalf("initial version = %d, want 0", ver)
	}

	fsys := fstest.MapFS{
		"0002_notes.sql": &fstest.MapFile{
			Data: []byte(`CREATE TABLE notes (id TEXT PRIMARY KEY, item_id TEXT NOT NULL REFERENCES items(id) ON DELETE CASCADE) STRICT;`),
		},
		"0001_items.sql": &fstest.MapFile{
			Data: []byte(`CREATE TABLE items (id TEXT PRIMARY KEY, name TEXT NOT NULL) STRICT;`),
		},
		"README.md": &fstest.MapFile{
			Data: []byte("ignore non-sql files"),
		},
	}

	n, err := Migrate(ctx, db, fsys)
	if err != nil {
		t.Fatalf("Migrate failed: %v", err)
	}
	if n != 2 {
		t.Errorf("applied = %d, want 2", n)
	}

	ver, err = CurrentVersion(ctx, db)
	if err != nil {
		t.Fatalf("CurrentVersion after migrate: %v", err)
	}
	if ver != 2 {
		t.Errorf("version = %d, want 2", ver)
	}

	// Re-running should apply zero migrations.
	n, err = Migrate(ctx, db, fsys)
	if err != nil {
		t.Fatalf("second Migrate failed: %v", err)
	}
	if n != 0 {
		t.Errorf("second run applied = %d, want 0", n)
	}
}

func TestMigrateRejectsDuplicatesAndRollsBackFailures(t *testing.T) {
	ctx := context.Background()
	db, err := Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer db.Close()

	t.Run("duplicate version", func(t *testing.T) {
		fsys := fstest.MapFS{
			"0001_first.sql":  &fstest.MapFile{Data: []byte("CREATE TABLE a (id TEXT PRIMARY KEY) STRICT;")},
			"0001_second.sql": &fstest.MapFile{Data: []byte("CREATE TABLE b (id TEXT PRIMARY KEY) STRICT;")},
		}
		if _, err := Migrate(ctx, db, fsys); err == nil {
			t.Fatal("expected duplicate version error, got nil")
		}
	})

	t.Run("invalid filename", func(t *testing.T) {
		fsys := fstest.MapFS{
			"initial.sql": &fstest.MapFile{Data: []byte("CREATE TABLE a (id TEXT PRIMARY KEY) STRICT;")},
		}
		if _, err := Migrate(ctx, db, fsys); err == nil {
			t.Fatal("expected invalid filename error, got nil")
		}
	})

	t.Run("rollback on broken SQL", func(t *testing.T) {
		fsys := fstest.MapFS{
			"0001_good.sql": &fstest.MapFile{Data: []byte("CREATE TABLE good (id TEXT PRIMARY KEY) STRICT;")},
			"0002_bad.sql": &fstest.MapFile{Data: []byte(`
				CREATE TABLE should_rollback (id TEXT PRIMARY KEY) STRICT;
				THIS IS INVALID SQL;
			`)},
		}
		applied, err := Migrate(ctx, db, fsys)
		if err == nil {
			t.Fatal("expected error from broken migration, got nil")
		}
		if applied != 1 {
			t.Errorf("applied = %d, want 1", applied)
		}
		ver, err := CurrentVersion(ctx, db)
		if err != nil {
			t.Fatalf("CurrentVersion: %v", err)
		}
		if ver != 1 {
			t.Errorf("version = %d, want 1", ver)
		}
		var count int
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='should_rollback'`).Scan(&count); err != nil {
			t.Fatalf("check rolled back table: %v", err)
		}
		if count != 0 {
			t.Errorf("expected should_rollback to be absent after rollback, found %d", count)
		}
	})
}

func TestInitialSchemaConstraintsAndFTS5(t *testing.T) {
	ctx := context.Background()

	for _, tc := range []struct {
		name string
		dsn  func(t *testing.T) string
	}{
		{"in-memory", func(*testing.T) string { return ":memory:" }},
		{"file", func(t *testing.T) string { return filepath.Join(t.TempDir(), "schema.db") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, err := Open(ctx, tc.dsn(t))
			if err != nil {
				t.Fatalf("Open failed: %v", err)
			}
			defer db.Close()

			applied, err := Migrate(ctx, db, migrations.FS)
			if err != nil {
				t.Fatalf("Migrate(migrations.FS) failed: %v", err)
			}
			if applied != 2 {
				t.Errorf("applied = %d, want 2", applied)
			}

			// Idempotent re-run applies zero migrations.
			again, err := Migrate(ctx, db, migrations.FS)
			if err != nil {
				t.Fatalf("second Migrate(migrations.FS) failed: %v", err)
			}
			if again != 0 {
				t.Errorf("second applied = %d, want 0", again)
			}

			now := "2026-12-31T02:00:00Z"

			// Seed user, roaster, shop, bean.
			exec := func(query string, args ...any) {
				t.Helper()
				if _, err := db.ExecContext(ctx, query, args...); err != nil {
					t.Fatalf("exec %q failed: %v", query, err)
				}
			}
			exec(`INSERT INTO users (id, email, display_name, password_hash, role, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
				"u1", "owner@example.com", "Owner", "hash", "admin", now, now)
			exec(`INSERT INTO roasters (id, slug, name, city, country_code, description, created_by, updated_by, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				"r1", "sey-coffee", "Sey Coffee", "Brooklyn", "US", "Nordic-style light roaster", "u1", "u1", now, now)
			exec(`INSERT INTO shops (id, slug, name, neighborhood, city, stay_format, has_wifi, created_by, updated_by, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				"s1", "sey-brooklyn", "Sey Brooklyn", "Bushwick", "Brooklyn", "extended_stay", 0, "u1", "u1", now, now)
			exec(`INSERT INTO beans (id, roaster_id, slug, name, roast_level, roast_style, processing_method, varietal, roaster_tasting_notes_json, description, created_by, updated_by, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				"b1", "r1", "sey-bukeye", "Bukeye", "light", "filter", "washed", "Bourbon", `["bergamot","white peach"]`, "Sweet Burundi lot", "u1", "u1", now, now)

			// Invalid stay_format is rejected.
			if _, err := db.ExecContext(ctx, `INSERT INTO shops (id, slug, name, stay_format, created_at, updated_at) VALUES ('s-bad', 'bad-shop', 'Bad', 'cozy_vibe', ?, ?)`, now, now); err == nil {
				t.Fatal("expected CHECK failure for invalid stay_format")
			}

			// Valid rating values: NULL (not yet rated), 0/1 binary, 1/2/3 coarse.
			exec(`INSERT INTO shop_reviews (id, shop_id, user_id, visibility, overall_rating, would_return, worth_a_detour, body, pros, cons, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				"sr1", "s1", "u1", "public", nil, 0, nil, "Bright airy roastery space", "Crisp espresso", "", now, now)
			exec(`UPDATE shop_reviews SET overall_rating = 3, would_return = 1 WHERE id = 'sr1'`)
			exec(`UPDATE shop_reviews SET overall_rating = 1, noise_level = 2, seating_availability = 1, wifi_reliability = 3 WHERE id = 'sr1'`)

			// Invalid ratings (1-5 scales and bad binary values) must be rejected.
			for _, badSQL := range []string{
				`UPDATE shop_reviews SET overall_rating = 0 WHERE id = 'sr1'`,
				`UPDATE shop_reviews SET overall_rating = 4 WHERE id = 'sr1'`,
				`UPDATE shop_reviews SET overall_rating = 5 WHERE id = 'sr1'`,
				`UPDATE shop_reviews SET would_return = 2 WHERE id = 'sr1'`,
				`INSERT INTO bean_reviews (id, bean_id, user_id, overall_rating, created_at, updated_at) VALUES ('br-bad', 'b1', 'u1', 4, '` + now + `', '` + now + `')`,
				`INSERT INTO bean_reviews (id, bean_id, user_id, would_buy_again, created_at, updated_at) VALUES ('br-bad2', 'b1', 'u1', 2, '` + now + `', '` + now + `')`,
			} {
				if _, err := db.ExecContext(ctx, badSQL); err == nil {
					t.Errorf("expected CHECK constraint error for %q, got nil", badSQL)
				}
			}

			// Verify user_notes uniqueness and has no visibility column.
			var hasVisibility int
			if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM pragma_table_info('user_notes') WHERE name = 'visibility'`).Scan(&hasVisibility); err != nil {
				t.Fatalf("inspect user_notes columns: %v", err)
			}
			if hasVisibility != 0 {
				t.Errorf("user_notes must not have a visibility column")
			}
			exec(`INSERT INTO user_notes (id, user_id, target_type, target_id, body, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
				"n1", "u1", "shop", "s1", "Private secret scratchpad tokenxyz", now, now)
			if _, err := db.ExecContext(ctx, `INSERT INTO user_notes (id, user_id, target_type, target_id, body, created_at, updated_at) VALUES ('n2', 'u1', 'shop', 's1', 'dup', ?, ?)`, now, now); err == nil {
				t.Fatal("expected UNIQUE violation for duplicate user_note on same (user_id, target_type, target_id)")
			}

			// Verify FTS5 insert/update/delete sync across shops, roasters, beans.
			assertFTSCount := func(table, query string, want int) {
				t.Helper()
				var got int
				sql := "SELECT COUNT(*) FROM " + table + " WHERE " + table + " MATCH ?"
				if err := db.QueryRowContext(ctx, sql, query).Scan(&got); err != nil {
					t.Fatalf("fts query %s %q failed: %v", table, query, err)
				}
				if got != want {
					t.Errorf("%s MATCH %q = %d, want %d", table, query, got, want)
				}
			}

			assertFTSCount("shops_fts", "bushwick", 1)
			exec(`UPDATE shops SET neighborhood = 'Williamsburg' WHERE id = 's1'`)
			assertFTSCount("shops_fts", "bushwick", 0)
			assertFTSCount("shops_fts", "williamsburg", 1)

			assertFTSCount("roasters_fts", "nordic", 1)
			exec(`UPDATE roasters SET description = 'Precision light roaster' WHERE id = 'r1'`)
			assertFTSCount("roasters_fts", "nordic", 0)
			assertFTSCount("roasters_fts", "precision", 1)

			assertFTSCount("beans_fts", "bergamot", 1)
			exec(`UPDATE beans SET varietal = 'SL28' WHERE id = 'b1'`)
			assertFTSCount("beans_fts", "sl28", 1)

			// Verify reviews_fts privacy invariants: public indexed, private excluded, public->private removed, user_notes never indexed.
			assertFTSCount("reviews_fts", "tokenxyz", 0)
			assertFTSCount("reviews_fts", "roastery", 1)
			exec(`UPDATE shop_reviews SET visibility = 'private' WHERE id = 'sr1'`)
			assertFTSCount("reviews_fts", "roastery", 0)
			exec(`UPDATE shop_reviews SET visibility = 'public' WHERE id = 'sr1'`)
			assertFTSCount("reviews_fts", "roastery", 1)

			// Private bean review must never appear in reviews_fts.
			exec(`INSERT INTO bean_reviews (id, bean_id, user_id, visibility, overall_rating, would_buy_again, body, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				"br1", "b1", "u1", "private", 3, 1, "secretbeanphrase", now, now)
			assertFTSCount("reviews_fts", "secretbeanphrase", 0)
			exec(`UPDATE bean_reviews SET visibility = 'public' WHERE id = 'br1'`)
			assertFTSCount("reviews_fts", "secretbeanphrase", 1)
			exec(`DELETE FROM bean_reviews WHERE id = 'br1'`)
			assertFTSCount("reviews_fts", "secretbeanphrase", 0)

			// Deleting user cascades user_notes and shop_reviews (and cleans reviews_fts).
			exec(`DELETE FROM users WHERE id = 'u1'`)
			var noteCount int
			if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM user_notes`).Scan(&noteCount); err != nil {
				t.Fatalf("count user_notes: %v", err)
			}
			if noteCount != 0 {
				t.Errorf("user_notes count after user delete = %d, want 0", noteCount)
			}
			assertFTSCount("reviews_fts", "roastery", 0)

			// Deleting bean and shop cleans their FTS5 entries.
			exec(`DELETE FROM beans WHERE id = 'b1'`)
			assertFTSCount("beans_fts", "bergamot", 0)
			exec(`DELETE FROM shops WHERE id = 's1'`)
			assertFTSCount("shops_fts", "williamsburg", 0)
			exec(`DELETE FROM roasters WHERE id = 'r1'`)
			assertFTSCount("roasters_fts", "precision", 0)
		})
	}
}
