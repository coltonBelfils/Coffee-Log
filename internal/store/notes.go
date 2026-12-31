package store

import (
	"context"
	"time"
)

const (
	NoteTargetShop     = EntityShop
	NoteTargetRoaster  = EntityRoaster
	NoteTargetBean     = EntityBean
	NoteTargetMenuItem = EntityMenuItem
)

// UserNote represents a Layer 3 strictly private personal reference note.
// Intentionally has NO Visibility field — notes are always strictly owner-only.
type UserNote struct {
	ID         string    `json:"id"`
	TargetType string    `json:"target_type"`
	TargetID   string    `json:"target_id"`
	Body       string    `json:"body"`
	Version    int       `json:"version"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// NoteStore isolates owner-scoped Layer 3 personal note persistence.
type NoteStore interface {
	GetUserNote(ctx context.Context, userID, targetType, targetID string) (*UserNote, error)
	UpsertUserNote(ctx context.Context, userID, targetType, targetID, body string, expectedVersion *int) (*UserNote, error)
	DeleteUserNote(ctx context.Context, userID, targetType, targetID string) error
}
