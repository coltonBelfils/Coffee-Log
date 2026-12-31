package service

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"coffeelog/internal/id"
	"coffeelog/internal/store"
)

// CreateRoasterInput defines input for creating a canonical roaster.
type CreateRoasterInput struct {
	Name          string
	City          *string
	Region        *string
	CountryCode   *string
	WebsiteURL    *string
	Description   *string
	ChangeSummary *string
}

// UpdateRoasterInput defines PATCH input for a canonical roaster.
type UpdateRoasterInput struct {
	Version       int
	Name          Optional[string]
	City          Optional[string]
	Region        Optional[string]
	CountryCode   Optional[string]
	WebsiteURL    Optional[string]
	Description   Optional[string]
	ChangeSummary *string
}

// CreateBeanInput defines input for creating a canonical bean.
type CreateBeanInput struct {
	RoasterID           string
	Name                string
	RoastLevel          *string
	RoastStyle          *string
	ProcessingMethod    *string
	Varietal            *string
	IsBlend             bool
	IsDecaf             bool
	DecafMethod         *string
	RoasterTastingNotes []string
	Origins             []store.BeanOrigin
	Status              string
	Description         *string
	ChangeSummary       *string
}

// UpdateBeanInput defines PATCH input for a canonical bean.
type UpdateBeanInput struct {
	Version             int
	RoasterID           Optional[string]
	Name                Optional[string]
	RoastLevel          Optional[string]
	RoastStyle          Optional[string]
	ProcessingMethod    Optional[string]
	Varietal            Optional[string]
	IsBlend             Optional[bool]
	IsDecaf             Optional[bool]
	DecafMethod         Optional[string]
	RoasterTastingNotes Optional[[]string]
	Origins             Optional[[]store.BeanOrigin]
	Status              Optional[string]
	Description         Optional[string]
	ChangeSummary       *string
}

// BeanQuery specifies filters and pagination for listing beans.
type BeanQuery struct {
	Limit            int
	Cursor           string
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
}

// UpsertShopBeanInput defines input for linking or updating a bean at a shop.
type UpsertShopBeanInput struct {
	ShopID        string
	BeanID        string
	Availability  string
	BagSizeGrams  *int
	BagPriceCents *int
	Currency      *string
}

// CatalogService encapsulates canonical roaster, bean, origin, and shop-bean rules.
type CatalogService struct {
	store store.CatalogStore
	now   func() time.Time
}

// NewCatalogService constructs a CatalogService.
func NewCatalogService(catalogStore store.CatalogStore, now func() time.Time) *CatalogService {
	if now == nil {
		now = time.Now
	}
	return &CatalogService{store: catalogStore, now: now}
}

var (
	validRoastLevels = map[string]bool{
		store.RoastLevelLight:       true,
		store.RoastLevelMediumLight: true,
		store.RoastLevelMedium:      true,
		store.RoastLevelMediumDark:  true,
		store.RoastLevelDark:        true,
	}
	validRoastStyles = map[string]bool{
		store.RoastStyleFilter:   true,
		store.RoastStyleEspresso: true,
		store.RoastStyleOmni:     true,
	}
	validProcessingMethods = map[string]bool{
		store.ProcessingWashed:    true,
		store.ProcessingNatural:   true,
		store.ProcessingHoney:     true,
		store.ProcessingAnaerobic: true,
		store.ProcessingCoFerment: true,
		store.ProcessingOther:     true,
	}
	validBeanStatuses = map[string]bool{
		store.BeanStatusInStock:  true,
		store.BeanStatusSeasonal: true,
		store.BeanStatusRetired:  true,
	}
	validShopBeanAvailabilities = map[string]bool{
		store.ShopBeanAvailabilityOnBar:     true,
		store.ShopBeanAvailabilityRetailBag: true,
		store.ShopBeanAvailabilityBoth:      true,
		store.ShopBeanAvailabilityPast:      true,
	}
)

