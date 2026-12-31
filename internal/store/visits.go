package store

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"time"
)

const (
	StayDurationGrabAndGo = "grab_and_go"
	StayDurationShort     = "short"
	StayDurationExtended  = "extended"
)

// Visit represents a Layer 2 timestamped check-in at a shop with time-of-day observations.
type Visit struct {
	ID                  string    `json:"id"`
	ShopID              string    `json:"shop_id"`
	ShopName            string    `json:"shop_name,omitempty"`
	ShopTimezone        *string   `json:"shop_timezone,omitempty"`
	UserID              string    `json:"user_id"`
	AuthorDisplayName   string    `json:"author_display_name"`
	VisitedAt           time.Time `json:"visited_at"`
	StayDuration        *string   `json:"stay_duration"`
	WhatOrdered         *string   `json:"what_ordered"`
	NoiseLevel          *int      `json:"noise_level"`
	SeatingAvailability *int      `json:"seating_availability"`
	WifiReliability     *int      `json:"wifi_reliability"`
	Note                *string   `json:"note"`
	Visibility          string    `json:"visibility"`
	CreatedAt           time.Time `json:"created_at"`
	UpdatedAt           time.Time `json:"updated_at"`
}

// VisitCursor encodes keyset pagination state (visited_at DESC, id DESC).
type VisitCursor struct {
	VisitedAt time.Time `json:"t"`
	ID        string    `json:"id"`
}

// EncodeVisitCursor encodes a visit cursor as base64url JSON.
func EncodeVisitCursor(c *VisitCursor) string {
	if c == nil {
		return ""
	}
	b, err := json.Marshal(c)
	if err != nil {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

// DecodeVisitCursor decodes a base64url JSON visit cursor.
func DecodeVisitCursor(raw string) (*VisitCursor, error) {
	if raw == "" {
		return nil, nil
	}
	b, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return nil, fmt.Errorf("invalid cursor encoding: %w", err)
	}
	var c VisitCursor
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, fmt.Errorf("invalid cursor payload: %w", err)
	}
	if c.ID == "" || c.VisitedAt.IsZero() {
		return nil, fmt.Errorf("incomplete cursor")
	}
	return &c, nil
}

// VisitStore isolates Layer 2 timestamped shop visit persistence.
type VisitStore interface {
	CreateVisit(ctx context.Context, visit Visit) (*Visit, error)
	GetVisitByID(ctx context.Context, visitID string) (*Visit, error)
	ListShopVisits(ctx context.Context, shopID, viewerUserID string, limit int, cursor *VisitCursor) ([]Visit, *VisitCursor, error)
	ListUserVisits(ctx context.Context, userID string, limit int, cursor *VisitCursor) ([]Visit, *VisitCursor, error)
	UpdateVisit(ctx context.Context, visit Visit) (*Visit, error)
	DeleteVisit(ctx context.Context, visitID string) error
}
