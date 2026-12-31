package httpapi

import (
	"context"
	"errors"
	"net/http"
	"unicode/utf8"

	"coffeelog/internal/auth"
	"coffeelog/internal/store"
)

const maxUserNoteRunes = 20000

var validNoteTargetTypes = map[string]bool{
	store.NoteTargetShop:     true,
	store.NoteTargetRoaster:  true,
	store.NoteTargetBean:     true,
	store.NoteTargetMenuItem: true,
}

type upsertUserNoteRequest struct {
	Body    string `json:"body"`
	Version *int   `json:"version"`
}

func (s *Server) loadMyNote(ctx context.Context, userID, targetType, targetID string) *store.UserNote {
	if s.notes == nil {
		return nil
	}
	note, err := s.notes.GetUserNote(ctx, userID, targetType, targetID)
	if err == nil {
		return note
	}
	if !errors.Is(err, store.ErrNotFound) {
		s.logger.Error("load user note failed", "target_type", targetType, "target_id", targetID, "error", err)
	}
	return nil
}

func (s *Server) handleGetMyNote(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeUnauthorized(w, "authentication required")
		return
	}
	targetType := r.PathValue("targetType")
	if !validNoteTargetTypes[targetType] {
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/validation",
			Title:  "Validation Failed",
			Status: http.StatusUnprocessableEntity,
			Detail: "targetType must be shop, roaster, bean, or menu_item",
		})
		return
	}
	note, err := s.notes.GetUserNote(r.Context(), user.ID, targetType, r.PathValue("targetId"))
	if err != nil {
		s.writeNoteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, note)
}

func (s *Server) handleUpsertMyNote(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeUnauthorized(w, "authentication required")
		return
	}
	targetType := r.PathValue("targetType")
	if !validNoteTargetTypes[targetType] {
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/validation",
			Title:  "Validation Failed",
			Status: http.StatusUnprocessableEntity,
			Detail: "targetType must be shop, roaster, bean, or menu_item",
		})
		return
	}
	var req upsertUserNoteRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if utf8.RuneCountInString(req.Body) > maxUserNoteRunes {
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/validation",
			Title:  "Validation Failed",
			Status: http.StatusUnprocessableEntity,
			Detail: "note body must be at most 20000 characters",
			Errors: []FieldError{{Field: "body", Message: "must be at most 20000 characters"}},
		})
		return
	}
	saved, err := s.notes.UpsertUserNote(r.Context(), user.ID, targetType, r.PathValue("targetId"), req.Body, req.Version)
	if err != nil {
		s.writeNoteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeleteMyNote(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeUnauthorized(w, "authentication required")
		return
	}
	targetType := r.PathValue("targetType")
	if !validNoteTargetTypes[targetType] {
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/validation",
			Title:  "Validation Failed",
			Status: http.StatusUnprocessableEntity,
			Detail: "targetType must be shop, roaster, bean, or menu_item",
		})
		return
	}
	if err := s.notes.DeleteUserNote(r.Context(), user.ID, targetType, r.PathValue("targetId")); err != nil {
		s.writeNoteError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) writeNoteError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrInvalidRef):
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/validation",
			Title:  "Validation Failed",
			Status: http.StatusUnprocessableEntity,
			Detail: "targetType must be shop, roaster, bean, or menu_item",
		})
	case errors.Is(err, store.ErrNotFound):
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/not-found",
			Title:  "Not Found",
			Status: http.StatusNotFound,
			Detail: "note or target not found",
		})
	case errors.Is(err, store.ErrConflict):
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/conflict",
			Title:  "Conflict",
			Status: http.StatusConflict,
			Detail: "note version conflict; reload and retry",
		})
	default:
		s.logger.Error("note request failed", "error", err)
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/internal-error",
			Title:  "Internal Server Error",
			Status: http.StatusInternalServerError,
			Detail: "an unexpected error occurred",
		})
	}
}
