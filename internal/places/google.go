package places

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"coffeelog/internal/store"
)

const (
	defaultGoogleTimeout    = 8 * time.Second
	defaultGoogleBiasRadius = 25000.0
	googleSearchFieldMask   = "places.id,places.displayName,places.formattedAddress,places.location"
	googleDetailFieldMask   = "id,displayName,formattedAddress,addressComponents,location,websiteUri,googleMapsUri,regularOpeningHours,timeZone"
)

// GooglePlacesOptions configures GooglePlacesProvider (Places API New).
type GooglePlacesOptions struct {
	APIKey     string
	BaseURL    string
	HTTPClient *http.Client
}

// GooglePlacesProvider queries Google Places API (New).
type GooglePlacesProvider struct {
	apiKey  string
	baseURL string
	client  *http.Client
}

// NewGooglePlacesProvider constructs a GooglePlacesProvider.
func NewGooglePlacesProvider(opts GooglePlacesOptions) *GooglePlacesProvider {
	baseURL := strings.TrimRight(strings.TrimSpace(opts.BaseURL), "/")
	if baseURL == "" {
		baseURL = "https://places.googleapis.com"
	}
	client := opts.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: defaultGoogleTimeout}
	}
	return &GooglePlacesProvider{
		apiKey:  strings.TrimSpace(opts.APIKey),
		baseURL: baseURL,
		client:  client,
	}
}

func (p *GooglePlacesProvider) Name() string {
	return ProviderGooglePlaces
}

type googleSearchRequest struct {
	TextQuery      string              `json:"textQuery"`
	MaxResultCount int                 `json:"maxResultCount,omitempty"`
	LocationBias   *googleLocationBias `json:"locationBias,omitempty"`
}

type googleLocationBias struct {
	Circle googleBiasCircle `json:"circle"`
}

type googleBiasCircle struct {
	Center googleLatLng `json:"center"`
	Radius float64      `json:"radius"`
}

type googleLatLng struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

type googleLocalizedText struct {
	Text string `json:"text"`
}

type googleAddressComponent struct {
	LongText  string   `json:"longText"`
	ShortText string   `json:"shortText"`
	Types     []string `json:"types"`
}

type googleOpeningPoint struct {
	Day    int `json:"day"`
	Hour   int `json:"hour"`
	Minute int `json:"minute"`
}

type googleOpeningPeriod struct {
	Open  *googleOpeningPoint `json:"open"`
	Close *googleOpeningPoint `json:"close"`
}

type googleOpeningHours struct {
	Periods []googleOpeningPeriod `json:"periods"`
}

type googleTimeZone struct {
	ID string `json:"id"`
}

type googlePlace struct {
	ID                  string                   `json:"id"`
	DisplayName         googleLocalizedText      `json:"displayName"`
	FormattedAddress    string                   `json:"formattedAddress"`
	AddressComponents   []googleAddressComponent `json:"addressComponents"`
	Location            *googleLatLng            `json:"location"`
	WebsiteURI          string                   `json:"websiteUri"`
	GoogleMapsURI       string                   `json:"googleMapsUri"`
	RegularOpeningHours *googleOpeningHours      `json:"regularOpeningHours"`
	TimeZone            *googleTimeZone          `json:"timeZone"`
}

type googleSearchResponse struct {
	Places []googlePlace `json:"places"`
}

