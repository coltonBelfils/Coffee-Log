package httpapi

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"coffeelog/internal/auth"
	"coffeelog/internal/id"
	"coffeelog/internal/service"
	"coffeelog/internal/store"
)

const (
	maxMenuDescriptionRunes = 2000
	maxMenuItemReviewRunes  = 5000
)

var validMenuAvailabilities = map[string]bool{
	store.MenuAvailabilityPermanent:    true,
	store.MenuAvailabilitySeasonal:     true,
	store.MenuAvailabilityDiscontinued: true,
}

type createMenuItemRequest struct {
	BeanID        *string `json:"bean_id"`
	Category      string  `json:"category"`
	Name          string  `json:"name"`
	Description   *string `json:"description"`
	PriceCents    *int    `json:"price_cents"`
	Currency      *string `json:"currency"`
	Availability  string  `json:"availability"`
	ChangeSummary *string `json:"change_summary"`
}

type updateMenuItemRequest struct {
	Version       int                      `json:"version"`
	BeanID        service.Optional[string] `json:"bean_id"`
	Category      service.Optional[string] `json:"category"`
	Name          service.Optional[string] `json:"name"`
	Description   service.Optional[string] `json:"description"`
	PriceCents    service.Optional[int]    `json:"price_cents"`
	Currency      service.Optional[string] `json:"currency"`
	Availability  service.Optional[string] `json:"availability"`
	ChangeSummary *string                  `json:"change_summary"`
}

type menuItemDetailResponse struct {
	MenuItem      *store.MenuItem              `json:"menu_item"`
	ReviewSummary store.MenuItemReviewSummary  `json:"review_summary"`
	MyReview      *store.MenuItemReview        `json:"my_review"`
	MyNote        any                          `json:"my_note"`
	Photos        []photoResponse              `json:"photos"`
}

type upsertMenuItemReviewRequest struct {
	Visibility      string  `json:"visibility"`
	Rating          *int    `json:"rating"`
	WouldOrderAgain *bool   `json:"would_order_again"`
	Body            *string `json:"body"`
}

func validateMenuItem(m *store.MenuItem) []FieldError {
	var errs []FieldError
	catLen := utf8.RuneCountInString(m.Category)
	if catLen == 0 || catLen > 80 {
		errs = append(errs, FieldError{Field: "category", Message: "must be between 1 and 80 characters"})
	}
	nameLen := utf8.RuneCountInString(m.Name)
	if nameLen == 0 || nameLen > 200 {
		errs = append(errs, FieldError{Field: "name", Message: "must be between 1 and 200 characters"})
	}
	if m.Description != nil && utf8.RuneCountInString(*m.Description) > maxMenuDescriptionRunes {
		errs = append(errs, FieldError{Field: "description", Message: "must be at most 2000 characters"})
	}
	if m.PriceCents != nil && *m.PriceCents < 0 {
		errs = append(errs, FieldError{Field: "price_cents", Message: "must be >= 0"})
	}
	if m.Currency != nil && len(*m.Currency) != 3 {
		errs = append(errs, FieldError{Field: "currency", Message: "must be a 3-letter ISO currency code"})
	}
	if !validMenuAvailabilities[m.Availability] {
		errs = append(errs, FieldError{Field: "availability", Message: "must be permanent, seasonal, or discontinued"})
	}
	return errs
}

func upperCurrencyPtr(p *string) *string {
	n := normalizeOptionalText(p)
	if n == nil {
		return nil
	}
	u := strings.ToUpper(*n)
	return &u
}

