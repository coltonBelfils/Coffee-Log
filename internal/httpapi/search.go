package httpapi

import (
	"net/http"
	"strconv"
	"strings"

	"coffeelog/internal/store"
)

func (s *Server) handleSearchCatalog(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" {
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/validation",
			Title:  "Validation Failed",
			Status: http.StatusUnprocessableEntity,
			Detail: "q is required",
		})
		return
	}

	limit := 20
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 50 {
			WriteProblem(w, Problem{
				Type:   "https://coffeelog.local/problems/validation",
				Title:  "Validation Failed",
				Status: http.StatusUnprocessableEntity,
				Detail: "limit must be between 1 and 50",
			})
			return
		}
		limit = n
	}

	hits, err := s.search.Search(r.Context(), q, limit)
	if err != nil {
		s.logger.Error("catalog search failed", "error", err)
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/internal-error",
			Title:  "Internal Server Error",
			Status: http.StatusInternalServerError,
			Detail: "search failed",
		})
		return
	}
	if hits == nil {
		hits = []store.SearchHit{}
	}
	WriteJSON(w, http.StatusOK, struct {
		Hits []store.SearchHit `json:"hits"`
	}{Hits: hits})
}