// CreateRoaster validates and persists a new canonical roaster.
func (s *CatalogService) CreateRoaster(ctx context.Context, in CreateRoasterInput, actorID string) (*store.Roaster, error) {
	now := s.now().UTC()
	roaster := store.Roaster{
		ID:          id.MustNew(),
		Name:        strings.TrimSpace(in.Name),
		City:        trimPtr(in.City),
		Region:      trimPtr(in.Region),
		CountryCode: upperTrimPtr(in.CountryCode),
		WebsiteURL:  trimPtr(in.WebsiteURL),
		Description: trimPtr(in.Description),
		Version:     1,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if verr := validateRoaster(&roaster); verr != nil {
		return nil, verr
	}
	return s.store.CreateRoaster(ctx, roaster, actorID, trimPtr(in.ChangeSummary))
}

// GetRoaster returns a roaster by ID.
func (s *CatalogService) GetRoaster(ctx context.Context, roasterID string) (*store.Roaster, error) {
	return s.store.GetRoasterByID(ctx, roasterID)
}

// ListRoasters lists roasters with optional search and cursor pagination.
func (s *CatalogService) ListRoasters(ctx context.Context, limit int, cursor, query string) ([]store.Roaster, string, error) {
	if limit <= 0 {
		limit = 25
	}
	if limit > 100 {
		limit = 100
	}
	var after *store.RoasterCursor
	if strings.TrimSpace(cursor) != "" {
		decoded, err := decodeRoasterCursor(cursor)
		if err != nil {
			return nil, "", &ValidationError{Fields: []FieldError{{Field: "cursor", Message: "invalid cursor"}}}
		}
		after = decoded
	}
	items, next, err := s.store.ListRoasters(ctx, store.RoasterListFilter{
		Query: query,
		Limit: limit,
		After: after,
	})
	if err != nil {
		return nil, "", err
	}
	return items, encodeRoasterCursor(next), nil
}

// UpdateRoaster applies a PATCH update with optimistic concurrency.
func (s *CatalogService) UpdateRoaster(ctx context.Context, roasterID string, in UpdateRoasterInput, actorID string) (*store.Roaster, error) {
	if in.Version < 1 {
		return nil, &ValidationError{Fields: []FieldError{{Field: "version", Message: "must be >= 1"}}}
	}
	current, err := s.store.GetRoasterByID(ctx, roasterID)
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
	if in.City.Set {
		updated.City = trimPtr(in.City.Value)
	}
	if in.Region.Set {
		updated.Region = trimPtr(in.Region.Value)
	}
	if in.CountryCode.Set {
		updated.CountryCode = upperTrimPtr(in.CountryCode.Value)
	}
	if in.WebsiteURL.Set {
		updated.WebsiteURL = trimPtr(in.WebsiteURL.Value)
	}
	if in.Description.Set {
		updated.Description = trimPtr(in.Description.Value)
	}

	if verr := validateRoaster(&updated); verr != nil {
		return nil, verr
	}
	updated.UpdatedAt = s.now().UTC()
	return s.store.UpdateRoaster(ctx, in.Version, updated, actorID, trimPtr(in.ChangeSummary))
}

// CreateBean validates and persists a new canonical bean with origins.
func (s *CatalogService) CreateBean(ctx context.Context, in CreateBeanInput, actorID string) (*store.Bean, error) {
	now := s.now().UTC()
	status := strings.TrimSpace(in.Status)
	if status == "" {
		status = store.BeanStatusInStock
	}
	origins, originErrs := normalizeOrigins(in.Origins)
	if len(originErrs) > 0 {
		return nil, &ValidationError{Fields: originErrs}
	}

	bean := store.Bean{
		ID:                  id.MustNew(),
		RoasterID:           strings.TrimSpace(in.RoasterID),
		Name:                strings.TrimSpace(in.Name),
		RoastLevel:          trimPtr(in.RoastLevel),
		RoastStyle:          trimPtr(in.RoastStyle),
		ProcessingMethod:    trimPtr(in.ProcessingMethod),
		Varietal:            trimPtr(in.Varietal),
		IsBlend:             in.IsBlend,
		IsDecaf:             in.IsDecaf,
		DecafMethod:         trimPtr(in.DecafMethod),
		RoasterTastingNotes: normalizeTags(in.RoasterTastingNotes),
		Origins:             origins,
		Status:              status,
		Description:         trimPtr(in.Description),
		Version:             1,
		CreatedAt:           now,
		UpdatedAt:           now,
	}
	if verr := validateBean(&bean); verr != nil {
		return nil, verr
	}
	return s.store.CreateBean(ctx, bean, actorID, trimPtr(in.ChangeSummary))
}

// GetBean returns a bean by ID.
func (s *CatalogService) GetBean(ctx context.Context, beanID string) (*store.Bean, error) {
	return s.store.GetBeanByID(ctx, beanID)
}

// ListBeans lists beans with validated structured filters and cursor pagination.
func (s *CatalogService) ListBeans(ctx context.Context, q BeanQuery) ([]store.Bean, string, error) {
	limit := q.Limit
	if limit <= 0 {
		limit = 25
	}
	if limit > 100 {
		limit = 100
	}
	if q.RoastLevel != nil && !validRoastLevels[*q.RoastLevel] {
		return nil, "", &ValidationError{Fields: []FieldError{{Field: "roast_level", Message: "invalid roast_level"}}}
	}
	if q.RoastStyle != nil && !validRoastStyles[*q.RoastStyle] {
		return nil, "", &ValidationError{Fields: []FieldError{{Field: "roast_style", Message: "invalid roast_style"}}}
	}
	if q.ProcessingMethod != nil && !validProcessingMethods[*q.ProcessingMethod] {
		return nil, "", &ValidationError{Fields: []FieldError{{Field: "processing_method", Message: "invalid processing_method"}}}
	}
	if q.Status != nil && !validBeanStatuses[*q.Status] {
		return nil, "", &ValidationError{Fields: []FieldError{{Field: "status", Message: "invalid status"}}}
	}

	var after *store.BeanCursor
	if strings.TrimSpace(q.Cursor) != "" {
		decoded, err := decodeBeanCursor(q.Cursor)
		if err != nil {
			return nil, "", &ValidationError{Fields: []FieldError{{Field: "cursor", Message: "invalid cursor"}}}
		}
		after = decoded
	}

	items, next, err := s.store.ListBeans(ctx, store.BeanListFilter{
		RoasterID:        q.RoasterID,
		RoastLevel:       q.RoastLevel,
		RoastStyle:       q.RoastStyle,
		ProcessingMethod: q.ProcessingMethod,
		Status:           q.Status,
		IsDecaf:          q.IsDecaf,
		IsBlend:          q.IsBlend,
		OriginCountry:    q.OriginCountry,
		TastingNote:      q.TastingNote,
		Query:            q.Query,
		Limit:            limit,
		After:            after,
	})
	if err != nil {
		return nil, "", err
	}
	return items, encodeBeanCursor(next), nil
}

// UpdateBean applies a PATCH update to a canonical bean with optimistic concurrency.
func (s *CatalogService) UpdateBean(ctx context.Context, beanID string, in UpdateBeanInput, actorID string) (*store.Bean, error) {
	if in.Version < 1 {
		return nil, &ValidationError{Fields: []FieldError{{Field: "version", Message: "must be >= 1"}}}
	}
	current, err := s.store.GetBeanByID(ctx, beanID)
	if err != nil {
		return nil, err
	}
	if current.Version != in.Version {
		return nil, store.ErrConflict
	}

	updated := *current
	if in.RoasterID.Set {
		if in.RoasterID.Value == nil || strings.TrimSpace(*in.RoasterID.Value) == "" {
			return nil, &ValidationError{Fields: []FieldError{{Field: "roaster_id", Message: "cannot be null or empty"}}}
		}
		updated.RoasterID = strings.TrimSpace(*in.RoasterID.Value)
	}
	if in.Name.Set {
		if in.Name.Value == nil {
			return nil, &ValidationError{Fields: []FieldError{{Field: "name", Message: "cannot be null"}}}
		}
		updated.Name = strings.TrimSpace(*in.Name.Value)
	}
	if in.RoastLevel.Set {
		updated.RoastLevel = trimPtr(in.RoastLevel.Value)
	}
	if in.RoastStyle.Set {
		updated.RoastStyle = trimPtr(in.RoastStyle.Value)
	}
	if in.ProcessingMethod.Set {
		updated.ProcessingMethod = trimPtr(in.ProcessingMethod.Value)
	}
	if in.Varietal.Set {
		updated.Varietal = trimPtr(in.Varietal.Value)
	}
	if in.IsBlend.Set && in.IsBlend.Value != nil {
		updated.IsBlend = *in.IsBlend.Value
	}
	if in.IsDecaf.Set && in.IsDecaf.Value != nil {
		updated.IsDecaf = *in.IsDecaf.Value
	}
	if in.DecafMethod.Set {
		updated.DecafMethod = trimPtr(in.DecafMethod.Value)
	}
	if in.RoasterTastingNotes.Set {
		if in.RoasterTastingNotes.Value == nil {
			updated.RoasterTastingNotes = []string{}
		} else {
			updated.RoasterTastingNotes = normalizeTags(*in.RoasterTastingNotes.Value)
		}
	}
	if in.Origins.Set {
		if in.Origins.Value == nil {
			updated.Origins = []store.BeanOrigin{}
		} else {
			origins, originErrs := normalizeOrigins(*in.Origins.Value)
			if len(originErrs) > 0 {
				return nil, &ValidationError{Fields: originErrs}
			}
			updated.Origins = origins
		}
	}
	if in.Status.Set {
		if in.Status.Value == nil {
			return nil, &ValidationError{Fields: []FieldError{{Field: "status", Message: "cannot be null"}}}
		}
		updated.Status = strings.TrimSpace(*in.Status.Value)
	}
	if in.Description.Set {
		updated.Description = trimPtr(in.Description.Value)
	}

	if verr := validateBean(&updated); verr != nil {
		return nil, verr
	}
	updated.UpdatedAt = s.now().UTC()
	return s.store.UpdateBean(ctx, in.Version, updated, actorID, trimPtr(in.ChangeSummary))
}

// ListShopBeans lists beans carried or served at a shop.
func (s *CatalogService) ListShopBeans(ctx context.Context, shopID string) ([]store.ShopBean, error) {
	return s.store.ListShopBeans(ctx, shopID)
}

// ListBeanShops lists shops carrying a bean.
func (s *CatalogService) ListBeanShops(ctx context.Context, beanID string) ([]store.ShopBean, error) {
	return s.store.ListBeanShops(ctx, beanID)
}

// UpsertShopBean validates and saves a shop-bean link.
func (s *CatalogService) UpsertShopBean(ctx context.Context, in UpsertShopBeanInput, actorID string) (*store.ShopBean, error) {
	var fields []FieldError
	beanID := strings.TrimSpace(in.BeanID)
	if beanID == "" {
		fields = append(fields, FieldError{Field: "bean_id", Message: "is required"})
	}
	availability := strings.TrimSpace(in.Availability)
	if !validShopBeanAvailabilities[availability] {
		fields = append(fields, FieldError{Field: "availability", Message: "must be on_bar, retail_bag, both, or past"})
	}
	if in.BagSizeGrams != nil && *in.BagSizeGrams <= 0 {
		fields = append(fields, FieldError{Field: "bag_size_grams", Message: "must be greater than 0"})
	}
	if in.BagPriceCents != nil && *in.BagPriceCents < 0 {
		fields = append(fields, FieldError{Field: "bag_price_cents", Message: "must be >= 0"})
	}
	currency := upperTrimPtr(in.Currency)
	if currency != nil && len(*currency) != 3 {
		fields = append(fields, FieldError{Field: "currency", Message: "must be a 3-letter ISO currency code"})
	}
	if len(fields) > 0 {
		return nil, &ValidationError{Fields: fields}
	}

	return s.store.UpsertShopBean(ctx, store.ShopBean{
		ShopID:        in.ShopID,
		BeanID:        beanID,
		Availability:  availability,
		BagSizeGrams:  in.BagSizeGrams,
		BagPriceCents: in.BagPriceCents,
		Currency:      currency,
	}, actorID, s.now().UTC())
}

// DeleteShopBean removes a bean link from a shop.
func (s *CatalogService) DeleteShopBean(ctx context.Context, shopID, beanID string) error {
	return s.store.DeleteShopBean(ctx, shopID, beanID)
}

func validateRoaster(r *store.Roaster) *ValidationError {
	var fields []FieldError
	n := utf8.RuneCountInString(r.Name)
	if n == 0 || n > 200 {
		fields = append(fields, FieldError{Field: "name", Message: "must be between 1 and 200 characters"})
	}
	if r.Description != nil && utf8.RuneCountInString(*r.Description) > 4000 {
		fields = append(fields, FieldError{Field: "description", Message: "must be at most 4000 characters"})
	}
	if len(fields) > 0 {
		return &ValidationError{Fields: fields}
	}
	return nil
}

func validateBean(b *store.Bean) *ValidationError {
	var fields []FieldError
	if strings.TrimSpace(b.RoasterID) == "" {
		fields = append(fields, FieldError{Field: "roaster_id", Message: "is required"})
	}
	n := utf8.RuneCountInString(b.Name)
	if n == 0 || n > 200 {
		fields = append(fields, FieldError{Field: "name", Message: "must be between 1 and 200 characters"})
	}
	if b.RoastLevel != nil && !validRoastLevels[*b.RoastLevel] {
		fields = append(fields, FieldError{Field: "roast_level", Message: "invalid roast_level"})
	}
	if b.RoastStyle != nil && !validRoastStyles[*b.RoastStyle] {
		fields = append(fields, FieldError{Field: "roast_style", Message: "invalid roast_style"})
	}
	if b.ProcessingMethod != nil && !validProcessingMethods[*b.ProcessingMethod] {
		fields = append(fields, FieldError{Field: "processing_method", Message: "invalid processing_method"})
	}
	if !validBeanStatuses[b.Status] {
		fields = append(fields, FieldError{Field: "status", Message: "must be in_stock, seasonal, or retired"})
	}
	if b.Description != nil && utf8.RuneCountInString(*b.Description) > 4000 {
		fields = append(fields, FieldError{Field: "description", Message: "must be at most 4000 characters"})
	}
	if len(fields) > 0 {
		return &ValidationError{Fields: fields}
	}
	return nil
}

func normalizeOrigins(raw []store.BeanOrigin) ([]store.BeanOrigin, []FieldError) {
	if len(raw) == 0 {
		return []store.BeanOrigin{}, nil
	}
	out := make([]store.BeanOrigin, 0, len(raw))
	var errs []FieldError
	pctSum := 0
	for _, o := range raw {
		country := strings.TrimSpace(o.Country)
		if country == "" {
			errs = append(errs, FieldError{Field: "origins", Message: "each origin requires a country"})
			continue
		}
		if o.ElevationMetersMin != nil && *o.ElevationMetersMin < 0 {
			errs = append(errs, FieldError{Field: "origins", Message: "elevation_meters_min must be >= 0"})
		}
		if o.ElevationMetersMax != nil && *o.ElevationMetersMax < 0 {
			errs = append(errs, FieldError{Field: "origins", Message: "elevation_meters_max must be >= 0"})
		}
		if o.ElevationMetersMin != nil && o.ElevationMetersMax != nil && *o.ElevationMetersMax < *o.ElevationMetersMin {
			errs = append(errs, FieldError{Field: "origins", Message: "elevation_meters_max must be >= elevation_meters_min"})
		}
		if o.Percentage != nil {
			if *o.Percentage < 1 || *o.Percentage > 100 {
				errs = append(errs, FieldError{Field: "origins", Message: "percentage must be between 1 and 100"})
			} else {
				pctSum += *o.Percentage
			}
		}
		out = append(out, store.BeanOrigin{
			Country:            country,
			Region:             trimPtr(o.Region),
			FarmOrProducer:     trimPtr(o.FarmOrProducer),
			ElevationMetersMin: o.ElevationMetersMin,
			ElevationMetersMax: o.ElevationMetersMax,
			Percentage:         o.Percentage,
		})
	}
	if pctSum > 100 {
		errs = append(errs, FieldError{Field: "origins", Message: "origin percentages cannot sum to more than 100"})
	}
	return out, errs
}

func normalizeTags(raw []string) []string {
	if len(raw) == 0 {
		return []string{}
	}
	seen := make(map[string]bool, len(raw))
	out := make([]string, 0, len(raw))
	for _, s := range raw {
		trimmed := strings.TrimSpace(s)
		if trimmed == "" {
			continue
		}
		key := strings.ToLower(trimmed)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, trimmed)
	}
	return out
}

func upperTrimPtr(p *string) *string {
	t := trimPtr(p)
	if t == nil {
		return nil
	}
	u := strings.ToUpper(*t)
	return &u
}

func encodeRoasterCursor(c *store.RoasterCursor) string {
	if c == nil {
		return ""
	}
	b, _ := json.Marshal(c)
	return base64.RawURLEncoding.EncodeToString(b)
}

func decodeRoasterCursor(s string) (*store.RoasterCursor, error) {
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return nil, err
	}
	var c store.RoasterCursor
	if err := json.Unmarshal(raw, &c); err != nil || c.ID == "" || c.CreatedAt.IsZero() {
		return nil, errors.New("invalid roaster cursor")
	}
	return &c, nil
}

func encodeBeanCursor(c *store.BeanCursor) string {
	if c == nil {
		return ""
	}
	b, _ := json.Marshal(c)
	return base64.RawURLEncoding.EncodeToString(b)
}

func decodeBeanCursor(s string) (*store.BeanCursor, error) {
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return nil, err
	}
	var c store.BeanCursor
	if err := json.Unmarshal(raw, &c); err != nil || c.ID == "" || c.CreatedAt.IsZero() {
		return nil, errors.New("invalid bean cursor")
	}
	return &c, nil
}
