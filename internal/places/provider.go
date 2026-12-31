package places

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"coffeelog/internal/store"
)

const (
	ProviderNominatim    = "nominatim"
	ProviderGooglePlaces = "google_places"
)

var (
	// ErrProviderNotConfigured indicates a recognized provider has not been enabled (e.g. missing API key).
	ErrProviderNotConfigured = errors.New("place provider is not configured")
	// ErrUnknownProvider indicates a provider name outside the supported enum.
	ErrUnknownProvider = errors.New("unknown place provider")
	// ErrNotFound indicates the requested external place could not be found.
	ErrNotFound = errors.New("place not found")
	// ErrInvalidQuery indicates a search query failed basic validation.
	ErrInvalidQuery = errors.New("invalid place search query")
	// ErrUpstream indicates a failure returned by the external place provider.
	ErrUpstream = errors.New("upstream place provider error")
)

// SearchOptions configures an external place lookup query.
type SearchOptions struct {
	Query string
	Lat   *float64
	Lng   *float64
	Limit int
}

// PlaceCandidate represents a lightweight search result for importing a coffee shop.
type PlaceCandidate struct {
	Provider         string   `json:"provider"`
	ExternalID       string   `json:"external_id"`
	Name             string   `json:"name"`
	FormattedAddress *string  `json:"formatted_address"`
	Lat              *float64 `json:"lat"`
	Lng              *float64 `json:"lng"`
}

// PlaceDetail holds structured metadata fetched from a PlaceLookupProvider for shop import.
type PlaceDetail struct {
	Provider     string                    `json:"provider"`
	ExternalID   string                    `json:"external_id"`
	Name         string                    `json:"name"`
	AddressLine1 *string                   `json:"address_line1"`
	City         *string                   `json:"city"`
	Region       *string                   `json:"region"`
	PostalCode   *string                   `json:"postal_code"`
	CountryCode  *string                   `json:"country_code"`
	Lat          *float64                  `json:"lat"`
	Lng          *float64                  `json:"lng"`
	Timezone     *string                   `json:"timezone"`
	WebsiteURL   *string                   `json:"website_url"`
	MapsURL      *string                   `json:"maps_url"`
	Hours        []store.ShopHoursInterval `json:"hours"`
}

// Provider abstracts external place lookup backends (Nominatim/OSM, Google Places).
type Provider interface {
	Name() string
	Search(ctx context.Context, opts SearchOptions) ([]PlaceCandidate, error)
	GetDetail(ctx context.Context, externalID string) (*PlaceDetail, error)
}

// Registry maps supported provider identifiers to configured Provider implementations.
type Registry struct {
	defaultName string
	providers   map[string]Provider
}

// NewRegistry creates a Provider Registry with the given default provider name.
func NewRegistry(defaultName string, providers ...Provider) *Registry {
	r := &Registry{
		defaultName: strings.TrimSpace(defaultName),
		providers:   make(map[string]Provider, len(providers)),
	}
	for _, p := range providers {
		r.Register(p)
	}
	return r
}

// Register adds or replaces a configured provider implementation.
func (r *Registry) Register(p Provider) {
	if p == nil {
		return
	}
	r.providers[p.Name()] = p
}

// IsSupportedProvider reports whether name is a recognized PlaceProvider enum value.
func IsSupportedProvider(name string) bool {
	return name == ProviderNominatim || name == ProviderGooglePlaces
}

// DefaultProvider returns the registry's default provider.
func (r *Registry) DefaultProvider() (Provider, error) {
	if r == nil || r.defaultName == "" {
		return nil, ErrProviderNotConfigured
	}
	return r.Get(r.defaultName)
}

// Get returns a configured provider by name, distinguishing unknown vs. unconfigured providers.
func (r *Registry) Get(name string) (Provider, error) {
	name = strings.TrimSpace(name)
	if !IsSupportedProvider(name) {
		return nil, fmt.Errorf("%w: %q", ErrUnknownProvider, name)
	}
	if r == nil {
		return nil, fmt.Errorf("%w: %s", ErrProviderNotConfigured, name)
	}
	p, ok := r.providers[name]
	if !ok || p == nil {
		return nil, fmt.Errorf("%w: %s", ErrProviderNotConfigured, name)
	}
	return p, nil
}

func strPtrOrNil(s string) *string {
	t := strings.TrimSpace(s)
	if t == "" {
		return nil
	}
	return &t
}
