package httpapi

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"coffeelog/internal/auth"
	"coffeelog/internal/store"
)

const (
	maxReviewBodyRunes   = 10000
	maxReviewProsConsLen = 2000
)

type upsertShopReviewRequest struct {
	Visibility          string  `json:"visibility"`
	OverallRating       *int    `json:"overall_rating"`
	CoffeeQuality       *int    `json:"coffee_quality"`
	WouldReturn         *bool   `json:"would_return"`
	WorthADetour        *bool   `json:"worth_a_detour"`
	Atmosphere          *int    `json:"atmosphere"`
	SeatingComfort      *int    `json:"seating_comfort"`
	Workability         *int    `json:"workability"`
	Service             *int    `json:"service"`
	Value               *int    `json:"value"`
	FoodAndMenu         *int    `json:"food_and_menu"`
	NoiseLevel          *int    `json:"noise_level"`
	SeatingAvailability *int    `json:"seating_availability"`
	WifiReliability     *int    `json:"wifi_reliability"`
	Body                *string `json:"body"`
	Pros                *string `json:"pros"`
	Cons                *string `json:"cons"`
}

func normalizeOptionalText(p *string) *string {
	if p == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*p)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func validateShopReviewRequest(req *upsertShopReviewRequest) (string, []FieldError) {
	var errs []FieldError
	visibility := strings.TrimSpace(req.Visibility)
	if visibility == "" {
		visibility = store.VisibilityPublic
	}
	if visibility != store.VisibilityPublic && visibility != store.VisibilityPrivate {
		errs = append(errs, FieldError{
			Field:   "visibility",
			Message: "must be public or private",
		})
	}

	coarseFields := []struct {
		name string
		val  *int
	}{
		{"overall_rating", req.OverallRating},
		{"coffee_quality", req.CoffeeQuality},
		{"atmosphere", req.Atmosphere},
		{"seating_comfort", req.SeatingComfort},
		{"workability", req.Workability},
		{"service", req.Service},
		{"value", req.Value},
		{"food_and_menu", req.FoodAndMenu},
		{"noise_level", req.NoiseLevel},
		{"seating_availability", req.SeatingAvailability},
		{"wifi_reliability", req.WifiReliability},
	}
	for _, f := range coarseFields {
		if f.val != nil && (*f.val < 1 || *f.val > 3) {
			errs = append(errs, FieldError{
				Field:   f.name,
				Message: "must be 1, 2, 3, or null",
			})
		}
	}

	req.Body = normalizeOptionalText(req.Body)
	req.Pros = normalizeOptionalText(req.Pros)
	req.Cons = normalizeOptionalText(req.Cons)

	if req.Body != nil && utf8.RuneCountInString(*req.Body) > maxReviewBodyRunes {
		errs = append(errs, FieldError{Field: "body", Message: "must be at most 10000 characters"})
	}
	if req.Pros != nil && utf8.RuneCountInString(*req.Pros) > maxReviewProsConsLen {
		errs = append(errs, FieldError{Field: "pros", Message: "must be at most 2000 characters"})
	}
	if req.Cons != nil && utf8.RuneCountInString(*req.Cons) > maxReviewProsConsLen {
		errs = append(errs, FieldError{Field: "cons", Message: "must be at most 2000 characters"})
	}
	return visibility, errs
}

func (s *Server) handleListShopReviews(w http.ResponseWriter, r *http.Request) {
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

	items, nextCursor, err := s.reviews.ListVisibleShopReviews(r.Context(), r.PathValue("shopId"), user.ID, limit, cursor)
	if err != nil {
		s.writeReviewError(w, err, "shop or review not found")
		return
	}
	WriteJSON(w, http.StatusOK, struct {
		Items []store.ShopReview `json:"items"`
		Page  pageMeta           `json:"page"`
	}{
		Items: items,
		Page:  toPageMeta(store.EncodeShopReviewCursor(nextCursor)),
	})
}

func (s *Server) handleGetMyShopReview(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeUnauthorized(w, "authentication required")
		return
	}
	review, err := s.reviews.GetShopReviewByUser(r.Context(), r.PathValue("shopId"), user.ID)
	if err != nil {
		s.writeReviewError(w, err, "review not found")
		return
	}
	WriteJSON(w, http.StatusOK, review)
}

