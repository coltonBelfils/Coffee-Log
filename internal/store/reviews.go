package store

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"time"
)

const (
	VisibilityPublic  = "public"
	VisibilityPrivate = "private"
)

// ShopReview represents a Layer 2 living review of a coffee shop by one user.
// All ratings are nullable (nil = Not yet rated). Binary verdicts use false/nil/true;
// coarse ratings use 1/2/3/nil.
type ShopReview struct {
	ID                  string    `json:"id"`
	ShopID              string    `json:"shop_id"`
	UserID              string    `json:"user_id"`
	Visibility          string    `json:"visibility"`
	OverallRating       *int      `json:"overall_rating"`
	CoffeeQuality       *int      `json:"coffee_quality"`
	WouldReturn         *bool     `json:"would_return"`
	WorthADetour        *bool     `json:"worth_a_detour"`
	Atmosphere          *int      `json:"atmosphere"`
	SeatingComfort      *int      `json:"seating_comfort"`
	Workability         *int      `json:"workability"`
	Service             *int      `json:"service"`
	Value               *int      `json:"value"`
	FoodAndMenu         *int      `json:"food_and_menu"`
	NoiseLevel          *int      `json:"noise_level"`
	SeatingAvailability *int      `json:"seating_availability"`
	WifiReliability     *int      `json:"wifi_reliability"`
	Body                *string   `json:"body"`
	Pros                *string   `json:"pros"`
	Cons                *string   `json:"cons"`
	Version             int       `json:"version"`
	CreatedAt           time.Time `json:"created_at"`
	UpdatedAt           time.Time `json:"updated_at"`
}

// BinaryCounts aggregates non-null binary verdicts (false = negative, true = positive).
type BinaryCounts struct {
	Negative int `json:"negative"`
	Positive int `json:"positive"`
}

// CoarseCounts aggregates non-null 3-level coarse ratings (1 = low, 2 = medium, 3 = high).
type CoarseCounts struct {
	Low    int `json:"low"`
	Medium int `json:"medium"`
	High   int `json:"high"`
}

// ShopReviewSummary aggregates public review and visit distributions for a shop.
// Null (unrated) values and private rows are strictly excluded.
type ShopReviewSummary struct {
	ReviewCount         int          `json:"review_count"`
	VisitCount          int          `json:"visit_count"`
	OverallRating       CoarseCounts `json:"overall_rating"`
	CoffeeQuality       CoarseCounts `json:"coffee_quality"`
	WouldReturn         BinaryCounts `json:"would_return"`
	WorthADetour        BinaryCounts `json:"worth_a_detour"`
	NoiseLevel          CoarseCounts `json:"noise_level"`
	SeatingAvailability CoarseCounts `json:"seating_availability"`
	WifiReliability     CoarseCounts `json:"wifi_reliability"`
}

// ShopReviewCursor encodes keyset pagination state for ListVisibleShopReviews (updated_at DESC, id DESC).
type ShopReviewCursor struct {
	UpdatedAt time.Time `json:"t"`
	ID        string    `json:"id"`
}

// EncodeShopReviewCursor encodes a pagination cursor as base64url JSON.
func EncodeShopReviewCursor(c *ShopReviewCursor) string {
	if c == nil {
		return ""
	}
	b, err := json.Marshal(c)
	if err != nil {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

// DecodeShopReviewCursor decodes a base64url JSON pagination cursor.
func DecodeShopReviewCursor(raw string) (*ShopReviewCursor, error) {
	if raw == "" {
		return nil, nil
	}
	b, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return nil, fmt.Errorf("invalid cursor encoding: %w", err)
	}
	var c ShopReviewCursor
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, fmt.Errorf("invalid cursor payload: %w", err)
	}
	if c.ID == "" || c.UpdatedAt.IsZero() {
		return nil, fmt.Errorf("incomplete cursor")
	}
	return &c, nil
}

// ReviewStore isolates Layer 2 shop review persistence and summary aggregation.
type ReviewStore interface {
	UpsertShopReview(ctx context.Context, review *ShopReview) (*ShopReview, error)
	GetShopReviewByUser(ctx context.Context, shopID, userID string) (*ShopReview, error)
	ListVisibleShopReviews(ctx context.Context, shopID, viewerUserID string, limit int, cursor *ShopReviewCursor) ([]ShopReview, *ShopReviewCursor, error)
	DeleteShopReview(ctx context.Context, shopID, userID string) error
	GetShopReviewSummary(ctx context.Context, shopID string) (ShopReviewSummary, error)
}
