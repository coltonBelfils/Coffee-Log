package store

import (
	"context"
	"encoding/json"
	"time"
)

const (
	ShopStatusOpen              = "open"
	ShopStatusTemporarilyClosed = "temporarily_closed"
	ShopStatusPermanentlyClosed = "permanently_closed"
	ShopStatusOpeningSoon       = "opening_soon"

	StayFormatGrabAndGo   = "grab_and_go"
	StayFormatQuickStop    = "quick_stop"
	StayFormatExtendedStay = "extended_stay"
)

// ShopHoursInterval represents one weekly operating window in the shop's local timezone.
// DayOfWeek uses 0 = Sunday .. 6 = Saturday. CloseMinute may exceed 1440 for overnight spans.
type ShopHoursInterval struct {
	DayOfWeek   int `json:"day_of_week"`
	OpenMinute  int `json:"open_minute"`
	CloseMinute int `json:"close_minute"`
}

// ShopExternalRef links a shop to an external place provider (Nominatim, Google Places).
type ShopExternalRef struct {
	Provider   string    `json:"provider"`
	ExternalID string    `json:"external_id"`
	FetchedAt  time.Time `json:"fetched_at"`
}

// ShopFacts stores strictly observable canonical shop attributes (no vibe tags or subjective noise/crowdedness).
type ShopFacts struct {
	HasIndoorSeating     *bool    `json:"has_indoor_seating"`
	HasOutdoorSeating    *bool    `json:"has_outdoor_seating"`
	SeatingTypes         []string `json:"seating_types"`
	OutletAccess         *string  `json:"outlet_access"`
	HasWifi              *bool    `json:"has_wifi"`
	LaptopPolicy         *string  `json:"laptop_policy"`
	HasRestroom          *bool    `json:"has_restroom"`
	WheelchairAccessible *bool    `json:"wheelchair_accessible"`
	DogFriendly          *bool    `json:"dog_friendly"`
	DriveThru            *bool    `json:"drive_thru"`
	WalkUpWindow         *bool    `json:"walk_up_window"`
	ParkingInfo          *string  `json:"parking_info"`
	TransitInfo          *string  `json:"transit_info"`
	PaymentMethods       []string `json:"payment_methods"`
	PriceTier            *int     `json:"price_tier"`
}

// Shop represents a Layer 1 canonical coffee shop record.
type Shop struct {
	ID               string              `json:"id"`
	Slug             string              `json:"-"`
	Name             string              `json:"name"`
	BrandGroup       *string             `json:"brand_group"`
	RoasterID        *string             `json:"roaster_id"`
	Status           string              `json:"status"`
	StayFormat       *string             `json:"stay_format"`
	AddressLine1     *string             `json:"address_line1"`
	AddressLine2     *string             `json:"address_line2"`
	Neighborhood     *string             `json:"neighborhood"`
	City             *string             `json:"city"`
	Region           *string             `json:"region"`
	PostalCode       *string             `json:"postal_code"`
	CountryCode      *string             `json:"country_code"`
	Lat              *float64            `json:"lat"`
	Lng              *float64            `json:"lng"`
	Timezone         string              `json:"timezone"`
	WebsiteURL       *string             `json:"website_url"`
	InstagramHandle  *string             `json:"instagram_handle"`
	MapsURL          *string             `json:"maps_url"`
	SpecialHoursNote *string             `json:"special_hours_note"`
	OpenNow          *bool               `json:"open_now"`
	Hours            []ShopHoursInterval `json:"hours"`
	Facts            ShopFacts           `json:"facts"`
	Offerings        map[string]any      `json:"offerings"`
	Equipment        map[string]any      `json:"equipment"`
	ExternalRefs     []ShopExternalRef   `json:"external_refs"`
	Version          int                 `json:"version"`
	CreatedBy        *string             `json:"-"`
	UpdatedBy        *string             `json:"-"`
	CreatedAt        time.Time           `json:"created_at"`
	UpdatedAt        time.Time           `json:"updated_at"`
}

// EntityRevision records an immutable audit snapshot of a canonical catalog edit.
type EntityRevision struct {
	ID            string          `json:"id"`
	EntityType    string          `json:"entity_type"`
	EntityID      string          `json:"entity_id"`
	Version       int             `json:"version"`
	ChangedBy     string          `json:"changed_by"`
	ChangeSummary *string         `json:"change_summary"`
	SnapshotJSON  json.RawMessage `json:"snapshot_json"`
	CreatedAt     time.Time       `json:"created_at"`
}

// ShopCursor encodes keyset pagination state for ListShops.
type ShopCursor struct {
	CreatedAt time.Time `json:"t"`
	ID        string    `json:"id"`
}

// ShopListFilter filters canonical shop queries.
type ShopListFilter struct {
	StayFormat        *string
	HasWifi           *bool
	HasOutdoorSeating *bool
	City              *string
	Query             string
	Limit             int
	After             *ShopCursor
}

// ShopStore isolates canonical coffee shop persistence and revision logging.
type ShopStore interface {
	CreateShop(ctx context.Context, shop Shop, actorID string, changeSummary *string) (*Shop, error)
	GetShopByID(ctx context.Context, id string) (*Shop, error)
	ListShops(ctx context.Context, filter ShopListFilter) ([]Shop, *ShopCursor, error)
	UpdateShop(ctx context.Context, expectedVersion int, shop Shop, actorID string, changeSummary *string) (*Shop, error)
	ReplaceShopHours(ctx context.Context, shopID string, expectedVersion int, intervals []ShopHoursInterval, specialNote *string, actorID string, now time.Time) (*Shop, error)
	ListShopRevisions(ctx context.Context, shopID string, limit int, beforeVersion *int) ([]EntityRevision, *int, error)
}
