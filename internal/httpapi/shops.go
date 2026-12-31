package httpapi

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"coffeelog/internal/auth"
	"coffeelog/internal/service"
	"coffeelog/internal/store"
)

type pageMeta struct {
	NextCursor *string `json:"next_cursor"`
}

func toPageMeta(next string) pageMeta {
	if next == "" {
		return pageMeta{}
	}
	v := next
	return pageMeta{NextCursor: &v}
}

type createShopRequest struct {
	Name            string           `json:"name"`
	BrandGroup      *string          `json:"brand_group"`
	RoasterID       *string          `json:"roaster_id"`
	Status          string           `json:"status"`
	StayFormat      *string          `json:"stay_format"`
	AddressLine1    *string          `json:"address_line1"`
	AddressLine2    *string          `json:"address_line2"`
	Neighborhood    *string          `json:"neighborhood"`
	City            *string          `json:"city"`
	Region          *string          `json:"region"`
	PostalCode      *string          `json:"postal_code"`
	CountryCode     *string          `json:"country_code"`
	Lat             *float64         `json:"lat"`
	Lng             *float64         `json:"lng"`
	Timezone        *string          `json:"timezone"`
	WebsiteURL      *string          `json:"website_url"`
	InstagramHandle *string          `json:"instagram_handle"`
	MapsURL         *string          `json:"maps_url"`
	Facts           *store.ShopFacts `json:"facts"`
	Offerings       map[string]any   `json:"offerings"`
	Equipment       map[string]any   `json:"equipment"`
	ChangeSummary   *string          `json:"change_summary"`
}

type updateShopRequest struct {
	Version         int                              `json:"version"`
	Name            service.Optional[string]         `json:"name"`
	BrandGroup      service.Optional[string]         `json:"brand_group"`
	RoasterID       service.Optional[string]         `json:"roaster_id"`
	Status          service.Optional[string]         `json:"status"`
	StayFormat      service.Optional[string]         `json:"stay_format"`
	AddressLine1    service.Optional[string]         `json:"address_line1"`
	AddressLine2    service.Optional[string]         `json:"address_line2"`
	Neighborhood    service.Optional[string]         `json:"neighborhood"`
	City            service.Optional[string]         `json:"city"`
	Region          service.Optional[string]         `json:"region"`
	PostalCode      service.Optional[string]         `json:"postal_code"`
	CountryCode     service.Optional[string]         `json:"country_code"`
	Lat             service.Optional[float64]        `json:"lat"`
	Lng             service.Optional[float64]        `json:"lng"`
	Timezone        service.Optional[string]         `json:"timezone"`
	WebsiteURL      service.Optional[string]         `json:"website_url"`
	InstagramHandle service.Optional[string]         `json:"instagram_handle"`
	MapsURL         service.Optional[string]         `json:"maps_url"`
	Facts           service.Optional[store.ShopFacts] `json:"facts"`
	Offerings       service.Optional[map[string]any] `json:"offerings"`
	Equipment       service.Optional[map[string]any] `json:"equipment"`
	ChangeSummary   *string                          `json:"change_summary"`
}

type replaceShopHoursRequest struct {
	Intervals        []store.ShopHoursInterval `json:"intervals"`
	SpecialHoursNote *string                   `json:"special_hours_note"`
	Version          int                       `json:"version"`
}

type shopHoursResponse struct {
	Intervals        []store.ShopHoursInterval `json:"intervals"`
	SpecialHoursNote *string                   `json:"special_hours_note"`
	OpenNow          *bool                     `json:"open_now"`
	Version          int                       `json:"version"`
}

type shopDetailResponse struct {
	Shop          *store.Shop             `json:"shop"`
	Roaster       *store.Roaster          `json:"roaster"`
	ReviewSummary store.ShopReviewSummary `json:"review_summary"`
	MyReview      *store.ShopReview       `json:"my_review"`
	MyNote        any                     `json:"my_note"`
	Photos        []photoResponse         `json:"photos"`
}