func (p *GooglePlacesProvider) Search(ctx context.Context, opts SearchOptions) ([]PlaceCandidate, error) {
	if p.apiKey == "" {
		return nil, ErrProviderNotConfigured
	}
	query := strings.TrimSpace(opts.Query)
	if len([]rune(query)) < 2 {
		return nil, ErrInvalidQuery
	}
	limit := opts.Limit
	if limit <= 0 {
		limit = defaultSearchLimit
	}
	if limit > maxSearchLimit {
		limit = maxSearchLimit
	}

	reqBody := googleSearchRequest{
		TextQuery:      query,
		MaxResultCount: limit,
	}
	if opts.Lat != nil && opts.Lng != nil {
		reqBody.LocationBias = &googleLocationBias{
			Circle: googleBiasCircle{
				Center: googleLatLng{Latitude: *opts.Lat, Longitude: *opts.Lng},
				Radius: defaultGoogleBiasRadius,
			},
		}
	}

	encoded, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("%w: marshal request: %v", ErrUpstream, err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL+"/v1/places:searchText", bytes.NewReader(encoded))
	if err != nil {
		return nil, fmt.Errorf("%w: build request: %v", ErrUpstream, err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Goog-Api-Key", p.apiKey)
	req.Header.Set("X-Goog-FieldMask", googleSearchFieldMask)

	var respBody googleSearchResponse
	if err := p.doJSON(req, &respBody); err != nil {
		return nil, err
	}

	out := make([]PlaceCandidate, 0, len(respBody.Places))
	for _, pl := range respBody.Places {
		if strings.TrimSpace(pl.ID) == "" {
			continue
		}
		var lat, lng *float64
		if pl.Location != nil {
			la := pl.Location.Latitude
			ln := pl.Location.Longitude
			lat = &la
			lng = &ln
		}
		name := strings.TrimSpace(pl.DisplayName.Text)
		if name == "" {
			name = "Unnamed place"
		}
		out = append(out, PlaceCandidate{
			Provider:         ProviderGooglePlaces,
			ExternalID:       pl.ID,
			Name:             name,
			FormattedAddress: strPtrOrNil(pl.FormattedAddress),
			Lat:              lat,
			Lng:              lng,
		})
	}
	return out, nil
}

func (p *GooglePlacesProvider) GetDetail(ctx context.Context, externalID string) (*PlaceDetail, error) {
	if p.apiKey == "" {
		return nil, ErrProviderNotConfigured
	}
	id := strings.TrimSpace(externalID)
	if id == "" || strings.Contains(id, "/") || strings.Contains(id, "..") {
		return nil, ErrNotFound
	}

	endpoint := p.baseURL + "/v1/places/" + url.PathEscape(id)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("%w: build request: %v", ErrUpstream, err)
	}
	req.Header.Set("X-Goog-Api-Key", p.apiKey)
	req.Header.Set("X-Goog-FieldMask", googleDetailFieldMask)

	var pl googlePlace
	if err := p.doJSON(req, &pl); err != nil {
		return nil, err
	}
	if strings.TrimSpace(pl.ID) == "" {
		return nil, ErrNotFound
	}

	var streetNumber, route, city, region, postal, country string
	for _, comp := range pl.AddressComponents {
		switch {
		case hasType(comp.Types, "street_number"):
			streetNumber = comp.LongText
		case hasType(comp.Types, "route"):
			route = comp.LongText
		case hasType(comp.Types, "locality"):
			city = comp.LongText
		case hasType(comp.Types, "postal_town") && city == "":
			city = comp.LongText
		case hasType(comp.Types, "administrative_area_level_1"):
			region = firstNonEmpty(comp.ShortText, comp.LongText)
		case hasType(comp.Types, "postal_code"):
			postal = comp.LongText
		case hasType(comp.Types, "country"):
			country = strings.ToUpper(firstNonEmpty(comp.ShortText, comp.LongText))
		}
	}

	addrLine1 := strings.TrimSpace(strings.TrimSpace(streetNumber + " " + route))
	var lat, lng *float64
	if pl.Location != nil {
		la := pl.Location.Latitude
		ln := pl.Location.Longitude
		lat = &la
		lng = &ln
	}
	var tz *string
	if pl.TimeZone != nil {
		tz = strPtrOrNil(pl.TimeZone.ID)
	}
	name := strings.TrimSpace(pl.DisplayName.Text)
	if name == "" {
		name = "Unnamed place"
	}

	return &PlaceDetail{
		Provider:     ProviderGooglePlaces,
		ExternalID:   pl.ID,
		Name:         name,
		AddressLine1: strPtrOrNil(addrLine1),
		City:         strPtrOrNil(city),
		Region:       strPtrOrNil(region),
		PostalCode:   strPtrOrNil(postal),
		CountryCode:  strPtrOrNil(country),
		Lat:          lat,
		Lng:          lng,
		Timezone:     tz,
		WebsiteURL:   strPtrOrNil(pl.WebsiteURI),
		MapsURL:      strPtrOrNil(pl.GoogleMapsURI),
		Hours:        parseGoogleOpeningHours(pl.RegularOpeningHours),
	}, nil
}

func (p *GooglePlacesProvider) doJSON(req *http.Request, out any) error {
	resp, err := p.client.Do(req)
	if err != nil {
		return fmt.Errorf("%w: request failed: %v", ErrUpstream, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return ErrNotFound
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("%w: google places status %d", ErrUpstream, resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("%w: decode google places response: %v", ErrUpstream, err)
	}
	return nil
}

func hasType(types []string, target string) bool {
	for _, t := range types {
		if t == target {
			return true
		}
	}
	return false
}

func parseGoogleOpeningHours(oh *googleOpeningHours) []store.ShopHoursInterval {
	intervals := make([]store.ShopHoursInterval, 0)
	if oh == nil || len(oh.Periods) == 0 {
		return intervals
	}
	for _, period := range oh.Periods {
		if period.Open == nil {
			continue
		}
		openDay := period.Open.Day
		openMin := period.Open.Hour*60 + period.Open.Minute
		if openDay < 0 || openDay > 6 || openMin < 0 || openMin > 1439 {
			continue
		}

		// Google represents always-open 24/7 with open=Sunday 00:00 and close omitted.
		if period.Close == nil {
			if openDay == 0 && openMin == 0 {
				for day := 0; day < 7; day++ {
					intervals = append(intervals, store.ShopHoursInterval{
						DayOfWeek:   day,
						OpenMinute:  0,
						CloseMinute: 1440,
					})
				}
			} else {
				intervals = append(intervals, store.ShopHoursInterval{
					DayOfWeek:   openDay,
					OpenMinute:  openMin,
					CloseMinute: 1440,
				})
			}
			continue
		}

		closeDay := period.Close.Day
		closeMin := period.Close.Hour*60 + period.Close.Minute
		if closeDay < 0 || closeDay > 6 || closeMin < 0 || closeMin > 1439 {
			continue
		}

		dayDelta := (closeDay - openDay + 7) % 7
		var finalClose int
		switch dayDelta {
		case 0:
			if closeMin <= openMin {
				finalClose = 1440 + closeMin
			} else {
				finalClose = closeMin
			}
		case 1:
			finalClose = 1440 + closeMin
		default:
			finalClose = 1440
		}
		if finalClose > 2880 {
			finalClose = 2880
		}
		intervals = append(intervals, store.ShopHoursInterval{
			DayOfWeek:   openDay,
			OpenMinute:  openMin,
			CloseMinute: finalClose,
		})
	}
	return intervals
}