func (s *Server) handleListShopMenuItems(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeUnauthorized(w, "authentication required")
		return
	}
	shopID := r.PathValue("shopId")
	items, err := s.menu.ListShopMenuItems(r.Context(), shopID)
	if err != nil {
		s.writeMenuError(w, err, "shop not found")
		return
	}

	summaries := make(map[string]store.MenuItemReviewSummary)
	myReviews := make(map[string]store.MenuItemReview)
	if s.reviews != nil {
		if loaded, err := s.reviews.GetMenuItemReviewSummariesByShop(r.Context(), shopID); err == nil {
			summaries = loaded
		} else {
			s.logger.Error("load menu item summaries failed", "error", err)
		}
		if mine, err := s.reviews.GetUserMenuItemReviewsByShop(r.Context(), shopID, user.ID); err == nil {
			myReviews = mine
		} else {
			s.logger.Error("load caller menu item reviews failed", "error", err)
		}
	}

	WriteJSON(w, http.StatusOK, struct {
		Items           []store.MenuItem                     `json:"items"`
		ReviewSummaries map[string]store.MenuItemReviewSummary `json:"review_summaries"`
		MyReviews       map[string]store.MenuItemReview      `json:"my_reviews"`
	}{
		Items:           items,
		ReviewSummaries: summaries,
		MyReviews:       myReviews,
	})
}

func (s *Server) handleCreateMenuItem(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeUnauthorized(w, "authentication required")
		return
	}
	var req createMenuItemRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	availability := strings.TrimSpace(req.Availability)
	if availability == "" {
		availability = store.MenuAvailabilityPermanent
	}
	now := time.Now().UTC()
	item := store.MenuItem{
		ID:           id.MustNew(),
		ShopID:       r.PathValue("shopId"),
		BeanID:       normalizeOptionalText(req.BeanID),
		Category:     strings.TrimSpace(req.Category),
		Name:         strings.TrimSpace(req.Name),
		Description:  normalizeOptionalText(req.Description),
		PriceCents:   req.PriceCents,
		Currency:     upperCurrencyPtr(req.Currency),
		Availability: availability,
		Version:      1,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if fieldErrs := validateMenuItem(&item); len(fieldErrs) > 0 {
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/validation",
			Title:  "Validation Failed",
			Status: http.StatusUnprocessableEntity,
			Detail: "menu item validation failed",
			Errors: fieldErrs,
		})
		return
	}
	created, err := s.menu.CreateMenuItem(r.Context(), item, user.ID, normalizeOptionalText(req.ChangeSummary))
	if err != nil {
		s.writeMenuError(w, err, "shop not found")
		return
	}
	WriteJSON(w, http.StatusCreated, created)
}

func (s *Server) handleGetMenuItem(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeUnauthorized(w, "authentication required")
		return
	}
	item, err := s.menu.GetMenuItemByID(r.Context(), r.PathValue("itemId"))
	if err != nil {
		s.writeMenuError(w, err, "menu item not found")
		return
	}

	var reviewSummary store.MenuItemReviewSummary
	var myReview *store.MenuItemReview
	if s.reviews != nil {
		if sum, err := s.reviews.GetMenuItemReviewSummary(r.Context(), item.ID); err == nil {
			reviewSummary = sum
		} else {
			s.logger.Error("load menu item review summary failed", "error", err)
		}
		mine, err := s.reviews.GetMenuItemReviewByUser(r.Context(), item.ID, user.ID)
		if err == nil {
			myReview = mine
		} else if !errors.Is(err, store.ErrNotFound) {
			s.logger.Error("load caller menu item review failed", "error", err)
		}
	}

	WriteJSON(w, http.StatusOK, menuItemDetailResponse{
		MenuItem:      item,
		ReviewSummary: reviewSummary,
		MyReview:      myReview,
		MyNote:        s.loadMyNote(r.Context(), user.ID, store.NoteTargetMenuItem, item.ID),
		Photos:        s.listVisiblePhotos(r.Context(), "menu_item", item.ID, user.ID),
	})
}

