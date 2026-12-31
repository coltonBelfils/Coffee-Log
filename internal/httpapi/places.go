package httpapi

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"coffeelog/internal/places"
)

func (s *Server) handleSearchPlaces(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	queryText := strings.TrimSpace(q.Get("q"))
	if len([]rune(queryText)) < 2 {
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/validation",
			Title:  "Validation Failed",
			Status: http.StatusUnprocessableEntity,
			Detail: "q must be at least 2 characters",
		})
		return
	}

	var (
		provider places.Provider
		err      error
	)
	providerName := strings.TrimSpace(q.Get("provider"))
	if providerName == "" {
		provider, err = s.places.DefaultProvider()
	} else {
		provider, err = s.places.Get(providerName)
	}
	if err != nil {
		s.writePlacesError(w, err)
		return
	}

	rawLat := strings.TrimSpace(q.Get("lat"))
	rawLng := strings.TrimSpace(q.Get("lng"))
	var lat, lng *float64
	if (rawLat != "") != (rawLng != "") {
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/validation",
			Title:  "Validation Failed",
			Status: http.StatusUnprocessableEntity,
			Detail: "lat and lng must both be provided together",
		})
		return
	}
	if rawLat != "" {
		la, err := strconv.ParseFloat(rawLat, 64)
		if err != nil || la < -90 || la > 90 {
			WriteProblem(w, Problem{
				Type:   "https://coffeelog.local/problems/validation",
				Title:  "Validation Failed",
				Status: http.StatusUnprocessableEntity,
				Detail: "lat must be a number between -90 and 90",
			})
			return
		}
		ln, err := strconv.ParseFloat(rawLng, 64)
		if err != nil || ln < -180 || ln > 180 {
			WriteProblem(w, Problem{
				Type:   "https://coffeelog.local/problems/validation",
				Title:  "Validation Failed",
				Status: http.StatusUnprocessableEntity,
				Detail: "lng must be a number between -180 and 180",
			})
			return
		}
		lat = &la
		lng = &ln
	}

	items, err := provider.Search(r.Context(), places.SearchOptions{
		Query: queryText,
		Lat:   lat,
		Lng:   lng,
	})
	if err != nil {
		s.writePlacesError(w, err)
		return
	}
	if items == nil {
		items = []places.PlaceCandidate{}
	}
	WriteJSON(w, http.StatusOK, struct {
		Items []places.PlaceCandidate `json:"items"`
	}{Items: items})
}

func (s *Server) handleGetPlaceDetail(w http.ResponseWriter, r *http.Request) {
	provider, err := s.places.Get(r.PathValue("provider"))
	if err != nil {
		s.writePlacesError(w, err)
		return
	}
	detail, err := provider.GetDetail(r.Context(), r.PathValue("externalId"))
	if err != nil {
		s.writePlacesError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, detail)
}

func (s *Server) writePlacesError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, places.ErrUnknownProvider), errors.Is(err, places.ErrInvalidQuery):
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/validation",
			Title:  "Validation Failed",
			Status: http.StatusUnprocessableEntity,
			Detail: err.Error(),
		})
	case errors.Is(err, places.ErrProviderNotConfigured):
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/service-unavailable",
			Title:  "Service Unavailable",
			Status: http.StatusServiceUnavailable,
			Detail: err.Error(),
		})
	case errors.Is(err, places.ErrNotFound):
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/not-found",
			Title:  "Not Found",
			Status: http.StatusNotFound,
			Detail: "place not found",
		})
	case errors.Is(err, places.ErrUpstream):
		s.logger.Warn("place lookup upstream failed", "error", err)
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/bad-gateway",
			Title:  "Bad Gateway",
			Status: http.StatusBadGateway,
			Detail: "external place provider request failed",
		})
	default:
		s.logger.Error("place lookup failed", "error", err)
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/internal-error",
			Title:  "Internal Server Error",
			Status: http.StatusInternalServerError,
			Detail: "an unexpected error occurred",
		})
	}
}
