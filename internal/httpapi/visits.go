package httpapi

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"coffeelog/internal/auth"
	"coffeelog/internal/service"
	"coffeelog/internal/store"
)

const (
	maxVisitWhatOrderedRunes = 500
	maxVisitNoteRunes        = 5000
)

var validStayDurations = map[string]bool{
	store.StayDurationGrabAndGo: true,
	store.StayDurationShort:     true,
	store.StayDurationExtended:  true,
}

type createVisitRequest struct {
	VisitedAt           string  `json:"visited_at"`
	StayDuration        *string `json:"stay_duration"`
	WhatOrdered         *string `json:"what_ordered"`
	NoiseLevel          *int    `json:"noise_level"`
	SeatingAvailability *int    `json:"seating_availability"`
	WifiReliability     *int    `json:"wifi_reliability"`
	Note                *string `json:"note"`
	Visibility          string  `json:"visibility"`
}

type updateVisitRequest struct {
	VisitedAt           service.Optional[string] `json:"visited_at"`
	StayDuration        service.Optional[string] `json:"stay_duration"`
	WhatOrdered         service.Optional[string] `json:"what_ordered"`
	NoiseLevel          service.Optional[int]    `json:"noise_level"`
	SeatingAvailability service.Optional[int]    `json:"seating_availability"`
	WifiReliability     service.Optional[int]    `json:"wifi_reliability"`
	Note                service.Optional[string] `json:"note"`
	Visibility          service.Optional[string] `json:"visibility"`
}

func validateVisitFields(v *store.Visit) []FieldError {
	var errs []FieldError
	if v.Visibility != store.VisibilityPublic && v.Visibility != store.VisibilityPrivate {
		errs = append(errs, FieldError{Field: "visibility", Message: "must be public or private"})
	}
	if v.StayDuration != nil && !validStayDurations[*v.StayDuration] {
		errs = append(errs, FieldError{Field: "stay_duration", Message: "must be grab_and_go, short, or extended"})
	}
	for _, f := range []struct {
		name string
		val  *int
	}{
		{"noise_level", v.NoiseLevel},
		{"seating_availability", v.SeatingAvailability},
		{"wifi_reliability", v.WifiReliability},
	} {
		if f.val != nil && (*f.val < 1 || *f.val > 3) {
			errs = append(errs, FieldError{Field: f.name, Message: "must be 1, 2, 3, or null"})
		}
	}
	if v.WhatOrdered != nil && utf8.RuneCountInString(*v.WhatOrdered) > maxVisitWhatOrderedRunes {
		errs = append(errs, FieldError{Field: "what_ordered", Message: "must be at most 500 characters"})
	}
	if v.Note != nil && utf8.RuneCountInString(*v.Note) > maxVisitNoteRunes {
		errs = append(errs, FieldError{Field: "note", Message: "must be at most 5000 characters"})
	}
	return errs
}

func parseVisitPagination(w http.ResponseWriter, r *http.Request) (int, *store.VisitCursor, bool) {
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
			return 0, nil, false
		}
		limit = n
	}
	cursor, err := store.DecodeVisitCursor(strings.TrimSpace(r.URL.Query().Get("cursor")))
	if err != nil {
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/validation",
			Title:  "Validation Failed",
			Status: http.StatusUnprocessableEntity,
			Detail: "invalid cursor",
		})
		return 0, nil, false
	}
	return limit, cursor, true
}

func parseRFC3339(raw string) (time.Time, error) {
	t, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(raw))
	if err != nil {
		return time.Time{}, err
	}
	return t.UTC(), nil
}

func (s *Server) handleListMyVisits(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeUnauthorized(w, "authentication required")
		return
	}
	limit, cursor, ok := parseVisitPagination(w, r)
	if !ok {
		return
	}
	items, nextCursor, err := s.visits.ListUserVisits(r.Context(), user.ID, limit, cursor)
	if err != nil {
		s.writeVisitError(w, err, "visits not found")
		return
	}
	WriteJSON(w, http.StatusOK, struct {
		Items []store.Visit `json:"items"`
		Page  pageMeta      `json:"page"`
	}{
		Items: items,
		Page:  toPageMeta(store.EncodeVisitCursor(nextCursor)),
	})
}

func (s *Server) handleListShopVisits(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeUnauthorized(w, "authentication required")
		return
	}
	limit, cursor, ok := parseVisitPagination(w, r)
	if !ok {
		return
	}
	items, nextCursor, err := s.visits.ListShopVisits(r.Context(), r.PathValue("shopId"), user.ID, limit, cursor)
	if err != nil {
		s.writeVisitError(w, err, "shop not found")
		return
	}
	WriteJSON(w, http.StatusOK, struct {
		Items []store.Visit `json:"items"`
		Page  pageMeta      `json:"page"`
	}{
		Items: items,
		Page:  toPageMeta(store.EncodeVisitCursor(nextCursor)),
	})
}

