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

func TestNoteStoreIsolationAndConcurrency(t *testing.T) {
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
	shop, _ := ss.CreateShop(ctx, store.Shop{
		ID: id.MustNew(), Name: "Proud Mary", Status: store.ShopStatusOpen,
		Timezone: "UTC", Version: 1, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}, "u1", nil)

	ns := sqlite.NewNoteStore(db)

	// Missing target returns ErrNotFound.
	if _, err := ns.GetUserNote(ctx, "u1", store.NoteTargetShop, "missing"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("missing target err = %v, want ErrNotFound", err)
	}

	// Expected version > 0 on nonexistent note -> ErrConflict.
	if _, err := ns.UpsertUserNote(ctx, "u1", store.NoteTargetShop, shop.ID, "hi", intp(1)); !errors.Is(err, store.ErrConflict) {
		t.Fatalf("expected ErrConflict creating note with version=1, got %v", err)
	}

	// u1 creates v1.
	n1, err := ns.UpsertUserNote(ctx, "u1", store.NoteTargetShop, shop.ID, "Ask for Geisha pour-over", nil)
	if err != nil || n1.Version != 1 {
		t.Fatalf("create note: n=%+v err=%v", n1, err)
	}

	// Updating without expected version or stale version -> ErrConflict.
	if _, err := ns.UpsertUserNote(ctx, "u1", store.NoteTargetShop, shop.ID, "overwrite", nil); !errors.Is(err, store.ErrConflict) {
		t.Fatalf("nil expectedVersion on existing note err = %v, want ErrConflict", err)
	}
	n2, err := ns.UpsertUserNote(ctx, "u1", store.NoteTargetShop, shop.ID, "Bring cash for tips", intp(1))
	if err != nil || n2.Version != 2 {
		t.Fatalf("update note v2: n=%+v err=%v", n2, err)
	}
	if _, err := ns.UpsertUserNote(ctx, "u1", store.NoteTargetShop, shop.ID, "stale", intp(1)); !errors.Is(err, store.ErrConflict) {
		t.Fatalf("stale version err = %v, want ErrConflict", err)
	}

	// u2 cannot see or delete u1's note, and creating u2's note stays isolated.
	if _, err := ns.GetUserNote(ctx, "u2", store.NoteTargetShop, shop.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("u2 read u1 note err = %v, want ErrNotFound", err)
	}
	if err := ns.DeleteUserNote(ctx, "u2", store.NoteTargetShop, shop.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("u2 delete u1 note err = %v, want ErrNotFound", err)
	}
	u2Note, err := ns.UpsertUserNote(ctx, "u2", store.NoteTargetShop, shop.ID, "My own private note", nil)
	if err != nil || u2Note.Version != 1 {
		t.Fatalf("u2 create own note: n=%+v err=%v", u2Note, err)
	}
	u1Again, err := ns.GetUserNote(ctx, "u1", store.NoteTargetShop, shop.ID)
	if err != nil || u1Again.Body != "Bring cash for tips" {
		t.Fatalf("u1 note mutated by u2: %+v err=%v", u1Again, err)
	}
}
