package sqlite

import (
	"context"
	"errors"
	"testing"
	"time"

	"coffeelog/internal/store"
	"coffeelog/migrations"
)

func TestPhotoStoreCRUD(t *testing.T) {
	ctx := context.Background()
	db, err := Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer db.Close()
	if _, err := Migrate(ctx, db, migrations.FS); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	now := time.Date(2026, 12, 31, 2, 30, 0, 0, time.UTC)
	authStore := NewAuthStore(db)
	if err := authStore.BootstrapAdmin(ctx, store.User{
		ID: "u1", Email: "owner@example.com", DisplayName: "Owner", PasswordHash: "h", CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("BootstrapAdmin: %v", err)
	}

	ps := NewPhotoStore(db)
	w, h := 800, 600
	capText := "Morning espresso bar"
	p := store.Photo{
		ID:         "p1",
		UploadedBy: "u1",
		TargetType: "shop",
		TargetID:   "shop-1",
		Category:   "interior",
		Visibility: "public",
		BlobKey:    "originals/p1/p1.jpg",
		ThumbKey:   "thumbs/p1/p1.jpg",
		MIMEType:   "image/jpeg",
		Width:      &w,
		Height:     &h,
		SizeBytes:  12345,
		Caption:    &capText,
		CreatedAt:  now,
	}

	if err := ps.CreatePhoto(ctx, p); err != nil {
		t.Fatalf("CreatePhoto: %v", err)
	}

	got, err := ps.GetPhotoByID(ctx, "p1")
	if err != nil {
		t.Fatalf("GetPhotoByID: %v", err)
	}
	if got.Caption == nil || *got.Caption != capText || got.Width == nil || *got.Width != 800 {
		t.Errorf("unexpected photo: %+v", got)
	}

	list, err := ps.ListPhotosByTarget(ctx, "shop", "shop-1")
	if err != nil || len(list) != 1 {
		t.Fatalf("ListPhotosByTarget len = %d, err = %v", len(list), err)
	}

	if err := ps.DeletePhoto(ctx, "p1"); err != nil {
		t.Fatalf("DeletePhoto: %v", err)
	}
	if err := ps.DeletePhoto(ctx, "p1"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("second DeletePhoto = %v, want ErrNotFound", err)
	}
	if _, err := ps.GetPhotoByID(ctx, "p1"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("GetPhotoByID after delete = %v, want ErrNotFound", err)
	}
}