func (s *Server) handleUpsertMyShopReview(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeUnauthorized(w, "authentication required")
		return
	}
	var req upsertShopReviewRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	visibility, fieldErrs := validateShopReviewRequest(&req)
	if len(fieldErrs) > 0 {
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/validation",
			Title:  "Validation Failed",
			Status: http.StatusUnprocessableEntity,
			Detail: "review validation failed",
			Errors: fieldErrs,
		})
		return
	}

	saved, err := s.reviews.UpsertShopReview(r.Context(), &store.ShopReview{
		ShopID:              r.PathValue("shopId"),
		UserID:              user.ID,
		Visibility:          visibility,
		OverallRating:       req.OverallRating,
		CoffeeQuality:       req.CoffeeQuality,
		WouldReturn:         req.WouldReturn,
		WorthADetour:        req.WorthADetour,
		Atmosphere:          req.Atmosphere,
		SeatingComfort:      req.SeatingComfort,
		Workability:         req.Workability,
		Service:             req.Service,
		Value:               req.Value,
		FoodAndMenu:         req.FoodAndMenu,
		NoiseLevel:          req.NoiseLevel,
		SeatingAvailability: req.SeatingAvailability,
		WifiReliability:     req.WifiReliability,
		Body:                req.Body,
		Pros:                req.Pros,
		Cons:                req.Cons,
	})
	if err != nil {
		s.writeReviewError(w, err, "shop not found")
		return
	}
	WriteJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeleteMyShopReview(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeUnauthorized(w, "authentication required")
		return
	}
	if err := s.reviews.DeleteShopReview(r.Context(), r.PathValue("shopId"), user.ID); err != nil {
		s.writeReviewError(w, err, "review not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) writeReviewError(w http.ResponseWriter, err error, notFoundDetail string) {
	switch {
	case errors.Is(err, store.ErrInvalidRef):
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/validation",
			Title:  "Validation Failed",
			Status: http.StatusUnprocessableEntity,
			Detail: "referenced entity does not exist",
			Errors: []FieldError{{Field: "purchased_at_shop_id", Message: "referenced shop not found"}},
		})
	case errors.Is(err, store.ErrNotFound):
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/not-found",
			Title:  "Not Found",
			Status: http.StatusNotFound,
			Detail: notFoundDetail,
		})
	default:
		s.logger.Error("review request failed", "error", err)
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/internal-error",
			Title:  "Internal Server Error",
			Status: http.StatusInternalServerError,
			Detail: "an unexpected error occurred",
		})
	}
}

type upsertBeanReviewRequest struct {
	Visibility           string   `json:"visibility"`
	OverallRating        *int     `json:"overall_rating"`
	WouldBuyAgain        *bool    `json:"would_buy_again"`
	SensoryAcidity       *int     `json:"sensory_acidity"`
	SensorySweetness     *int     `json:"sensory_sweetness"`
	SensoryBody          *int     `json:"sensory_body"`
	SensoryClarity       *int     `json:"sensory_clarity"`
	PersonalTastingNotes []string `json:"personal_tasting_notes"`
	BrewMethod           *string  `json:"brew_method"`
	RecipeNotes          *string  `json:"recipe_notes"`
	PurchasedAtShopID    *string  `json:"purchased_at_shop_id"`
	RoastDate            *string  `json:"roast_date"`
	Body                 *string  `json:"body"`
}

func normalizeStringList(raw []string) []string {
	if len(raw) == 0 {
		return []string{}
	}
	seen := make(map[string]bool, len(raw))
	out := make([]string, 0, len(raw))
	for _, s := range raw {
		t := strings.TrimSpace(s)
		if t == "" {
			continue
		}
		k := strings.ToLower(t)
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, t)
	}
	return out
}