func (s *Server) handleListShops(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var shopQuery service.ShopQuery
	shopQuery.Cursor = q.Get("cursor")
	shopQuery.Query = q.Get("q")
	if raw := strings.TrimSpace(q.Get("limit")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 100 {
			WriteProblem(w, Problem{
				Type:   "https://coffeelog.local/problems/validation",
				Title:  "Validation Failed",
				Status: http.StatusUnprocessableEntity,
				Detail: "limit must be between 1 and 100",
			})
			return
		}
		shopQuery.Limit = n
	}
	if sf := strings.TrimSpace(q.Get("stay_format")); sf != "" {
		shopQuery.StayFormat = &sf
	}
	if city := strings.TrimSpace(q.Get("city")); city != "" {
		shopQuery.City = &city
	}
	for _, pair := range []struct {
		key string
		dst **bool
	}{
		{"open_now", &shopQuery.OpenNow},
		{"has_wifi", &shopQuery.HasWifi},
		{"has_outdoor_seating", &shopQuery.HasOutdoorSeating},
	} {
		if raw := strings.TrimSpace(q.Get(pair.key)); raw != "" {
			b, err := strconv.ParseBool(raw)
			if err != nil {
				WriteProblem(w, Problem{
					Type:   "https://coffeelog.local/problems/validation",
					Title:  "Validation Failed",
					Status: http.StatusUnprocessableEntity,
					Detail: pair.key + " must be a boolean",
				})
				return
			}
			*pair.dst = &b
		}
	}

	items, nextCursor, err := s.shops.ListShops(r.Context(), shopQuery)
	if err != nil {
		s.writeShopError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, struct {
		Items []store.Shop `json:"items"`
		Page  pageMeta     `json:"page"`
	}{
		Items: items,
		Page:  toPageMeta(nextCursor),
	})
}

func (s *Server) handleCreateShop(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeUnauthorized(w, "authentication required")
		return
	}
	var req createShopRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	created, err := s.shops.CreateShop(r.Context(), service.CreateShopInput{
		Name:            req.Name,
		BrandGroup:      req.BrandGroup,
		RoasterID:       req.RoasterID,
		Status:          req.Status,
		StayFormat:      req.StayFormat,
		AddressLine1:    req.AddressLine1,
		AddressLine2:    req.AddressLine2,
		Neighborhood:    req.Neighborhood,
		City:            req.City,
		Region:          req.Region,
		PostalCode:      req.PostalCode,
		CountryCode:     req.CountryCode,
		Lat:             req.Lat,
		Lng:             req.Lng,
		Timezone:        req.Timezone,
		WebsiteURL:      req.WebsiteURL,
		InstagramHandle: req.InstagramHandle,
		MapsURL:         req.MapsURL,
		Facts:           req.Facts,
		Offerings:       req.Offerings,
		Equipment:       req.Equipment,
		ChangeSummary:   req.ChangeSummary,
	}, user.ID)
	if err != nil {
		s.writeShopError(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, created)
}

func (s *Server) handleGetShopDetail(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeUnauthorized(w, "authentication required")
		return
	}
	shop, err := s.shops.GetShop(r.Context(), r.PathValue("shopId"))
	if err != nil {
		s.writeShopError(w, err)
		return
	}

	photos := s.listVisiblePhotos(r.Context(), "shop", shop.ID, user.ID)

	var roaster *store.Roaster
	if shop.RoasterID != nil && s.catalog != nil {
		loaded, err := s.catalog.GetRoaster(r.Context(), *shop.RoasterID)
		if err == nil {
			roaster = loaded
		} else if !errors.Is(err, store.ErrNotFound) {
			s.logger.Error("load shop roaster failed", "error", err)
		}
	}

	var reviewSummary store.ShopReviewSummary
	var myReview *store.ShopReview
	if s.reviews != nil {
		summary, err := s.reviews.GetShopReviewSummary(r.Context(), shop.ID)
		if err != nil {
			s.logger.Error("load shop review summary failed", "error", err)
		} else {
			reviewSummary = summary
		}
		mine, err := s.reviews.GetShopReviewByUser(r.Context(), shop.ID, user.ID)
		if err == nil {
			myReview = mine
		} else if !errors.Is(err, store.ErrNotFound) {
			s.logger.Error("load caller shop review failed", "error", err)
		}
	}

	WriteJSON(w, http.StatusOK, shopDetailResponse{
		Shop:          shop,
		Roaster:       roaster,
		ReviewSummary: reviewSummary,
		MyReview:      myReview,
		MyNote:        s.loadMyNote(r.Context(), user.ID, store.NoteTargetShop, shop.ID),
		Photos:        photos,
	})
}