func (s *Server) handleCreateVisit(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeUnauthorized(w, "authentication required")
		return
	}
	var req createVisitRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	visitedAt, err := parseRFC3339(req.VisitedAt)
	if err != nil {
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/validation",
			Title:  "Validation Failed",
			Status: http.StatusUnprocessableEntity,
			Detail: "visited_at must be a valid RFC3339 timestamp",
			Errors: []FieldError{{Field: "visited_at", Message: "must be RFC3339 timestamp"}},
		})
		return
	}
	visibility := strings.TrimSpace(req.Visibility)
	if visibility == "" {
		visibility = store.VisibilityPublic
	}
	visit := store.Visit{
		ShopID:              r.PathValue("shopId"),
		UserID:              user.ID,
		VisitedAt:           visitedAt,
		StayDuration:        normalizeOptionalText(req.StayDuration),
		WhatOrdered:         normalizeOptionalText(req.WhatOrdered),
		NoiseLevel:          req.NoiseLevel,
		SeatingAvailability: req.SeatingAvailability,
		WifiReliability:     req.WifiReliability,
		Note:                normalizeOptionalText(req.Note),
		Visibility:          visibility,
	}
	if fieldErrs := validateVisitFields(&visit); len(fieldErrs) > 0 {
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/validation",
			Title:  "Validation Failed",
			Status: http.StatusUnprocessableEntity,
			Detail: "visit validation failed",
			Errors: fieldErrs,
		})
		return
	}
	created, err := s.visits.CreateVisit(r.Context(), visit)
	if err != nil {
		s.writeVisitError(w, err, "shop not found")
		return
	}
	WriteJSON(w, http.StatusCreated, created)
}

func (s *Server) handleUpdateVisit(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeUnauthorized(w, "authentication required")
		return
	}
	current, err := s.visits.GetVisitByID(r.Context(), r.PathValue("visitId"))
	if err != nil {
		s.writeVisitError(w, err, "visit not found")
		return
	}
	if current.UserID != user.ID {
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/forbidden",
			Title:  "Forbidden",
			Status: http.StatusForbidden,
			Detail: "you can only edit your own visits",
		})
		return
	}
	var req updateVisitRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	updated := *current
	if req.VisitedAt.Set {
		if req.VisitedAt.Value == nil {
			WriteProblem(w, Problem{
				Type:   "https://coffeelog.local/problems/validation",
				Title:  "Validation Failed",
				Status: http.StatusUnprocessableEntity,
				Detail: "visited_at cannot be null",
				Errors: []FieldError{{Field: "visited_at", Message: "cannot be null"}},
			})
			return
		}
		ts, err := parseRFC3339(*req.VisitedAt.Value)
		if err != nil {
			WriteProblem(w, Problem{
				Type:   "https://coffeelog.local/problems/validation",
				Title:  "Validation Failed",
				Status: http.StatusUnprocessableEntity,
				Detail: "visited_at must be a valid RFC3339 timestamp",
				Errors: []FieldError{{Field: "visited_at", Message: "must be RFC3339 timestamp"}},
			})
			return
		}
		updated.VisitedAt = ts
	}
	if req.StayDuration.Set {
		updated.StayDuration = normalizeOptionalText(req.StayDuration.Value)
	}
	if req.WhatOrdered.Set {
		updated.WhatOrdered = normalizeOptionalText(req.WhatOrdered.Value)
	}
	if req.NoiseLevel.Set {
		updated.NoiseLevel = req.NoiseLevel.Value
	}
	if req.SeatingAvailability.Set {
		updated.SeatingAvailability = req.SeatingAvailability.Value
	}
	if req.WifiReliability.Set {
		updated.WifiReliability = req.WifiReliability.Value
	}
	if req.Note.Set {
		updated.Note = normalizeOptionalText(req.Note.Value)
	}
	if req.Visibility.Set {
		if req.Visibility.Value == nil {
			WriteProblem(w, Problem{
				Type:   "https://coffeelog.local/problems/validation",
				Title:  "Validation Failed",
				Status: http.StatusUnprocessableEntity,
				Detail: "visibility cannot be null",
				Errors: []FieldError{{Field: "visibility", Message: "cannot be null"}},
			})
			return
		}
		updated.Visibility = strings.TrimSpace(*req.Visibility.Value)
	}

	if fieldErrs := validateVisitFields(&updated); len(fieldErrs) > 0 {
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/validation",
			Title:  "Validation Failed",
			Status: http.StatusUnprocessableEntity,
			Detail: "visit validation failed",
			Errors: fieldErrs,
		})
		return
	}
	saved, err := s.visits.UpdateVisit(r.Context(), updated)
	if err != nil {
		s.writeVisitError(w, err, "visit not found")
		return
	}
	WriteJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeleteVisit(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeUnauthorized(w, "authentication required")
		return
	}
	current, err := s.visits.GetVisitByID(r.Context(), r.PathValue("visitId"))
	if err != nil {
		s.writeVisitError(w, err, "visit not found")
		return
	}
	if current.UserID != user.ID {
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/forbidden",
			Title:  "Forbidden",
			Status: http.StatusForbidden,
			Detail: "you can only delete your own visits",
		})
		return
	}
	if err := s.visits.DeleteVisit(r.Context(), current.ID); err != nil {
		s.writeVisitError(w, err, "visit not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) writeVisitError(w http.ResponseWriter, err error, notFoundDetail string) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/not-found",
			Title:  "Not Found",
			Status: http.StatusNotFound,
			Detail: notFoundDetail,
		})
	default:
		s.logger.Error("visit request failed", "error", err)
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/internal-error",
			Title:  "Internal Server Error",
			Status: http.StatusInternalServerError,
			Detail: "an unexpected error occurred",
		})
	}
}