func validateBeanReviewRequest(req *upsertBeanReviewRequest) (string, []FieldError) {
	var errs []FieldError
	visibility := strings.TrimSpace(req.Visibility)
	if visibility == "" {
		visibility = store.VisibilityPublic
	}
	if visibility != store.VisibilityPublic && visibility != store.VisibilityPrivate {
		errs = append(errs, FieldError{Field: "visibility", Message: "must be public or private"})
	}
	for _, f := range []struct {
		name string
		val  *int
	}{
		{"overall_rating", req.OverallRating},
		{"sensory_acidity", req.SensoryAcidity},
		{"sensory_sweetness", req.SensorySweetness},
		{"sensory_body", req.SensoryBody},
		{"sensory_clarity", req.SensoryClarity},
	} {
		if f.val != nil && (*f.val < 1 || *f.val > 3) {
			errs = append(errs, FieldError{Field: f.name, Message: "must be 1, 2, 3, or null"})
		}
	}
	req.BrewMethod = normalizeOptionalText(req.BrewMethod)
	req.RecipeNotes = normalizeOptionalText(req.RecipeNotes)
	req.PurchasedAtShopID = normalizeOptionalText(req.PurchasedAtShopID)
	req.RoastDate = normalizeOptionalText(req.RoastDate)
	req.Body = normalizeOptionalText(req.Body)
	req.PersonalTastingNotes = normalizeStringList(req.PersonalTastingNotes)

	if req.RoastDate != nil {
		if _, err := time.Parse("2006-01-02", *req.RoastDate); err != nil {
			errs = append(errs, FieldError{Field: "roast_date", Message: "must use YYYY-MM-DD format"})
		}
	}
	if req.BrewMethod != nil && utf8.RuneCountInString(*req.BrewMethod) > 120 {
		errs = append(errs, FieldError{Field: "brew_method", Message: "must be at most 120 characters"})
	}
	if req.RecipeNotes != nil && utf8.RuneCountInString(*req.RecipeNotes) > 4000 {
		errs = append(errs, FieldError{Field: "recipe_notes", Message: "must be at most 4000 characters"})
	}
	if req.Body != nil && utf8.RuneCountInString(*req.Body) > maxReviewBodyRunes {
		errs = append(errs, FieldError{Field: "body", Message: "must be at most 10000 characters"})
	}
	return visibility, errs
}

func (s *Server) handleListBeanReviews(w http.ResponseWriter, r *http.Request) {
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
	items, nextCursor, err := s.reviews.ListVisibleBeanReviews(r.Context(), r.PathValue("beanId"), user.ID, limit, cursor)
	if err != nil {
		s.writeReviewError(w, err, "bean not found")
		return
	}
	WriteJSON(w, http.StatusOK, struct {
		Items []store.BeanReview `json:"items"`
		Page  pageMeta           `json:"page"`
	}{
		Items: items,
		Page:  toPageMeta(store.EncodeShopReviewCursor(nextCursor)),
	})
}

func (s *Server) handleGetMyBeanReview(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeUnauthorized(w, "authentication required")
		return
	}
	review, err := s.reviews.GetBeanReviewByUser(r.Context(), r.PathValue("beanId"), user.ID)
	if err != nil {
		s.writeReviewError(w, err, "bean review not found")
		return
	}
	WriteJSON(w, http.StatusOK, review)
}

func (s *Server) handleUpsertMyBeanReview(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeUnauthorized(w, "authentication required")
		return
	}
	var req upsertBeanReviewRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	visibility, fieldErrs := validateBeanReviewRequest(&req)
	if len(fieldErrs) > 0 {
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/validation",
			Title:  "Validation Failed",
			Status: http.StatusUnprocessableEntity,
			Detail: "bean review validation failed",
			Errors: fieldErrs,
		})
		return
	}
	saved, err := s.reviews.UpsertBeanReview(r.Context(), &store.BeanReview{
		BeanID:               r.PathValue("beanId"),
		UserID:               user.ID,
		Visibility:           visibility,
		OverallRating:        req.OverallRating,
		WouldBuyAgain:        req.WouldBuyAgain,
		SensoryAcidity:       req.SensoryAcidity,
		SensorySweetness:     req.SensorySweetness,
		SensoryBody:          req.SensoryBody,
		SensoryClarity:       req.SensoryClarity,
		PersonalTastingNotes: req.PersonalTastingNotes,
		BrewMethod:           req.BrewMethod,
		RecipeNotes:          req.RecipeNotes,
		PurchasedAtShopID:    req.PurchasedAtShopID,
		RoastDate:            req.RoastDate,
		Body:                 req.Body,
	})
	if err != nil {
		s.writeReviewError(w, err, "bean not found")
		return
	}
	WriteJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeleteMyBeanReview(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeUnauthorized(w, "authentication required")
		return
	}
	if err := s.reviews.DeleteBeanReview(r.Context(), r.PathValue("beanId"), user.ID); err != nil {
		s.writeReviewError(w, err, "bean review not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
