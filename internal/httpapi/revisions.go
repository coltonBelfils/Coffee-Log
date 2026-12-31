package httpapi

import (
	"net/http"
	"strconv"
	"strings"

	"coffeelog/internal/store"
)

// handleListRevisions serves the audit history of one kind of catalog entity, whose ID is in the
// path parameter idParam.
func (s *Server) handleListRevisions(entityType, idParam string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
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
		cursor, err := store.DecodeRevisionCursor(strings.TrimSpace(r.URL.Query().Get("cursor")))
		if err != nil {
			WriteProblem(w, Problem{
				Type:   "https://coffeelog.local/problems/validation",
				Title:  "Validation Failed",
				Status: http.StatusUnprocessableEntity,
				Detail: "invalid cursor",
			})
			return
		}
		items, next, err := s.revisions.ListRevisions(r.Context(), entityType, r.PathValue(idParam), limit, cursor)
		if err != nil {
			s.writeCatalogError(w, err, strings.ReplaceAll(entityType, "_", " "))
			return
		}
		WriteJSON(w, http.StatusOK, struct {
			Items []store.EntityRevision `json:"items"`
			Page  pageMeta               `json:"page"`
		}{
			Items: items,
			Page:  toPageMeta(store.EncodeRevisionCursor(next)),
		})
	}
}