func (s *Server) handleUpdateMenuItem(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeUnauthorized(w, "authentication required")
		return
	}
	var req updateMenuItemRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.Version < 1 {
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/validation",
			Title:  "Validation Failed",
			Status: http.StatusUnprocessableEntity,
			Detail: "version must be >= 1",
			Errors: []FieldError{{Field: "version", Message: "must be >= 1"}},
		})
		return
	}
	current, err := s.menu.GetMenuItemByID(r.Context(), r.PathValue("itemId"))
	if err != nil {
		s.writeMenuError(w, err, "menu item not found")
		return
	}
	if current.Version != req.Version {
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/conflict",
			Title:  "Conflict",
			Status: http.StatusConflict,
			Detail: "menu item version conflict; reload and retry",
		})
		return
	}

	updated := *current
	if req.BeanID.Set {
		updated.BeanID = normalizeOptionalText(req.BeanID.Value)
	}
	if req.Category.Set {
		if req.Category.Value == nil {
			WriteProblem(w, Problem{
				Type:   "https://coffeelog.local/problems/validation",
				Title:  "Validation Failed",
				Status: http.StatusUnprocessableEntity,
				Detail: "category cannot be null",
				Errors: []FieldError{{Field: "category", Message: "cannot be null"}},
			})
			return
		}
		updated.Category = strings.TrimSpace(*req.Category.Value)
	}
	if req.Name.Set {
		if req.Name.Value == nil {
			WriteProblem(w, Problem{
				Type:   "https://coffeelog.local/problems/validation",
				Title:  "Validation Failed",
				Status: http.StatusUnprocessableEntity,
				Detail: "name cannot be null",
				Errors: []FieldError{{Field: "name", Message: "cannot be null"}},
			})
			return
		}
		updated.Name = strings.TrimSpace(*req.Name.Value)
	}
	if req.Description.Set {
		updated.Description = normalizeOptionalText(req.Description.Value)
	}
	if req.PriceCents.Set {
		updated.PriceCents = req.PriceCents.Value
	}
	if req.Currency.Set {
		updated.Currency = upperCurrencyPtr(req.Currency.Value)
	}
	if req.Availability.Set {
		if req.Availability.Value == nil {
			WriteProblem(w, Problem{
				Type:   "https://coffeelog.local/problems/validation",
				Title:  "Validation Failed",
				Status: http.StatusUnprocessableEntity,
				Detail: "availability cannot be null",
				Errors: []FieldError{{Field: "availability", Message: "cannot be null"}},
			})
			return
		}
		updated.Availability = strings.TrimSpace(*req.Availability.Value)
	}

	if fieldErrs := validateMenuItem(&updated); len(fieldErrs) > 0 {
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/validation",
			Title:  "Validation Failed",
			Status: http.StatusUnprocessableEntity,
			Detail: "menu item validation failed",
			Errors: fieldErrs,
		})
		return
	}
	updated.UpdatedAt = time.Now().UTC()
	saved, err := s.menu.UpdateMenuItem(r.Context(), req.Version, updated, user.ID, normalizeOptionalText(req.ChangeSummary))
	if err != nil {
		s.writeMenuError(w, err, "menu item not found")
		return
	}
	WriteJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeleteMenuItem(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeUnauthorized(w, "authentication required")
		return
	}
	item, err := s.menu.GetMenuItemByID(r.Context(), r.PathValue("itemId"))
	if err != nil {
		s.writeMenuError(w, err, "menu item not found")
		return
	}
	isCreator := item.CreatedBy != nil && *item.CreatedBy == user.ID
	if !isCreator && user.Role != store.RoleAdmin {
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/forbidden",
			Title:  "Forbidden",
			Status: http.StatusForbidden,
			Detail: "only the creator or an admin can delete this menu item",
		})
		return
	}
	if err := s.menu.DeleteMenuItem(r.Context(), item.ID); err != nil {
		s.writeMenuError(w, err, "menu item not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleListMenuItemReviews(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeUnauthorized(w, "authentication required")
		return
	}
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
	cursor, err := store.DecodeShopReviewCursor(strings.TrimSpace(r.URL.Query().Get("cursor")))
	if err != nil {
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/validation",
			Title:  "Validation Failed",
			Status: http.StatusUnprocessableEntity,
			Detail: "invalid cursor",
		})
		return
	}
	items, nextCursor, err := s.reviews.ListVisibleMenuItemReviews(r.Context(), r.PathValue("itemId"), user.ID, limit, cursor)
	if err != nil {
		s.writeReviewError(w, err, "menu item not found")
		return
	}
	WriteJSON(w, http.StatusOK, struct {
		Items []store.MenuItemReview `json:"items"`
		Page  pageMeta               `json:"page"`
	}{
		Items: items,
		Page:  toPageMeta(store.EncodeShopReviewCursor(nextCursor)),
	})
}

