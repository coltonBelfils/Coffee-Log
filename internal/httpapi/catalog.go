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

type createRoasterRequest struct {
	Name          string  `json:"name"`
	City          *string `json:"city"`
	Region        *string `json:"region"`
	CountryCode   *string `json:"country_code"`
	WebsiteURL    *string `json:"website_url"`
	Description   *string `json:"description"`
	ChangeSummary *string `json:"change_summary"`
}

type updateRoasterRequest struct {
	Version       int                      `json:"version"`
	Name          service.Optional[string] `json:"name"`
	City          service.Optional[string] `json:"city"`
	Region        service.Optional[string] `json:"region"`
	CountryCode   service.Optional[string] `json:"country_code"`
	WebsiteURL    service.Optional[string] `json:"website_url"`
	Description   service.Optional[string] `json:"description"`
	ChangeSummary *string                  `json:"change_summary"`
}

type roasterDetailResponse struct {
	Roaster *store.Roaster  `json:"roaster"`
	MyNote  any             `json:"my_note"`
	Photos  []photoResponse `json:"photos"`
}

type createBeanRequest struct {
	RoasterID           string             `json:"roaster_id"`
	Name                string             `json:"name"`
	RoastLevel          *string            `json:"roast_level"`
	RoastStyle          *string            `json:"roast_style"`
	ProcessingMethod    *string            `json:"processing_method"`
	Varietal            *string            `json:"varietal"`
	IsBlend             bool               `json:"is_blend"`
	IsDecaf             bool               `json:"is_decaf"`
	DecafMethod         *string            `json:"decaf_method"`
	RoasterTastingNotes []string           `json:"roaster_tasting_notes"`
	Origins             []store.BeanOrigin `json:"origins"`
	Status              string             `json:"status"`
	Description         *string            `json:"description"`
	ChangeSummary       *string            `json:"change_summary"`
}

type updateBeanRequest struct {
	Version             int                                  `json:"version"`
	RoasterID           service.Optional[string]             `json:"roaster_id"`
	Name                service.Optional[string]             `json:"name"`
	RoastLevel          service.Optional[string]             `json:"roast_level"`
	RoastStyle          service.Optional[string]             `json:"roast_style"`
	ProcessingMethod    service.Optional[string]             `json:"processing_method"`
	Varietal            service.Optional[string]             `json:"varietal"`
	IsBlend             service.Optional[bool]               `json:"is_blend"`
	IsDecaf             service.Optional[bool]               `json:"is_decaf"`
	DecafMethod         service.Optional[string]             `json:"decaf_method"`
	RoasterTastingNotes service.Optional[[]string]           `json:"roaster_tasting_notes"`
	Origins             service.Optional[[]store.BeanOrigin] `json:"origins"`
	Status              service.Optional[string]             `json:"status"`
	Description         service.Optional[string]             `json:"description"`
	ChangeSummary       *string                              `json:"change_summary"`
}

type beanDetailResponse struct {
	Bean          *store.Bean             `json:"bean"`
	Roaster       *store.Roaster          `json:"roaster,omitempty"`
	ReviewSummary store.BeanReviewSummary `json:"review_summary"`
	MyReview      *store.BeanReview       `json:"my_review"`
	MyNote        any                     `json:"my_note"`
	Photos        []photoResponse         `json:"photos"`
	Shops         []store.ShopBean        `json:"shops"`
}

type upsertShopBeanRequest struct {
	BeanID        string  `json:"bean_id"`
	Availability  string  `json:"availability"`
	BagSizeGrams  *int    `json:"bag_size_grams"`
	BagPriceCents *int    `json:"bag_price_cents"`
	Currency      *string `json:"currency"`
}

func (s *Server) handleListRoasters(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit := 25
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
		limit = n
	}

	items, nextCursor, err := s.catalog.ListRoasters(r.Context(), limit, q.Get("cursor"), q.Get("q"))
	if err != nil {
		s.writeCatalogError(w, err, "roaster")
		return
	}
	WriteJSON(w, http.StatusOK, struct {
		Items []store.Roaster `json:"items"`
		Page  pageMeta        `json:"page"`
	}{
		Items: items,
		Page:  toPageMeta(nextCursor),
	})
}

func (s *Server) handleCreateRoaster(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeUnauthorized(w, "authentication required")
		return
	}
	var req createRoasterRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	created, err := s.catalog.CreateRoaster(r.Context(), service.CreateRoasterInput{
		Name:          req.Name,
		City:          req.City,
		Region:        req.Region,
		CountryCode:   req.CountryCode,
		WebsiteURL:    req.WebsiteURL,
		Description:   req.Description,
		ChangeSummary: req.ChangeSummary,
	}, user.ID)
	if err != nil {
		s.writeCatalogError(w, err, "roaster")
		return
	}
	WriteJSON(w, http.StatusCreated, created)
}

