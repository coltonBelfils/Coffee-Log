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
	AuthorDisplayName   string    `json:"author_display_name"`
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
	Atmosphere     CoarseCounts `json:"atmosphere"`
	SeatingComfort CoarseCounts `json:"seating_comfort"`
	Workability    CoarseCounts `json:"workability"`
	Service        CoarseCounts `json:"service"`
	Value          CoarseCounts `json:"value"`
	FoodAndMenu    CoarseCounts `json:"food_and_menu"`
	WouldReturn         BinaryCounts `json:"would_return"`
	WorthADetour        BinaryCounts `json:"worth_a_detour"`
	NoiseLevel          CoarseCounts `json:"noise_level"`
	SeatingAvailability CoarseCounts `json:"seating_availability"`
	WifiReliability     CoarseCounts `json:"wifi_reliability"`

	// ObservationsByTimeOfDay is nil when the shop's timezone cannot be resolved.
	ObservationsByTimeOfDay *ObservationsByTimeOfDay `json:"observations_by_time_of_day"`
}

// ObservationSummary aggregates what public visits observed in one part of the day.
// VisitCount counts only visits that recorded at least one observation.
type ObservationSummary struct {
	VisitCount          int          `json:"visit_count"`
	NoiseLevel          CoarseCounts `json:"noise_level"`
	SeatingAvailability CoarseCounts `json:"seating_availability"`
	WifiReliability     CoarseCounts `json:"wifi_reliability"`
}

// ObservationsByTimeOfDay splits visit observations by the shop's local time:
// morning 05:00-11:59, afternoon 12:00-16:59, evening 17:00-04:59.
type ObservationsByTimeOfDay struct {
	Morning   ObservationSummary `json:"morning"`
	Afternoon ObservationSummary `json:"afternoon"`
	Evening   ObservationSummary `json:"evening"`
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

// BeanReview represents a Layer 2 living review and brew log for a specific bean/roast.
type BeanReview struct {
	ID                   string    `json:"id"`
	BeanID               string    `json:"bean_id"`
	UserID               string    `json:"user_id"`
	AuthorDisplayName    string    `json:"author_display_name"`
	Visibility           string    `json:"visibility"`
	OverallRating        *int      `json:"overall_rating"`
	WouldBuyAgain        *bool     `json:"would_buy_again"`
	SensoryAcidity       *int      `json:"sensory_acidity"`
	SensorySweetness     *int      `json:"sensory_sweetness"`
	SensoryBody          *int      `json:"sensory_body"`
	SensoryClarity       *int      `json:"sensory_clarity"`
	PersonalTastingNotes []string  `json:"personal_tasting_notes"`
	BrewMethod           *string   `json:"brew_method"`
	RecipeNotes          *string   `json:"recipe_notes"`
	PurchasedAtShopID    *string   `json:"purchased_at_shop_id"`
	RoastDate            *string   `json:"roast_date"`
	Body                 *string   `json:"body"`
	Version              int       `json:"version"`
	CreatedAt            time.Time `json:"created_at"`
	UpdatedAt            time.Time `json:"updated_at"`
}

// BeanReviewSummary aggregates public bean reviews (nulls and private rows excluded).
type BeanReviewSummary struct {
	ReviewCount      int          `json:"review_count"`
	OverallRating    CoarseCounts `json:"overall_rating"`
	WouldBuyAgain    BinaryCounts `json:"would_buy_again"`
	SensoryAcidity   CoarseCounts `json:"sensory_acidity"`
	SensorySweetness CoarseCounts `json:"sensory_sweetness"`
	SensoryBody      CoarseCounts `json:"sensory_body"`
	SensoryClarity   CoarseCounts `json:"sensory_clarity"`
}

// MenuItemReview represents a Layer 2 living review for a specific menu offering.
type MenuItemReview struct {
	ID                string    `json:"id"`
	MenuItemID        string    `json:"menu_item_id"`
	UserID            string    `json:"user_id"`
	AuthorDisplayName string    `json:"author_display_name"`
	Visibility        string    `json:"visibility"`
	Rating            *int      `json:"rating"`
	WouldOrderAgain   *bool     `json:"would_order_again"`
	Body              *string   `json:"body"`
	Version           int       `json:"version"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}

// MenuItemReviewSummary aggregates public menu item reviews (nulls and private rows excluded).
type MenuItemReviewSummary struct {
	ReviewCount     int          `json:"review_count"`
	Rating          CoarseCounts `json:"rating"`
	WouldOrderAgain BinaryCounts `json:"would_order_again"`
}

// ReviewStore isolates Layer 2 shop, bean, and menu item review persistence and summaries.
type ReviewStore interface {
	UpsertShopReview(ctx context.Context, review *ShopReview) (*ShopReview, error)
	GetShopReviewByUser(ctx context.Context, shopID, userID string) (*ShopReview, error)
	ListVisibleShopReviews(ctx context.Context, shopID, viewerUserID string, limit int, cursor *ShopReviewCursor) ([]ShopReview, *ShopReviewCursor, error)
	DeleteShopReview(ctx context.Context, shopID, userID string) error
	GetShopReviewSummary(ctx context.Context, shopID string) (ShopReviewSummary, error)

	UpsertBeanReview(ctx context.Context, review *BeanReview) (*BeanReview, error)
	GetBeanReviewByUser(ctx context.Context, beanID, userID string) (*BeanReview, error)
	ListVisibleBeanReviews(ctx context.Context, beanID, viewerUserID string, limit int, cursor *ShopReviewCursor) ([]BeanReview, *ShopReviewCursor, error)
	DeleteBeanReview(ctx context.Context, beanID, userID string) error
	GetBeanReviewSummary(ctx context.Context, beanID string) (BeanReviewSummary, error)

	UpsertMenuItemReview(ctx context.Context, review *MenuItemReview) (*MenuItemReview, error)
	GetMenuItemReviewByUser(ctx context.Context, menuItemID, userID string) (*MenuItemReview, error)
	ListVisibleMenuItemReviews(ctx context.Context, menuItemID, viewerUserID string, limit int, cursor *ShopReviewCursor) ([]MenuItemReview, *ShopReviewCursor, error)
	DeleteMenuItemReview(ctx context.Context, menuItemID, userID string) error
	GetMenuItemReviewSummary(ctx context.Context, menuItemID string) (MenuItemReviewSummary, error)
	GetMenuItemReviewSummariesByShop(ctx context.Context, shopID string) (map[string]MenuItemReviewSummary, error)
	GetUserMenuItemReviewsByShop(ctx context.Context, shopID, userID string) (map[string]MenuItemReview, error)
}
