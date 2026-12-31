package service

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"coffeelog/internal/id"
	"coffeelog/internal/store"
)

// FieldError describes one field validation failure.
type FieldError struct {
	Field   string
	Message string
}

// ValidationError collects validation failures for RFC 7807 mapping.
type ValidationError struct {
	Fields []FieldError
}

func (e *ValidationError) Error() string {
	if len(e.Fields) == 0 {
		return "validation failed"
	}
	return fmt.Sprintf("validation failed: %s (%s)", e.Fields[0].Field, e.Fields[0].Message)
}

// Optional tracks whether a JSON PATCH field was omitted, explicitly set to null, or given a value.
type Optional[T any] struct {
	Set   bool
	Value *T
}

// UnmarshalJSON distinguishes absent fields from explicit JSON null.
func (o *Optional[T]) UnmarshalJSON(data []byte) error {
	o.Set = true
	if string(data) == "null" {
		o.Value = nil
		return nil
	}
	var v T
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	o.Value = &v
	return nil
}

// CreateShopInput defines validated creation input for a canonical shop.
type CreateShopInput struct {
	Name            string
	BrandGroup      *string
	RoasterID       *string
	Status          string
	StayFormat      *string
	AddressLine1    *string
	AddressLine2    *string
	Neighborhood    *string
	City            *string
	Region          *string
	PostalCode      *string
	CountryCode     *string
	Lat             *float64
	Lng             *float64
	Timezone        *string
	WebsiteURL      *string
	InstagramHandle *string
	MapsURL         *string
	Facts           *store.ShopFacts
	Offerings       map[string]any
	Equipment       map[string]any
	ChangeSummary   *string
}

// UpdateShopInput defines PATCH input with optimistic concurrency version.
type UpdateShopInput struct {
	Version         int
	Name            Optional[string]
	BrandGroup      Optional[string]
	RoasterID       Optional[string]
	Status          Optional[string]
	StayFormat      Optional[string]
	AddressLine1    Optional[string]
	AddressLine2    Optional[string]
	Neighborhood    Optional[string]
	City            Optional[string]
	Region          Optional[string]
	PostalCode      Optional[string]
	CountryCode     Optional[string]
	Lat             Optional[float64]
	Lng             Optional[float64]
	Timezone        Optional[string]
	WebsiteURL      Optional[string]
	InstagramHandle Optional[string]
	MapsURL         Optional[string]
	Facts           Optional[store.ShopFacts]
	Offerings       Optional[map[string]any]
	Equipment       Optional[map[string]any]
	ChangeSummary   *string
}

// ShopQuery specifies filters and pagination for listing shops.
type ShopQuery struct {
	Limit             int
	Cursor            string
	OpenNow           *bool
	StayFormat        *string
	HasWifi           *bool
	HasOutdoorSeating *bool
	City              *string
	Query             string
}

// ShopService encapsulates canonical shop business rules and open_now computation.
type ShopService struct {
	store store.ShopStore
	now   func() time.Time
}

// NewShopService constructs a ShopService.
func NewShopService(shopStore store.ShopStore, now func() time.Time) *ShopService {
	if now == nil {
		now = time.Now
	}
	return &ShopService{store: shopStore, now: now}
}

var (
	validShopStatuses = map[string]bool{
		store.ShopStatusOpen:              true,
		store.ShopStatusTemporarilyClosed: true,
		store.ShopStatusPermanentlyClosed: true,
		store.ShopStatusOpeningSoon:       true,
	}
	validStayFormats = map[string]bool{
		store.StayFormatGrabAndGo:   true,
		store.StayFormatQuickStop:    true,
		store.StayFormatExtendedStay: true,
	}
	validOutletAccess = map[string]bool{
		"none": true, "limited": true, "plentiful": true, "unknown": true,
	}
	validLaptopPolicy = map[string]bool{
		"welcomed": true, "zones_only": true, "weekdays_only": true, "discouraged": true, "unknown": true,
	}
)

