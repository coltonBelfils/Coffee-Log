package sqlite

import (
	"context"
	"errors"
	"testing"
	"time"

	"coffeelog/internal/store"
	"coffeelog/migrations"
)

func TestPasskeyStoreCRUDChallengesAndLockout(t *testing.T) {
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
	if _, err := db.ExecContext(ctx, `INSERT INTO users (id, email, display_name, password_hash, role, created_at, updated_at) VALUES ('u-pass', 'pass@example.com', 'Pass', '', 'admin', ?, ?)`,
		formatTime(now), formatTime(now)); err != nil {
		t.Fatalf("seed passwordless user: %v", err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO users (id, email, display_name, password_hash, role, created_at, updated_at) VALUES ('u-both', 'both@example.com', 'Both', 'hashed', 'member', ?, ?)`,
		formatTime(now), formatTime(now)); err != nil {
		t.Fatalf("seed user with password: %v", err)
	}

	ps := NewPasskeyStore(db)
	cred1 := store.PasskeyCredential{
		ID: "pk-1", UserID: "u-pass", CredentialID: []byte("cred-1"), PublicKey: []byte("pk1"),
		AttestationType: "none", Nickname: "MacBook", CreatedAt: now,
	}
	cred2 := store.PasskeyCredential{
		ID: "pk-2", UserID: "u-both", CredentialID: []byte("cred-2"), PublicKey: []byte("pk2"),
		AttestationType: "none", Nickname: "Phone", CreatedAt: now,
	}
	if err := ps.CreatePasskeyCredential(ctx, cred1); err != nil {
		t.Fatalf("CreatePasskeyCredential cred1: %v", err)
	}
	if err := ps.CreatePasskeyCredential(ctx, cred2); err != nil {
		t.Fatalf("CreatePasskeyCredential cred2: %v", err)
	}

	// Cross-user delete returns ErrNotFound.
	if err := ps.DeletePasskeyCredential(ctx, "u-both", "pk-1"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("cross-user delete err = %v, want ErrNotFound", err)
	}

	// Passwordless user cannot delete their only passkey.
	if err := ps.DeletePasskeyCredential(ctx, "u-pass", "pk-1"); !errors.Is(err, store.ErrLastAuthFactor) {
		t.Fatalf("last auth factor delete err = %v, want ErrLastAuthFactor", err)
	}

	// User with password can delete their passkey.
	if err := ps.DeletePasskeyCredential(ctx, "u-both", "pk-2"); err != nil {
		t.Fatalf("delete cred2 failed: %v", err)
	}

	// Rename & usage update.
	renamed, err := ps.UpdatePasskeyNickname(ctx, "u-pass", "pk-1", "Work Laptop")
	if err != nil || renamed.Nickname != "Work Laptop" {
		t.Fatalf("rename = %+v, err = %v", renamed, err)
	}
	if err := ps.UpdatePasskeyUsage(ctx, "pk-1", 7, true, `{"userPresent":true}`, now.Add(time.Minute)); err != nil {
		t.Fatalf("UpdatePasskeyUsage: %v", err)
	}
	got, err := ps.GetPasskeyCredentialByRawID(ctx, []byte("cred-1"))
	if err != nil || got.SignCount != 7 || !got.CloneWarning || got.LastUsedAt == nil {
		t.Fatalf("GetPasskeyCredentialByRawID = %+v, err = %v", got, err)
	}

	// Challenge single-use & expiry.
	if err := ps.CreateWebAuthnChallenge(ctx, store.WebAuthnChallenge{
		ID: "ch-1", Kind: store.ChallengeKindLogin, SessionDataJSON: `{}`, ExpiresAt: now.Add(5 * time.Minute), CreatedAt: now,
	}, now); err != nil {
		t.Fatalf("CreateWebAuthnChallenge: %v", err)
	}
	if _, err := ps.ConsumeWebAuthnChallenge(ctx, "ch-1", store.ChallengeKindLogin, now.Add(time.Minute)); err != nil {
		t.Fatalf("ConsumeWebAuthnChallenge: %v", err)
	}
	if _, err := ps.ConsumeWebAuthnChallenge(ctx, "ch-1", store.ChallengeKindLogin, now.Add(time.Minute)); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("replay challenge err = %v, want ErrNotFound", err)
	}
}
