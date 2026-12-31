package places

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"coffeelog/internal/store"
)

const (
	defaultNominatimTimeout = 8 * time.Second
	defaultNominatimTTL     = 5 * time.Minute
	defaultSearchLimit      = 10
	maxSearchLimit          = 20
	nominatimViewboxDelta   = 0.35
)

var osmExternalIDPattern = regexp.MustCompile(`^([NWR])([0-9]+)$`)

// NominatimOptions configures NominatimProvider.
type NominatimOptions struct {
	BaseURL    string
	UserAgent  string
	HTTPClient *http.Client
	CacheTTL   time.Duration
	Now        func() time.Time
}

type cacheEntry[T any] struct {
	value     T
	expiresAt time.Time
}

// NominatimProvider queries OpenStreetMap Nominatim with polite headers and in-memory TTL caching.
type NominatimProvider struct {
	baseURL    string
	userAgent  string
	client     *http.Client
	cacheTTL   time.Duration
	now        func() time.Time
	mu         sync.Mutex
	searchMemo map[string]cacheEntry[[]PlaceCandidate]
	detailMemo map[string]cacheEntry[*PlaceDetail]
}

// NewNominatimProvider constructs a NominatimProvider.
func NewNominatimProvider(opts NominatimOptions) *NominatimProvider {
	baseURL := strings.TrimRight(strings.TrimSpace(opts.BaseURL), "/")
	if baseURL == "" {
		baseURL = "https://nominatim.openstreetmap.org"
	}
	userAgent := strings.TrimSpace(opts.UserAgent)
	if userAgent == "" {
		userAgent = "CoffeeLog/0.1 (self-hosted coffee catalog)"
	}
	client := opts.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: defaultNominatimTimeout}
	}
	ttl := opts.CacheTTL
	if ttl <= 0 {
		ttl = defaultNominatimTTL
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	return &NominatimProvider{
		baseURL:    baseURL,
		userAgent:  userAgent,
		client:     client,
		cacheTTL:   ttl,
		now:        now,
		searchMemo: make(map[string]cacheEntry[[]PlaceCandidate]),
		detailMemo: make(map[string]cacheEntry[*PlaceDetail]),
	}
}

func (p *NominatimProvider) Name() string {
	return ProviderNominatim
}

type nominatimRecord struct {
	OSMType     string            `json:"osm_type"`
	OSMID       int64             `json:"osm_id"`
	Name        string            `json:"name"`
	DisplayName string            `json:"display_name"`
	Lat         string            `json:"lat"`
	Lon         string            `json:"lon"`
	Address     map[string]string `json:"address"`
	ExtraTags   map[string]string `json:"extratags"`
	NameDetails map[string]string `json:"namedetails"`
}

func (p *NominatimProvider) Search(ctx context.Context, opts SearchOptions) ([]PlaceCandidate, error) {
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

	params := url.Values{}
	params.Set("format", "jsonv2")
	params.Set("addressdetails", "1")
	params.Set("extratags", "1")
	params.Set("namedetails", "1")
	params.Set("limit", strconv.Itoa(limit))
	params.Set("q", query)
	if opts.Lat != nil && opts.Lng != nil {
		minLon := *opts.Lng - nominatimViewboxDelta
		maxLon := *opts.Lng + nominatimViewboxDelta
		minLat := *opts.Lat - nominatimViewboxDelta
		maxLat := *opts.Lat + nominatimViewboxDelta
		params.Set("viewbox", fmt.Sprintf("%.5f,%.5f,%.5f,%.5f", minLon, maxLat, maxLon, minLat))
		params.Set("bounded", "0")
	}

	cacheKey := params.Encode()
	if cached, ok := p.getCachedSearch(cacheKey); ok {
		return cached, nil
	}

	endpoint := p.baseURL + "/search?" + params.Encode()
	var records []nominatimRecord
	if err := p.doJSON(ctx, endpoint, &records); err != nil {
		return nil, err
	}

	out := make([]PlaceCandidate, 0, len(records))
	for _, rec := range records {
		extID := encodeOSMExternalID(rec.OSMType, rec.OSMID)
		if extID == "" {
			continue
		}
		out = append(out, PlaceCandidate{
			Provider:         ProviderNominatim,
			ExternalID:       extID,
			Name:             nominatimDisplayName(rec),
			FormattedAddress: strPtrOrNil(rec.DisplayName),
			Lat:              parseCoord(rec.Lat),
			Lng:              parseCoord(rec.Lon),
		})
	}

	p.setCachedSearch(cacheKey, out)
	return out, nil
}