// CreateShop validates and stores a new canonical shop plus revision v1.
func (s *ShopService) CreateShop(ctx context.Context, in CreateShopInput, actorID string) (*store.Shop, error) {
	now := s.now().UTC()
	name := strings.TrimSpace(in.Name)
	status := strings.TrimSpace(in.Status)
	if status == "" {
		status = store.ShopStatusOpen
	}
	tz := "UTC"
	if in.Timezone != nil && strings.TrimSpace(*in.Timezone) != "" {
		tz = strings.TrimSpace(*in.Timezone)
	}

	var facts store.ShopFacts
	if in.Facts != nil {
		facts = *in.Facts
	}

	shop := store.Shop{
		ID:              id.MustNew(),
		Name:            name,
		BrandGroup:      trimPtr(in.BrandGroup),
		RoasterID:       trimPtr(in.RoasterID),
		Status:          status,
		StayFormat:      trimPtr(in.StayFormat),
		AddressLine1:    trimPtr(in.AddressLine1),
		AddressLine2:    trimPtr(in.AddressLine2),
		Neighborhood:    trimPtr(in.Neighborhood),
		City:            trimPtr(in.City),
		Region:          trimPtr(in.Region),
		PostalCode:      trimPtr(in.PostalCode),
		CountryCode:     trimPtr(in.CountryCode),
		Lat:             in.Lat,
		Lng:             in.Lng,
		Timezone:        tz,
		WebsiteURL:      trimPtr(in.WebsiteURL),
		InstagramHandle: trimPtr(in.InstagramHandle),
		MapsURL:         trimPtr(in.MapsURL),
		Facts:           facts,
		Offerings:       in.Offerings,
		Equipment:       in.Equipment,
		Version:         1,
		CreatedAt:       now,
		UpdatedAt:       now,
	}

	if verr := validateShop(&shop); verr != nil {
		return nil, verr
	}
	created, err := s.store.CreateShop(ctx, shop, actorID, trimPtr(in.ChangeSummary))
	if err != nil {
		return nil, err
	}
	created.OpenNow = IsOpenNow(created.Hours, created.Timezone, now)
	return created, nil
}

// GetShop returns a shop with computed open_now status.
func (s *ShopService) GetShop(ctx context.Context, shopID string) (*store.Shop, error) {
	shop, err := s.store.GetShopByID(ctx, shopID)
	if err != nil {
		return nil, err
	}
	shop.OpenNow = IsOpenNow(shop.Hours, shop.Timezone, s.now().UTC())
	return shop, nil
}

// ListShops lists shops with filters, cursor pagination, and optional open_now filtering.
func (s *ShopService) ListShops(ctx context.Context, q ShopQuery) ([]store.Shop, string, error) {
	limit := q.Limit
	if limit <= 0 {
		limit = 25
	}
	if limit > 100 {
		limit = 100
	}
	if q.StayFormat != nil && !validStayFormats[*q.StayFormat] {
		return nil, "", &ValidationError{Fields: []FieldError{{Field: "stay_format", Message: "invalid stay_format"}}}
	}

	var after *store.ShopCursor
	if strings.TrimSpace(q.Cursor) != "" {
		decoded, err := decodeShopCursor(q.Cursor)
		if err != nil {
			return nil, "", &ValidationError{Fields: []FieldError{{Field: "cursor", Message: "invalid cursor"}}}
		}
		after = decoded
	}

	now := s.now().UTC()
	if q.OpenNow == nil {
		items, next, err := s.store.ListShops(ctx, store.ShopListFilter{
			StayFormat:        q.StayFormat,
			HasWifi:           q.HasWifi,
			HasOutdoorSeating: q.HasOutdoorSeating,
			City:              q.City,
			Query:             q.Query,
			Limit:             limit,
			After:             after,
		})
		if err != nil {
			return nil, "", err
		}
		for i := range items {
			items[i].OpenNow = IsOpenNow(items[i].Hours, items[i].Timezone, now)
		}
		return items, encodeShopCursor(next), nil
	}

	// open_now depends on shop timezone + weekly intervals, so filter in batches.
	wantOpen := *q.OpenNow
	matched := make([]store.Shop, 0, limit)
	cursor := after
	var nextCursor *store.ShopCursor

	for len(matched) < limit {
		batch, batchNext, err := s.store.ListShops(ctx, store.ShopListFilter{
			StayFormat:        q.StayFormat,
			HasWifi:           q.HasWifi,
			HasOutdoorSeating: q.HasOutdoorSeating,
			City:              q.City,
			Query:             q.Query,
			Limit:             50,
			After:             cursor,
		})
		if err != nil {
			return nil, "", err
		}
		for i := range batch {
			openNow := IsOpenNow(batch[i].Hours, batch[i].Timezone, now)
			batch[i].OpenNow = openNow
			if openNow != nil && *openNow == wantOpen {
				matched = append(matched, batch[i])
				if len(matched) == limit {
					if i < len(batch)-1 || batchNext != nil {
						nextCursor = &store.ShopCursor{CreatedAt: batch[i].CreatedAt, ID: batch[i].ID}
					}
					break
				}
			}
		}
		if batchNext == nil || len(matched) >= limit {
			break
		}
		cursor = batchNext
	}
	return matched, encodeShopCursor(nextCursor), nil
}

