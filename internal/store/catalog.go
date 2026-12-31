package store

import (
	"context"
	"time"
)

const (
	RoastLevelLight       = "light"
	RoastLevelMediumLight = "medium_light"
	RoastLevelMedium      = "medium"
	RoastLevelMediumDark  = "medium_dark"
	RoastLevelDark        = "dark"

	RoastStyleFilter   = "filter"
	RoastStyleEspresso = "espresso"
	RoastStyleOmni     = "omni"

	ProcessingWashed    = "washed"
	ProcessingNatural   = "natural"
	ProcessingHoney     = "honey"
	ProcessingAnaerobic = "anaerobic"
	ProcessingCoFerment = "co_ferment"
	ProcessingOther     = "other"

	BeanStatusInStock  = "in_stock"
	BeanStatusSeasonal = "seasonal"
	BeanStatusRetired  = "retired"

	ShopBeanAvailabilityOnBar     = "on_bar"
	ShopBeanAvailabilityRetailBag = "retail_bag"
	ShopBeanAvailabilityBoth      = "both"
	ShopBeanAvailabilityPast      = "past"
)

// Roaster represents a Layer 1 canonical coffee roaster record.
type Roaster struct {
	ID          string    `json:"id"`
	Slug        string    `json:"-"`
	Name        string    `json:"name"`
	City        *string   `json:"city"`
	Region      *string   `json:"region"`
	CountryCode *string   `json:"country_code"`
	WebsiteURL  *string   `json:"website_url"`
	Description *string   `json:"description"`
	Version     int       `json:"version"`
	CreatedBy   *string   `json:"-"`
	UpdatedBy   *string   `json:"-"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// RoasterCursor encodes keyset pagination state for ListRoasters (created_at DESC, id DESC).
type RoasterCursor struct {
	CreatedAt time.Time `json:"t"`
	ID        string    `json:"id"`
}

// RoasterListFilter filters canonical roaster queries.
type RoasterListFilter struct {
	Query string
	Limit int
	After *RoasterCursor
}

// BeanOrigin represents one origin component of a bean (one-to-many for blends).
type BeanOrigin struct {
	Country            string  `json:"country"`
	Region             *string `json:"region"`
	FarmOrProducer     *string `json:"farm_or_producer"`
	ElevationMetersMin *int    `json:"elevation_meters_min"`
	ElevationMetersMax *int    `json:"elevation_meters_max"`
	Percentage         *int    `json:"percentage"`
}

// Bean represents a Layer 1 canonical specific bean/roast release.
type Bean struct {
	ID                  string       `json:"id"`
	RoasterID           string       `json:"roaster_id"`
	RoasterName         string       `json:"roaster_name,omitempty"`
	Slug                string       `json:"-"`
	Name                string       `json:"name"`
	RoastLevel          *string      `json:"roast_level"`
	RoastStyle          *string      `json:"roast_style"`
	ProcessingMethod    *string      `json:"processing_method"`
	Varietal            *string      `json:"varietal"`
	IsBlend             bool         `json:"is_blend"`
	IsDecaf             bool         `json:"is_decaf"`
	DecafMethod         *string      `json:"decaf_method"`
	RoasterTastingNotes []string     `json:"roaster_tasting_notes"`
	Origins             []BeanOrigin `json:"origins"`
	Status              string       `json:"status"`
	Description         *string      `json:"description"`
	Version             int          `json:"version"`
	CreatedBy           *string      `json:"-"`
	UpdatedBy           *string      `json:"-"`
	CreatedAt           time.Time    `json:"created_at"`
	UpdatedAt           time.Time    `json:"updated_at"`
}

// BeanCursor encodes keyset pagination state for ListBeans (created_at DESC, id DESC).
type BeanCursor struct {
	CreatedAt time.Time `json:"t"`
	ID        string    `json:"id"`
}

// BeanListFilter filters canonical bean catalog queries.
type BeanListFilter struct {
	RoasterID        *string
	RoastLevel       *string
	RoastStyle       *string
	ProcessingMethod *string
	Status           *string
	IsDecaf          *bool
	IsBlend          *bool
	OriginCountry    *string
	TastingNote      *string
	Query            string
	Limit            int
	After            *BeanCursor
}

// ShopBean links a canonical shop to a canonical bean carried or served there.
type ShopBean struct {
	ShopID          string     `json:"shop_id"`
	BeanID          string     `json:"bean_id"`
	Availability    string     `json:"availability"`
	BagSizeGrams    *int       `json:"bag_size_grams"`
	BagPriceCents   *int       `json:"bag_price_cents"`
	Currency        *string    `json:"currency"`
	LastConfirmedAt *time.Time `json:"last_confirmed_at"`
	Bean            *Bean      `json:"bean,omitempty"`
	ShopName        string     `json:"shop_name,omitempty"`
	ShopCity        *string    `json:"shop_city,omitempty"`
}

// CatalogStore isolates Layer 1 roasters, beans, origins, and shop-bean links.
type CatalogStore interface {
	CreateRoaster(ctx context.Context, roaster Roaster, actorID string, changeSummary *string) (*Roaster, error)
	GetRoasterByID(ctx context.Context, id string) (*Roaster, error)
	ListRoasters(ctx context.Context, filter RoasterListFilter) ([]Roaster, *RoasterCursor, error)
	UpdateRoaster(ctx context.Context, expectedVersion int, roaster Roaster, actorID string, changeSummary *string) (*Roaster, error)

	CreateBean(ctx context.Context, bean Bean, actorID string, changeSummary *string) (*Bean, error)
	GetBeanByID(ctx context.Context, id string) (*Bean, error)
	ListBeans(ctx context.Context, filter BeanListFilter) ([]Bean, *BeanCursor, error)
	UpdateBean(ctx context.Context, expectedVersion int, bean Bean, actorID string, changeSummary *string) (*Bean, error)

	ListShopBeans(ctx context.Context, shopID string) ([]ShopBean, error)
	ListBeanShops(ctx context.Context, beanID string) ([]ShopBean, error)
	UpsertShopBean(ctx context.Context, link ShopBean, actorID string, now time.Time) (*ShopBean, error)
	DeleteShopBean(ctx context.Context, shopID, beanID string) error
}