func (s *Server) handleGetRoasterDetail(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeUnauthorized(w, "authentication required")
		return
	}
	roaster, err := s.catalog.GetRoaster(r.Context(), r.PathValue("roasterId"))
	if err != nil {
		s.writeCatalogError(w, err, "roaster")
		return
	}
	photos := s.listVisiblePhotos(r.Context(), "roaster", roaster.ID, user.ID)
	WriteJSON(w, http.StatusOK, roasterDetailResponse{
		Roaster: roaster,
		MyNote:  s.loadMyNote(r.Context(), user.ID, store.NoteTargetRoaster, roaster.ID),
		Photos:  photos,
	})
}

func (s *Server) handleUpdateRoaster(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeUnauthorized(w, "authentication required")
		return
	}
	var req updateRoasterRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	updated, err := s.catalog.UpdateRoaster(r.Context(), r.PathValue("roasterId"), service.UpdateRoasterInput{
		Version:       req.Version,
		Name:          req.Name,
		City:          req.City,
		Region:        req.Region,
		CountryCode:   req.CountryCode,
		WebsiteURL:    req.WebsiteURL,
		Description:   req.Description,
		ChangeSummary: req.ChangeSummary,
	}, user.ID)
	if err != nil {
		s.writeCatalogError(w, err, "roaster")
		return
	}
	WriteJSON(w, http.StatusOK, updated)
}

func (s *Server) handleListBeans(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var beanQuery service.BeanQuery
	beanQuery.Cursor = q.Get("cursor")
	beanQuery.Query = q.Get("q")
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
		beanQuery.Limit = n
	}
	for _, pair := range []struct {
		key string
		dst **string
	}{
		{"roaster_id", &beanQuery.RoasterID},
		{"roast_level", &beanQuery.RoastLevel},
		{"roast_style", &beanQuery.RoastStyle},
		{"processing_method", &beanQuery.ProcessingMethod},
		{"status", &beanQuery.Status},
		{"origin_country", &beanQuery.OriginCountry},
		{"tasting_note", &beanQuery.TastingNote},
	} {
		if val := strings.TrimSpace(q.Get(pair.key)); val != "" {
			v := val
			*pair.dst = &v
		}
	}
	for _, pair := range []struct {
		key string
		dst **bool
	}{
		{"is_decaf", &beanQuery.IsDecaf},
		{"is_blend", &beanQuery.IsBlend},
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

	items, nextCursor, err := s.catalog.ListBeans(r.Context(), beanQuery)
	if err != nil {
		s.writeCatalogError(w, err, "bean")
		return
	}
	WriteJSON(w, http.StatusOK, struct {
		Items []store.Bean `json:"items"`
		Page  pageMeta     `json:"page"`
	}{
		Items: items,
		Page:  toPageMeta(nextCursor),
	})
}

func (s *Server) handleCreateBean(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeUnauthorized(w, "authentication required")
		return
	}
	var req createBeanRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	created, err := s.catalog.CreateBean(r.Context(), service.CreateBeanInput{
		RoasterID:           req.RoasterID,
		Name:                req.Name,
		RoastLevel:          req.RoastLevel,
		RoastStyle:          req.RoastStyle,
		ProcessingMethod:    req.ProcessingMethod,
		Varietal:            req.Varietal,
		IsBlend:             req.IsBlend,
		IsDecaf:             req.IsDecaf,
		DecafMethod:         req.DecafMethod,
		RoasterTastingNotes: req.RoasterTastingNotes,
		Origins:             req.Origins,
		Status:              req.Status,
		Description:         req.Description,
		ChangeSummary:       req.ChangeSummary,
	}, user.ID)
	if err != nil {
		s.writeCatalogError(w, err, "bean")
		return
	}
	WriteJSON(w, http.StatusCreated, created)
}

func (s *Server) handleGetBeanDetail(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeUnauthorized(w, "authentication required")
		return
	}
	bean, err := s.catalog.GetBean(r.Context(), r.PathValue("beanId"))
	if err != nil {
		s.writeCatalogError(w, err, "bean")
		return
	}
	roaster, err := s.catalog.GetRoaster(r.Context(), bean.RoasterID)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		s.logger.Error("load bean roaster failed", "error", err)
	}
	shops, err := s.catalog.ListBeanShops(r.Context(), bean.ID)
	if err != nil {
		s.logger.Error("load bean shops failed", "error", err)
		shops = []store.ShopBean{}
	}
	photos := s.listVisiblePhotos(r.Context(), "bean", bean.ID, user.ID)

	var reviewSummary store.BeanReviewSummary
	var myReview *store.BeanReview
	if s.reviews != nil {
		if sum, err := s.reviews.GetBeanReviewSummary(r.Context(), bean.ID); err == nil {
			reviewSummary = sum
		} else {
			s.logger.Error("load bean review summary failed", "error", err)
		}
		mine, err := s.reviews.GetBeanReviewByUser(r.Context(), bean.ID, user.ID)
		if err == nil {
			myReview = mine
		} else if !errors.Is(err, store.ErrNotFound) {
			s.logger.Error("load caller bean review failed", "error", err)
		}
	}

	WriteJSON(w, http.StatusOK, beanDetailResponse{
		Bean:          bean,
		Roaster:       roaster,
		ReviewSummary: reviewSummary,
		MyReview:      myReview,
		MyNote:        s.loadMyNote(r.Context(), user.ID, store.NoteTargetBean, bean.ID),
		Photos:        photos,
		Shops:         shops,
	})
}