// UpdateShop applies a PATCH update with optimistic concurrency validation.
func (s *ShopService) UpdateShop(ctx context.Context, shopID string, in UpdateShopInput, actorID string) (*store.Shop, error) {
	if in.Version < 1 {
		return nil, &ValidationError{Fields: []FieldError{{Field: "version", Message: "must be >= 1"}}}
	}
	current, err := s.store.GetShopByID(ctx, shopID)
	if err != nil {
		return nil, err
	}
	if current.Version != in.Version {
		return nil, store.ErrConflict
	}

	updated := *current
	if in.Name.Set {
		if in.Name.Value == nil {
			return nil, &ValidationError{Fields: []FieldError{{Field: "name", Message: "cannot be null"}}}
		}
		updated.Name = strings.TrimSpace(*in.Name.Value)
	}
	if in.BrandGroup.Set {
		updated.BrandGroup = trimPtr(in.BrandGroup.Value)
	}
	if in.RoasterID.Set {
		updated.RoasterID = trimPtr(in.RoasterID.Value)
	}
	if in.Status.Set {
		if in.Status.Value == nil {
			return nil, &ValidationError{Fields: []FieldError{{Field: "status", Message: "cannot be null"}}}
		}
		updated.Status = strings.TrimSpace(*in.Status.Value)
	}
	if in.StayFormat.Set {
		updated.StayFormat = trimPtr(in.StayFormat.Value)
	}
	if in.AddressLine1.Set {
		updated.AddressLine1 = trimPtr(in.AddressLine1.Value)
	}
	if in.AddressLine2.Set {
		updated.AddressLine2 = trimPtr(in.AddressLine2.Value)
	}
	if in.Neighborhood.Set {
		updated.Neighborhood = trimPtr(in.Neighborhood.Value)
	}
	if in.City.Set {
		updated.City = trimPtr(in.City.Value)
	}
	if in.Region.Set {
		updated.Region = trimPtr(in.Region.Value)
	}
	if in.PostalCode.Set {
		updated.PostalCode = trimPtr(in.PostalCode.Value)
	}
	if in.CountryCode.Set {
		updated.CountryCode = trimPtr(in.CountryCode.Value)
	}
	if in.Lat.Set {
		updated.Lat = in.Lat.Value
	}
	if in.Lng.Set {
		updated.Lng = in.Lng.Value
	}
	if in.Timezone.Set {
		if in.Timezone.Value == nil || strings.TrimSpace(*in.Timezone.Value) == "" {
			updated.Timezone = "UTC"
		} else {
			updated.Timezone = strings.TrimSpace(*in.Timezone.Value)
		}
	}
	if in.WebsiteURL.Set {
		updated.WebsiteURL = trimPtr(in.WebsiteURL.Value)
	}
	if in.InstagramHandle.Set {
		updated.InstagramHandle = trimPtr(in.InstagramHandle.Value)
	}
	if in.MapsURL.Set {
		updated.MapsURL = trimPtr(in.MapsURL.Value)
	}
	if in.Facts.Set && in.Facts.Value != nil {
		updated.Facts = *in.Facts.Value
	}
	if in.Offerings.Set {
		if in.Offerings.Value != nil {
			updated.Offerings = *in.Offerings.Value
		} else {
			updated.Offerings = map[string]any{}
		}
	}
	if in.Equipment.Set {
		if in.Equipment.Value != nil {
			updated.Equipment = *in.Equipment.Value
		} else {
			updated.Equipment = map[string]any{}
		}
	}

	if verr := validateShop(&updated); verr != nil {
		return nil, verr
	}
	now := s.now().UTC()
	updated.UpdatedAt = now
	saved, err := s.store.UpdateShop(ctx, in.Version, updated, actorID, trimPtr(in.ChangeSummary))
	if err != nil {
		return nil, err
	}
	saved.OpenNow = IsOpenNow(saved.Hours, saved.Timezone, now)
	return saved, nil
}

