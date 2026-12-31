package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"coffeelog/internal/auth"
	"coffeelog/internal/service"
	"coffeelog/internal/store"
)

const (
	maxListNameRunes        = 120
	maxListDescriptionRunes = 2000
)

var validListTargetTypes = map[string]bool{
	store.EntityShop:     true,
	store.EntityRoaster:  true,
	store.EntityBean:     true,
	store.EntityMenuItem: true,
}

type createListRequest struct {
	Name        string  `json:"name"`
	Description *string `json:"description"`
	Visibility  string  `json:"visibility"`
}

type updateListRequest struct {
	Name        service.Optional[string] `json:"name"`
	Description service.Optional[string] `json:"description"`
	Visibility  service.Optional[string] `json:"visibility"`
}

// validateListFields checks the fields present in a request; nil means "not provided".
func validateListFields(name, description, visibility *string) []FieldError {
	var errs []FieldError
	if name != nil {
		if n := utf8.RuneCountInString(*name); n == 0 || n > maxListNameRunes {
			errs = append(errs, FieldError{Field: "name", Message: "must be between 1 and 120 characters"})
		}
	}
	if description != nil && utf8.RuneCountInString(*description) > maxListDescriptionRunes {
		errs = append(errs, FieldError{Field: "description", Message: "must be at most 2000 characters"})
	}
	if visibility != nil && *visibility != store.VisibilityPublic && *visibility != store.VisibilityPrivate {
		errs = append(errs, FieldError{Field: "visibility", Message: "must be public or private"})
	}
	return errs
}

func writeListValidation(w http.ResponseWriter, detail string, errs ...FieldError) {
	WriteProblem(w, Problem{
		Type:   "https://coffeelog.local/problems/validation",
		Title:  "Validation Failed",
		Status: http.StatusUnprocessableEntity,
		Detail: detail,
		Errors: errs,
	})
}

func (s *Server) handleListLists(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeUnauthorized(w, "authentication required")
		return
	}
	var target *store.ListTarget
	targetType := strings.TrimSpace(r.URL.Query().Get("target_type"))
	targetID := strings.TrimSpace(r.URL.Query().Get("target_id"))
	if targetType != "" || targetID != "" {
		if !validListTargetTypes[targetType] || targetID == "" {
			writeListValidation(w, "target_type (shop, roaster, bean, or menu_item) and target_id must be given together")
			return
		}
		target = &store.ListTarget{Type: targetType, ID: targetID}
	}
	lists, err := s.lists.ListVisible(r.Context(), user.ID, target)
	if err != nil {
		s.writeListError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, struct {
		Items []store.List `json:"items"`
	}{Items: lists})
}

func (s *Server) handleCreateList(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeUnauthorized(w, "authentication required")
		return
	}
	var req createListRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	name := strings.TrimSpace(req.Name)
	description := normalizeOptionalText(req.Description)
	if req.Visibility == "" {
		req.Visibility = store.VisibilityPrivate
	}
	if errs := validateListFields(&name, description, &req.Visibility); len(errs) > 0 {
		writeListValidation(w, "list validation failed", errs...)
		return
	}
	created, err := s.lists.CreateList(r.Context(), user.ID, name, description, req.Visibility)
	if err != nil {
		s.writeListError(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, created)
}

func (s *Server) handleGetList(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeUnauthorized(w, "authentication required")
		return
	}
	list, items, err := s.lists.GetList(r.Context(), user.ID, r.PathValue("listId"))
	if err != nil {
		s.writeListError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, struct {
		List  *store.List      `json:"list"`
		Items []store.ListItem `json:"items"`
	}{List: list, Items: items})
}

func (s *Server) handleUpdateList(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeUnauthorized(w, "authentication required")
		return
	}
	var req updateListRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.Name.Set && req.Name.Value == nil {
		writeListValidation(w, "name cannot be null", FieldError{Field: "name", Message: "cannot be null"})
		return
	}
	if req.Visibility.Set && req.Visibility.Value == nil {
		writeListValidation(w, "visibility cannot be null", FieldError{Field: "visibility", Message: "cannot be null"})
		return
	}
	patch := store.ListPatch{
		SetDescription: req.Description.Set,
		Description:    normalizeOptionalText(req.Description.Value),
		Visibility:     req.Visibility.Value,
	}
	if req.Name.Value != nil {
		name := strings.TrimSpace(*req.Name.Value)
		patch.Name = &name
	}
	if errs := validateListFields(patch.Name, patch.Description, patch.Visibility); len(errs) > 0 {
		writeListValidation(w, "list validation failed", errs...)
		return
	}
	updated, err := s.lists.UpdateList(r.Context(), user.ID, r.PathValue("listId"), patch)
	if err != nil {
		s.writeListError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, updated)
}

func (s *Server) handleDeleteList(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeUnauthorized(w, "authentication required")
		return
	}
	if err := s.lists.DeleteList(r.Context(), user.ID, r.PathValue("listId")); err != nil {
		s.writeListError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleAddListItem(w http.ResponseWriter, r *http.Request) {
	s.changeListItem(w, r, s.lists.AddListItem)
}

func (s *Server) handleRemoveListItem(w http.ResponseWriter, r *http.Request) {
	s.changeListItem(w, r, s.lists.RemoveListItem)
}

func (s *Server) changeListItem(w http.ResponseWriter, r *http.Request, change func(ctx context.Context, userID, listID string, target store.ListTarget) error) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeUnauthorized(w, "authentication required")
		return
	}
	target := store.ListTarget{Type: r.PathValue("targetType"), ID: r.PathValue("targetId")}
	if !validListTargetTypes[target.Type] {
		writeListValidation(w, "targetType must be shop, roaster, bean, or menu_item")
		return
	}
	if err := change(r.Context(), user.ID, r.PathValue("listId"), target); err != nil {
		s.writeListError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) writeListError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/not-found",
			Title:  "Not Found",
			Status: http.StatusNotFound,
			Detail: "list or item not found",
		})
	case errors.Is(err, store.ErrNotOwner):
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/forbidden",
			Title:  "Forbidden",
			Status: http.StatusForbidden,
			Detail: "only the owner can change this list",
		})
	case errors.Is(err, store.ErrSystemList):
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/forbidden",
			Title:  "Forbidden",
			Status: http.StatusForbidden,
			Detail: "built-in lists cannot be renamed or deleted",
		})
	default:
		s.logger.Error("list request failed", "error", err)
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/internal-error",
			Title:  "Internal Server Error",
			Status: http.StatusInternalServerError,
			Detail: "an unexpected error occurred",
		})
	}
}