func (s *Server) handleGetMyMenuItemReview(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeUnauthorized(w, "authentication required")
		return
	}
	review, err := s.reviews.GetMenuItemReviewByUser(r.Context(), r.PathValue("itemId"), user.ID)
	if err != nil {
		s.writeReviewError(w, err, "menu item review not found")
		return
	}
	WriteJSON(w, http.StatusOK, review)
}

func (s *Server) handleUpsertMyMenuItemReview(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeUnauthorized(w, "authentication required")
		return
	}
	var req upsertMenuItemReviewRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	var errs []FieldError
	visibility := strings.TrimSpace(req.Visibility)
	if visibility == "" {
		visibility = store.VisibilityPublic
	}
	if visibility != store.VisibilityPublic && visibility != store.VisibilityPrivate {
		errs = append(errs, FieldError{Field: "visibility", Message: "must be public or private"})
	}
	if req.Rating != nil && (*req.Rating < 1 || *req.Rating > 3) {
		errs = append(errs, FieldError{Field: "rating", Message: "must be 1, 2, 3, or null"})
	}
	req.Body = normalizeOptionalText(req.Body)
	if req.Body != nil && utf8.RuneCountInString(*req.Body) > maxMenuItemReviewRunes {
		errs = append(errs, FieldError{Field: "body", Message: "must be at most 5000 characters"})
	}
	if len(errs) > 0 {
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/validation",
			Title:  "Validation Failed",
			Status: http.StatusUnprocessableEntity,
			Detail: "menu item review validation failed",
			Errors: errs,
		})
		return
	}
	saved, err := s.reviews.UpsertMenuItemReview(r.Context(), &store.MenuItemReview{
		MenuItemID:      r.PathValue("itemId"),
		UserID:          user.ID,
		Visibility:      visibility,
		Rating:          req.Rating,
		WouldOrderAgain: req.WouldOrderAgain,
		Body:            req.Body,
	})
	if err != nil {
		s.writeReviewError(w, err, "menu item not found")
		return
	}
	WriteJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeleteMyMenuItemReview(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeUnauthorized(w, "authentication required")
		return
	}
	if err := s.reviews.DeleteMenuItemReview(r.Context(), r.PathValue("itemId"), user.ID); err != nil {
		s.writeReviewError(w, err, "menu item review not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) writeMenuError(w http.ResponseWriter, err error, notFoundDetail string) {
	switch {
	case errors.Is(err, store.ErrInvalidRef):
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/validation",
			Title:  "Validation Failed",
			Status: http.StatusUnprocessableEntity,
			Detail: "referenced bean does not exist",
			Errors: []FieldError{{Field: "bean_id", Message: "referenced bean not found"}},
		})
	case errors.Is(err, store.ErrNotFound):
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/not-found",
			Title:  "Not Found",
			Status: http.StatusNotFound,
			Detail: notFoundDetail,
		})
	case errors.Is(err, store.ErrConflict):
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/conflict",
			Title:  "Conflict",
			Status: http.StatusConflict,
			Detail: "menu item version conflict; reload and retry",
		})
	default:
		s.logger.Error("menu request failed", "error", err)
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/internal-error",
			Title:  "Internal Server Error",
			Status: http.StatusInternalServerError,
			Detail: "an unexpected error occurred",
		})
	}
}