// ReplaceShopHours validates and replaces weekly operating hours with version check.
func (s *ShopService) ReplaceShopHours(ctx context.Context, shopID string, expectedVersion int, intervals []store.ShopHoursInterval, specialNote *string, actorID string) (*store.Shop, error) {
	if expectedVersion < 1 {
		return nil, &ValidationError{Fields: []FieldError{{Field: "version", Message: "must be >= 1"}}}
	}
	if err := ValidateIntervals(intervals); err != nil {
		return nil, &ValidationError{Fields: []FieldError{{Field: "intervals", Message: err.Error()}}}
	}
	now := s.now().UTC()
	saved, err := s.store.ReplaceShopHours(ctx, shopID, expectedVersion, intervals, trimPtr(specialNote), actorID, now)
	if err != nil {
		return nil, err
	}
	saved.OpenNow = IsOpenNow(saved.Hours, saved.Timezone, now)
	return saved, nil
}

// ListShopRevisions returns paginated audit revisions for a shop.
func (s *ShopService) ListShopRevisions(ctx context.Context, shopID string, limit int, cursor string) ([]store.EntityRevision, string, error) {
	var before *int
	if strings.TrimSpace(cursor) != "" {
		raw, err := base64.RawURLEncoding.DecodeString(cursor)
		if err != nil {
			return nil, "", &ValidationError{Fields: []FieldError{{Field: "cursor", Message: "invalid cursor"}}}
		}
		var payload struct {
			V int `json:"v"`
		}
		if err := json.Unmarshal(raw, &payload); err != nil || payload.V < 1 {
			return nil, "", &ValidationError{Fields: []FieldError{{Field: "cursor", Message: "invalid cursor"}}}
		}
		before = &payload.V
	}

	items, nextBefore, err := s.store.ListShopRevisions(ctx, shopID, limit, before)
	if err != nil {
		return nil, "", err
	}
	if nextBefore == nil {
		return items, "", nil
	}
	b, _ := json.Marshal(struct {
		V int `json:"v"`
	}{V: *nextBefore})
	return items, base64.RawURLEncoding.EncodeToString(b), nil
}

func validateShop(sh *store.Shop) *ValidationError {
	var fields []FieldError
	if sh.Name == "" || len(sh.Name) > 200 {
		fields = append(fields, FieldError{Field: "name", Message: "must be between 1 and 200 characters"})
	}
	if !validShopStatuses[sh.Status] {
		fields = append(fields, FieldError{Field: "status", Message: "invalid shop status"})
	}
	if sh.StayFormat != nil && !validStayFormats[*sh.StayFormat] {
		fields = append(fields, FieldError{Field: "stay_format", Message: "must be grab_and_go, quick_stop, or extended_stay"})
	}
	if _, err := time.LoadLocation(sh.Timezone); err != nil {
		fields = append(fields, FieldError{Field: "timezone", Message: "must be a valid IANA timezone"})
	}
	if sh.Lat != nil && (*sh.Lat < -90 || *sh.Lat > 90) {
		fields = append(fields, FieldError{Field: "lat", Message: "must be between -90 and 90"})
	}
	if sh.Lng != nil && (*sh.Lng < -180 || *sh.Lng > 180) {
		fields = append(fields, FieldError{Field: "lng", Message: "must be between -180 and 180"})
	}
	if sh.Facts.OutletAccess != nil && !validOutletAccess[*sh.Facts.OutletAccess] {
		fields = append(fields, FieldError{Field: "facts.outlet_access", Message: "invalid outlet_access"})
	}
	if sh.Facts.LaptopPolicy != nil && !validLaptopPolicy[*sh.Facts.LaptopPolicy] {
		fields = append(fields, FieldError{Field: "facts.laptop_policy", Message: "invalid laptop_policy"})
	}
	if sh.Facts.PriceTier != nil && (*sh.Facts.PriceTier < 1 || *sh.Facts.PriceTier > 4) {
		fields = append(fields, FieldError{Field: "facts.price_tier", Message: "must be between 1 and 4"})
	}
	if len(fields) > 0 {
		return &ValidationError{Fields: fields}
	}
	return nil
}

func trimPtr(p *string) *string {
	if p == nil {
		return nil
	}
	t := strings.TrimSpace(*p)
	if t == "" {
		return nil
	}
	return &t
}

func encodeShopCursor(c *store.ShopCursor) string {
	if c == nil {
		return ""
	}
	b, _ := json.Marshal(c)
	return base64.RawURLEncoding.EncodeToString(b)
}

func decodeShopCursor(s string) (*store.ShopCursor, error) {
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return nil, err
	}
	var c store.ShopCursor
	if err := json.Unmarshal(raw, &c); err != nil || c.ID == "" || c.CreatedAt.IsZero() {
		return nil, errors.New("invalid shop cursor")
	}
	return &c, nil
}
