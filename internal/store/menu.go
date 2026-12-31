package store

import (
	"context"
	"time"
)

const (
	MenuAvailabilityPermanent    = "permanent"
	MenuAvailabilitySeasonal     = "seasonal"
	MenuAvailabilityDiscontinued = "discontinued"
)

// MenuItem represents a Layer 1 canonical menu offering at a shop.
type MenuItem struct {
	ID           string    `json:"id"`
	ShopID       string    `json:"shop_id"`
	BeanID       *string   `json:"bean_id"`
	BeanName     *string   `json:"bean_name,omitempty"`
	Category     string    `json:"category"`
	Name         string    `json:"name"`
	Description  *string   `json:"description"`
	PriceCents   *int      `json:"price_cents"`
	Currency     *string   `json:"currency"`
	Availability string    `json:"availability"`
	Version      int       `json:"version"`
	CreatedBy    *string   `json:"-"`
	UpdatedBy    *string   `json:"-"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// MenuStore isolates Layer 1 menu item persistence and revision logging.
type MenuStore interface {
	CreateMenuItem(ctx context.Context, item MenuItem, actorID string, changeSummary *string) (*MenuItem, error)
	GetMenuItemByID(ctx context.Context, itemID string) (*MenuItem, error)
	ListShopMenuItems(ctx context.Context, shopID string) ([]MenuItem, error)
	UpdateMenuItem(ctx context.Context, expectedVersion int, item MenuItem, actorID string, changeSummary *string) (*MenuItem, error)
	DeleteMenuItem(ctx context.Context, itemID string) error
}