func (p *NominatimProvider) GetDetail(ctx context.Context, externalID string) (*PlaceDetail, error) {
	extID := strings.ToUpper(strings.TrimSpace(externalID))
	matches := osmExternalIDPattern.FindStringSubmatch(extID)
	if matches == nil {
		return nil, ErrNotFound
	}
	if cached, ok := p.getCachedDetail(extID); ok {
		return cached, nil
	}

	params := url.Values{}
	params.Set("format", "jsonv2")
	params.Set("addressdetails", "1")
	params.Set("extratags", "1")
	params.Set("namedetails", "1")
	params.Set("osm_ids", extID)

	endpoint := p.baseURL + "/lookup?" + params.Encode()
	var records []nominatimRecord
	if err := p.doJSON(ctx, endpoint, &records); err != nil {
		return nil, err
	}
	if len(records) == 0 {
		return nil, ErrNotFound
	}

	rec := records[0]
	osmType := decodeOSMType(matches[1])
	addr := rec.Address

	house := strings.TrimSpace(addr["house_number"])
	road := strings.TrimSpace(addr["road"])
	addrLine1 := strings.TrimSpace(strings.TrimSpace(house + " " + road))
	city := firstNonEmpty(addr["city"], addr["town"], addr["village"], addr["municipality"], addr["suburb"])
	region := firstNonEmpty(addr["state"], addr["province"], addr["region"])
	postal := addr["postcode"]
	country := strings.ToUpper(strings.TrimSpace(addr["country_code"]))
	website := firstNonEmpty(rec.ExtraTags["website"], rec.ExtraTags["contact:website"])
	mapsURL := fmt.Sprintf("https://www.openstreetmap.org/%s/%s", osmType, matches[2])

	detail := &PlaceDetail{
		Provider:     ProviderNominatim,
		ExternalID:   extID,
		Name:         nominatimDisplayName(rec),
		AddressLine1: strPtrOrNil(addrLine1),
		City:         strPtrOrNil(city),
		Region:       strPtrOrNil(region),
		PostalCode:   strPtrOrNil(postal),
		CountryCode:  strPtrOrNil(country),
		Lat:          parseCoord(rec.Lat),
		Lng:          parseCoord(rec.Lon),
		Timezone:     nil,
		WebsiteURL:   strPtrOrNil(website),
		MapsURL:      strPtrOrNil(mapsURL),
		Hours:        []store.ShopHoursInterval{},
	}

	p.setCachedDetail(extID, detail)
	return detail, nil
}

func (p *NominatimProvider) doJSON(ctx context.Context, endpoint string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return fmt.Errorf("%w: build request: %v", ErrUpstream, err)
	}
	req.Header.Set("User-Agent", p.userAgent)
	req.Header.Set("Accept", "application/json")

	resp, err := p.client.Do(req)
	if err != nil {
		return fmt.Errorf("%w: request failed: %v", ErrUpstream, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return ErrNotFound
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("%w: nominatim status %d", ErrUpstream, resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("%w: decode nominatim response: %v", ErrUpstream, err)
	}
	return nil
}

func (p *NominatimProvider) getCachedSearch(key string) ([]PlaceCandidate, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	entry, ok := p.searchMemo[key]
	if !ok || p.now().After(entry.expiresAt) {
		delete(p.searchMemo, key)
		return nil, false
	}
	cp := make([]PlaceCandidate, len(entry.value))
	copy(cp, entry.value)
	return cp, true
}

func (p *NominatimProvider) setCachedSearch(key string, val []PlaceCandidate) {
	p.mu.Lock()
	defer p.mu.Unlock()
	cp := make([]PlaceCandidate, len(val))
	copy(cp, val)
	p.searchMemo[key] = cacheEntry[[]PlaceCandidate]{value: cp, expiresAt: p.now().Add(p.cacheTTL)}
}

func (p *NominatimProvider) getCachedDetail(key string) (*PlaceDetail, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	entry, ok := p.detailMemo[key]
	if !ok || p.now().After(entry.expiresAt) {
		delete(p.detailMemo, key)
		return nil, false
	}
	cp := *entry.value
	cp.Hours = append([]store.ShopHoursInterval{}, entry.value.Hours...)
	return &cp, true
}

func (p *NominatimProvider) setCachedDetail(key string, val *PlaceDetail) {
	p.mu.Lock()
	defer p.mu.Unlock()
	cp := *val
	cp.Hours = append([]store.ShopHoursInterval{}, val.Hours...)
	p.detailMemo[key] = cacheEntry[*PlaceDetail]{value: &cp, expiresAt: p.now().Add(p.cacheTTL)}
}

func encodeOSMExternalID(osmType string, osmID int64) string {
	if osmID <= 0 {
		return ""
	}
	switch strings.ToLower(strings.TrimSpace(osmType)) {
	case "node":
		return fmt.Sprintf("N%d", osmID)
	case "way":
		return fmt.Sprintf("W%d", osmID)
	case "relation":
		return fmt.Sprintf("R%d", osmID)
	default:
		return ""
	}
}

func decodeOSMType(prefix string) string {
	switch prefix {
	case "N":
		return "node"
	case "W":
		return "way"
	case "R":
		return "relation"
	default:
		return "node"
	}
}

func nominatimDisplayName(rec nominatimRecord) string {
	if name := firstNonEmpty(rec.Name, rec.NameDetails["name"]); name != "" {
		return name
	}
	if rec.DisplayName != "" {
		if idx := strings.IndexByte(rec.DisplayName, ','); idx > 0 {
			return strings.TrimSpace(rec.DisplayName[:idx])
		}
		return strings.TrimSpace(rec.DisplayName)
	}
	return "Unnamed place"
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if t := strings.TrimSpace(v); t != "" {
			return t
		}
	}
	return ""
}

func parseCoord(raw string) *float64 {
	t := strings.TrimSpace(raw)
	if t == "" {
		return nil
	}
	v, err := strconv.ParseFloat(t, 64)
	if err != nil {
		return nil
	}
	return &v
}
