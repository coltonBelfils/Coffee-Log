package sqlite

import (
	"context"
	"errors"
	"testing"
	"time"

	"coffeelog/internal/store"
	"coffeelog/migrations"
)

func openMigratedTestDB(t *testing.T) *AuthStore {
	t.Helper()
	ctx := context.Background()
	db, err := Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("Open(:memory:) failed: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := Migrate(ctx, db, migrations.FS); err != nil {
		t.Fatalf("Migrate failed: %v", err)
	}
	return NewAuthStore(db)
}

func TestAuthStoreBootstrapAndUsers(t *testing.T) {
	ctx := context.Background()
	s := openMigratedTestDB(t)
	now := time.Date(2026, 12, 31, 2, 0, 0, 0, time.UTC)

	cnt, err := s.CountUsers(ctx)
	if err != nil || cnt != 0 {
		t.Fatalf("CountUsers = %d, %v; want 0, nil", cnt, err)
	}

	admin := store.User{
		ID:           "u-admin",
		Email:        "owner@example.com",
		DisplayName:  "Owner",
		PasswordHash: "hashed",
		Role:         store.RoleAdmin,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if err := s.BootstrapAdmin(ctx, admin); err != nil {
		t.Fatalf("BootstrapAdmin failed: %v", err)
	}
	if err := s.BootstrapAdmin(ctx, store.User{
		ID:           "u-second",
		Email:        "second@example.com",
		DisplayName:  "Second",
		PasswordHash: "hashed",
		CreatedAt:    now,
		UpdatedAt:    now,
	}); !errors.Is(err, store.ErrBootstrapClosed) {
		t.Fatalf("second BootstrapAdmin error = %v, want ErrBootstrapClosed", err)
	}

	got, err := s.GetUserByEmail(ctx, "OWNER@EXAMPLE.COM")
	if err != nil {
		t.Fatalf("GetUserByEmail case-insensitive failed: %v", err)
	}
	if got.ID != admin.ID || got.Role != store.RoleAdmin {
		t.Errorf("unexpected user: %+v", got)
	}
}

func TestAuthStoreInvites(t *testing.T) {
	ctx := context.Background()
	s := openMigratedTestDB(t)
	now := time.Date(2026, 12, 31, 2, 0, 0, 0, time.UTC)

	if err := s.BootstrapAdmin(ctx, store.User{
		ID:           "u-admin",
		Email:        "owner@example.com",
		DisplayName:  "Owner",
		PasswordHash: "hashed",
		CreatedAt:    now,
		UpdatedAt:    now,
	}); err != nil {
		t.Fatalf("BootstrapAdmin failed: %v", err)
	}

	label := "friend"
	if err := s.CreateInvite(ctx, store.Invite{
		ID:        "inv-1",
		CodeHash:  "hash-valid",
		Label:     &label,
		CreatedBy: "u-admin",
		MaxUses:   1,
		ExpiresAt: now.Add(time.Hour),
		CreatedAt: now,
	}); err != nil {
		t.Fatalf("CreateInvite failed: %v", err)
	}
	if err := s.CreateInvite(ctx, store.Invite{
		ID:        "inv-exp",
		CodeHash:  "hash-expired",
		CreatedBy: "u-admin",
		MaxUses:   1,
		ExpiresAt: now.Add(-time.Minute),
		CreatedAt: now,
	}); err != nil {
		t.Fatalf("CreateInvite expired failed: %v", err)
	}

	// Expired invite rejected.
	if err := s.RegisterWithInvite(ctx, "hash-expired", now, store.User{
		ID: "u-m0", Email: "m0@example.com", DisplayName: "M0", PasswordHash: "h", CreatedAt: now, UpdatedAt: now,
	}); !errors.Is(err, store.ErrInvalidInvite) {
		t.Fatalf("expired invite error = %v, want ErrInvalidInvite", err)
	}

	// Duplicate email rejected without consuming invite.
	if err := s.RegisterWithInvite(ctx, "hash-valid", now, store.User{
		ID: "u-dup", Email: "owner@example.com", DisplayName: "Dup", PasswordHash: "h", CreatedAt: now, UpdatedAt: now,
	}); !errors.Is(err, store.ErrConflict) {
		t.Fatalf("duplicate email error = %v, want ErrConflict", err)
	}

	// Valid invite succeeds and marks role member.
	if err := s.RegisterWithInvite(ctx, "hash-valid", now, store.User{
		ID: "u-m1", Email: "member@example.com", DisplayName: "Member", PasswordHash: "h", CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("RegisterWithInvite failed: %v", err)
	}
	member, err := s.GetUserByID(ctx, "u-m1")
	if err != nil || member.Role != store.RoleMember {
		t.Fatalf("member = %+v, err = %v", member, err)
	}

	// Reusing single-use invite fails.
	if err := s.RegisterWithInvite(ctx, "hash-valid", now, store.User{
		ID: "u-m2", Email: "member2@example.com", DisplayName: "Member2", PasswordHash: "h", CreatedAt: now, UpdatedAt: now,
	}); !errors.Is(err, store.ErrInvalidInvite) {
		t.Fatalf("exhausted invite error = %v, want ErrInvalidInvite", err)
	}

	invites, err := s.ListInvites(ctx)
	if err != nil || len(invites) != 2 {
		t.Fatalf("ListInvites len = %d, err = %v", len(invites), err)
	}
}

func TestAuthStoreSessionsAndRefreshRotation(t *testing.T) {
	ctx := context.Background()
	s := openMigratedTestDB(t)
	now := time.Date(2026, 12, 31, 2, 0, 0, 0, time.UTC)

	if err := s.BootstrapAdmin(ctx, store.User{
		ID: "u-admin", Email: "owner@example.com", DisplayName: "Owner", PasswordHash: "h", CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("BootstrapAdmin failed: %v", err)
	}

	// Session lifecycle.
	if err := s.CreateSession(ctx, store.Session{
		ID: "sess-1", UserID: "u-admin", TokenHash: "s-hash", ExpiresAt: now.Add(time.Hour), CreatedAt: now, LastSeenAt: now, UserAgent: "test",
	}); err != nil {
		t.Fatalf("CreateSession failed: %v", err)
	}
	sess, err := s.GetSessionByTokenHash(ctx, "s-hash")
	if err != nil || sess.UserID != "u-admin" {
		t.Fatalf("GetSessionByTokenHash = %+v, err = %v", sess, err)
	}
	if err := s.TouchSession(ctx, "sess-1", now.Add(time.Minute)); err != nil {
		t.Fatalf("TouchSession failed: %v", err)
	}
	if err := s.DeleteSessionByTokenHash(ctx, "s-hash"); err != nil {
		t.Fatalf("DeleteSessionByTokenHash failed: %v", err)
	}
	if _, err := s.GetSessionByTokenHash(ctx, "s-hash"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("deleted session err = %v, want ErrNotFound", err)
	}

	// Refresh rotation + reuse kills whole family.
	if err := s.CreateRefreshToken(ctx, store.RefreshToken{
		ID: "rt-1", UserID: "u-admin", FamilyID: "fam-1", TokenHash: "rt-h1", ExpiresAt: now.Add(time.Hour), CreatedAt: now, DeviceName: "ios",
	}); err != nil {
		t.Fatalf("CreateRefreshToken failed: %v", err)
	}
	user, err := s.RotateRefreshToken(ctx, "rt-h1", store.RefreshToken{
		ID: "rt-2", TokenHash: "rt-h2", ExpiresAt: now.Add(2 * time.Hour),
	}, now.Add(time.Minute))
	if err != nil || user.ID != "u-admin" {
		t.Fatalf("RotateRefreshToken = %+v, err = %v", user, err)
	}

	// Replaying rt-h1 must return ErrTokenReused and revoke rt-h2.
	if _, err := s.RotateRefreshToken(ctx, "rt-h1", store.RefreshToken{
		ID: "rt-3", TokenHash: "rt-h3", ExpiresAt: now.Add(3 * time.Hour),
	}, now.Add(2*time.Minute)); !errors.Is(err, store.ErrTokenReused) {
		t.Fatalf("replay err = %v, want ErrTokenReused", err)
	}
	if _, err := s.RotateRefreshToken(ctx, "rt-h2", store.RefreshToken{
		ID: "rt-4", TokenHash: "rt-h4", ExpiresAt: now.Add(4 * time.Hour),
	}, now.Add(3*time.Minute)); !errors.Is(err, store.ErrTokenReused) {
		t.Fatalf("revoked family descendant err = %v, want ErrTokenReused", err)
	}
}