func (s *Server) handleUpdateShop(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeUnauthorized(w, "authentication required")
		return
	}
	var req updateShopRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	updated, err := s.shops.UpdateShop(r.Context(), r.PathValue("shopId"), service.UpdateShopInput{
		Version:         req.Version,
		Name:            req.Name,
		BrandGroup:      req.BrandGroup,
		RoasterID:       req.RoasterID,
		Status:          req.Status,
		StayFormat:      req.StayFormat,
		AddressLine1:    req.AddressLine1,
		AddressLine2:    req.AddressLine2,
		Neighborhood:    req.Neighborhood,
		City:            req.City,
		Region:          req.Region,
		PostalCode:      req.PostalCode,
		CountryCode:     req.CountryCode,
		Lat:             req.Lat,
		Lng:             req.Lng,
		Timezone:        req.Timezone,
		WebsiteURL:      req.WebsiteURL,
		InstagramHandle: req.InstagramHandle,
		MapsURL:         req.MapsURL,
		Facts:           req.Facts,
		Offerings:       req.Offerings,
		Equipment:       req.Equipment,
		ChangeSummary:   req.ChangeSummary,
	}, user.ID)
	if err != nil {
		s.writeShopError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, updated)
}

func (s *Server) handleReplaceShopHours(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeUnauthorized(w, "authentication required")
		return
	}
	var req replaceShopHoursRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	updated, err := s.shops.ReplaceShopHours(r.Context(), r.PathValue("shopId"), req.Version, req.Intervals, req.SpecialHoursNote, user.ID)
	if err != nil {
		s.writeShopError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, shopHoursResponse{
		Intervals:        updated.Hours,
		SpecialHoursNote: updated.SpecialHoursNote,
		OpenNow:          updated.OpenNow,
		Version:          updated.Version,
	})
}

func (s *Server) handleListShopRevisions(w http.ResponseWriter, r *http.Request) {
	limit := 25
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 100 {
			WriteProblem(w, Problem{
				Type:   "https://coffeelog.local/problems/validation",
				Title:  "Validation Failed",
				Status: http.StatusUnprocessableEntity,
				Detail: "limit must be between 1 and 100",
			})
			return
		}
		limit = n
	}
	items, nextCursor, err := s.shops.ListShopRevisions(r.Context(), r.PathValue("shopId"), limit, r.URL.Query().Get("cursor"))
	if err != nil {
		s.writeShopError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, struct {
		Items []store.EntityRevision `json:"items"`
		Page  pageMeta               `json:"page"`
	}{
		Items: items,
		Page:  toPageMeta(nextCursor),
	})
}

func (s *Server) writeShopError(w http.ResponseWriter, err error) {
	var verr *service.ValidationError
	switch {
	case errors.As(err, &verr):
		fields := make([]FieldError, 0, len(verr.Fields))
		for _, f := range verr.Fields {
			fields = append(fields, FieldError{Field: f.Field, Message: f.Message})
		}
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/validation",
			Title:  "Validation Failed",
			Status: http.StatusUnprocessableEntity,
			Detail: verr.Error(),
			Errors: fields,
		})
	case errors.Is(err, store.ErrNotFound):
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/not-found",
			Title:  "Not Found",
			Status: http.StatusNotFound,
			Detail: "shop not found",
		})
	case errors.Is(err, store.ErrConflict):
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/conflict",
			Title:  "Conflict",
			Status: http.StatusConflict,
			Detail: "shop version conflict; reload and retry",
		})
	default:
		s.logger.Error("shop request failed", "error", err)
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/internal-error",
			Title:  "Internal Server Error",
			Status: http.StatusInternalServerError,
			Detail: "an unexpected error occurred",
		})
	}
}