func (s *Server) handleUpdateBean(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeUnauthorized(w, "authentication required")
		return
	}
	var req updateBeanRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	updated, err := s.catalog.UpdateBean(r.Context(), r.PathValue("beanId"), service.UpdateBeanInput{
		Version:             req.Version,
		RoasterID:           req.RoasterID,
		Name:                req.Name,
		RoastLevel:          req.RoastLevel,
		RoastStyle:          req.RoastStyle,
		ProcessingMethod:    req.ProcessingMethod,
		Varietal:            req.Varietal,
		IsBlend:             req.IsBlend,
		IsDecaf:             req.IsDecaf,
		DecafMethod:         req.DecafMethod,
		RoasterTastingNotes: req.RoasterTastingNotes,
		Origins:             req.Origins,
		Status:              req.Status,
		Description:         req.Description,
		ChangeSummary:       req.ChangeSummary,
	}, user.ID)
	if err != nil {
		s.writeCatalogError(w, err, "bean")
		return
	}
	WriteJSON(w, http.StatusOK, updated)
}

func (s *Server) handleListShopBeans(w http.ResponseWriter, r *http.Request) {
	items, err := s.catalog.ListShopBeans(r.Context(), r.PathValue("shopId"))
	if err != nil {
		s.writeCatalogError(w, err, "shop")
		return
	}
	WriteJSON(w, http.StatusOK, struct {
		Items []store.ShopBean `json:"items"`
	}{
		Items: items,
	})
}

func (s *Server) handleLinkShopBean(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeUnauthorized(w, "authentication required")
		return
	}
	var req upsertShopBeanRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	saved, err := s.catalog.UpsertShopBean(r.Context(), service.UpsertShopBeanInput{
		ShopID:        r.PathValue("shopId"),
		BeanID:        req.BeanID,
		Availability:  req.Availability,
		BagSizeGrams:  req.BagSizeGrams,
		BagPriceCents: req.BagPriceCents,
		Currency:      req.Currency,
	}, user.ID)
	if err != nil {
		s.writeCatalogError(w, err, "shop")
		return
	}
	WriteJSON(w, http.StatusCreated, saved)
}

func (s *Server) handleUpdateShopBean(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeUnauthorized(w, "authentication required")
		return
	}
	var req upsertShopBeanRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	saved, err := s.catalog.UpsertShopBean(r.Context(), service.UpsertShopBeanInput{
		ShopID:        r.PathValue("shopId"),
		BeanID:        r.PathValue("beanId"),
		Availability:  req.Availability,
		BagSizeGrams:  req.BagSizeGrams,
		BagPriceCents: req.BagPriceCents,
		Currency:      req.Currency,
	}, user.ID)
	if err != nil {
		s.writeCatalogError(w, err, "shop or bean")
		return
	}
	WriteJSON(w, http.StatusOK, saved)
}

func (s *Server) handleRemoveShopBean(w http.ResponseWriter, r *http.Request) {
	if err := s.catalog.DeleteShopBean(r.Context(), r.PathValue("shopId"), r.PathValue("beanId")); err != nil {
		s.writeCatalogError(w, err, "shop bean link")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) writeCatalogError(w http.ResponseWriter, err error, entity string) {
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
	case errors.Is(err, store.ErrInvalidRef):
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/validation",
			Title:  "Validation Failed",
			Status: http.StatusUnprocessableEntity,
			Detail: "referenced entity does not exist",
		})
	case errors.Is(err, store.ErrNotFound):
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/not-found",
			Title:  "Not Found",
			Status: http.StatusNotFound,
			Detail: entity + " not found",
		})
	case errors.Is(err, store.ErrConflict):
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/conflict",
			Title:  "Conflict",
			Status: http.StatusConflict,
			Detail: entity + " version conflict; reload and retry",
		})
	default:
		s.logger.Error("catalog request failed", "entity", entity, "error", err)
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/internal-error",
			Title:  "Internal Server Error",
			Status: http.StatusInternalServerError,
			Detail: "an unexpected error occurred",
		})
	}
}
