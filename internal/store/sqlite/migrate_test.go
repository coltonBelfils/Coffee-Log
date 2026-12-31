package sqlite

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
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
