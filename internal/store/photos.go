package store

import (
	"context"
	"time"
)

// Photo stores metadata for an image whose binary bytes live in BlobStore.
type Photo struct {
	ID         string
	UploadedBy string
	TargetType string
	TargetID   string
	Category   string
	Visibility string
	BlobKey    string
	ThumbKey   string
	MIMEType   string
	Width      *int
	Height     *int
	SizeBytes  int64
	Caption    *string
	CreatedAt  time.Time
}

// PhotoStore isolates photo metadata persistence.
type PhotoStore interface {
	CreatePhoto(ctx context.Context, photo Photo) error
	GetPhotoByID(ctx context.Context, id string) (*Photo, error)
	ListPhotosByTarget(ctx context.Context, targetType, targetID string) ([]Photo, error)
	DeletePhoto(ctx context.Context, id string) error
}
