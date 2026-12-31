package httpapi

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"coffeelog/internal/auth"
	"coffeelog/internal/id"
	"coffeelog/internal/media"
	"coffeelog/internal/store"
)

const maxPhotoMultipartBytes = media.MaxPhotoBytes + (1 << 20)

var validPhotoTargetTypes = map[string]bool{
	"shop":      true,
	"roaster":   true,
	"bean":      true,
	"menu_item": true,
	"visit":     true,
}

var validPhotoCategories = map[string]bool{
	"exterior":  true,
	"interior":  true,
	"seating":   true,
	"drink":     true,
	"food":      true,
	"menu":      true,
	"bean_bag":  true,
	"roast":     true,
	"equipment": true,
}

type photoResponse struct {
	ID         string    `json:"id"`
	TargetType string    `json:"target_type"`
	TargetID   string    `json:"target_id"`
	Category   string    `json:"category"`
	UploadedBy string    `json:"uploaded_by"`
	Visibility string    `json:"visibility"`
	MIMEType   string    `json:"mime_type"`
	Width      *int      `json:"width"`
	Height     *int      `json:"height"`
	SizeBytes  int64     `json:"size_bytes"`
	Caption    *string   `json:"caption"`
	URL        string    `json:"url"`
	ThumbURL   string    `json:"thumb_url"`
	CreatedAt  time.Time `json:"created_at"`
}

func toPhotoResponse(p *store.Photo) photoResponse {
	return photoResponse{
		ID:         p.ID,
		TargetType: p.TargetType,
		TargetID:   p.TargetID,
		Category:   p.Category,
		UploadedBy: p.UploadedBy,
		Visibility: p.Visibility,
		MIMEType:   p.MIMEType,
		Width:      p.Width,
		Height:     p.Height,
		SizeBytes:  p.SizeBytes,
		Caption:    p.Caption,
		URL:        "/api/v1/photos/" + p.ID + "/file",
		ThumbURL:   "/api/v1/photos/" + p.ID + "/thumb",
		CreatedAt:  p.CreatedAt,
	}
}

func (s *Server) listVisiblePhotos(ctx context.Context, targetType, targetID, viewerUserID string) []photoResponse {
	photos := make([]photoResponse, 0)
	if s.photos == nil {
		return photos
	}
	stored, err := s.photos.ListPhotosByTarget(ctx, targetType, targetID)
	if err != nil {
		s.logger.Error("load photos failed", "target_type", targetType, "target_id", targetID, "error", err)
		return photos
	}
	for i := range stored {
		if stored[i].Visibility == "private" && stored[i].UploadedBy != viewerUserID {
			continue
		}
		photos = append(photos, toPhotoResponse(&stored[i]))
	}
	return photos
}

func (s *Server) handleUploadPhoto(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeUnauthorized(w, "authentication required")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxPhotoMultipartBytes)
	if err := r.ParseMultipartForm(4 << 20); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			WriteProblem(w, Problem{
				Type:   "https://coffeelog.local/problems/validation",
				Title:  "Validation Failed",
				Status: http.StatusUnprocessableEntity,
				Detail: "photo upload exceeds maximum allowed size",
			})
			return
		}
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/validation",
			Title:  "Validation Failed",
			Status: http.StatusUnprocessableEntity,
			Detail: "invalid multipart form data",
		})
		return
	}
	if r.MultipartForm != nil {
		defer func() { _ = r.MultipartForm.RemoveAll() }()
	}

	targetType := strings.TrimSpace(r.FormValue("target_type"))
	targetID := strings.TrimSpace(r.FormValue("target_id"))
	category := strings.TrimSpace(r.FormValue("category"))
	visibility := strings.TrimSpace(r.FormValue("visibility"))
	if visibility == "" {
		visibility = "public"
	}
	rawCaption := strings.TrimSpace(r.FormValue("caption"))

	var fieldErrs []FieldError
	if !validPhotoTargetTypes[targetType] {
		fieldErrs = append(fieldErrs, FieldError{Field: "target_type", Message: "invalid target_type"})
	}
	if targetID == "" {
		fieldErrs = append(fieldErrs, FieldError{Field: "target_id", Message: "is required"})
	}
	if !validPhotoCategories[category] {
		fieldErrs = append(fieldErrs, FieldError{Field: "category", Message: "invalid category"})
	}
	if visibility != "public" && visibility != "private" {
		fieldErrs = append(fieldErrs, FieldError{Field: "visibility", Message: "must be public or private"})
	}
	if len(fieldErrs) > 0 {
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/validation",
			Title:  "Validation Failed",
			Status: http.StatusUnprocessableEntity,
			Detail: "invalid photo metadata",
			Errors: fieldErrs,
		})
		return
	}

	file, _, err := r.FormFile("file")
	if err != nil {
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/validation",
			Title:  "Validation Failed",
			Status: http.StatusUnprocessableEntity,
			Detail: "file field is required",
			Errors: []FieldError{{Field: "file", Message: "is required"}},
		})
		return
	}
	defer func() { _ = file.Close() }()

	processed, err := media.ProcessPhoto(file)
	if err != nil {
		switch {
		case errors.Is(err, media.ErrUnsupportedMediaType),
			errors.Is(err, media.ErrInvalidImage),
			errors.Is(err, media.ErrImageTooLarge):
			WriteProblem(w, Problem{
				Type:   "https://coffeelog.local/problems/validation",
				Title:  "Validation Failed",
				Status: http.StatusUnprocessableEntity,
				Detail: err.Error(),
				Errors: []FieldError{{Field: "file", Message: err.Error()}},
			})
		default:
			s.logger.Error("process photo failed", "error", err)
			WriteProblem(w, Problem{
				Type:   "https://coffeelog.local/problems/internal-error",
				Title:  "Internal Server Error",
				Status: http.StatusInternalServerError,
				Detail: "failed to process photo",
			})
		}
		return
	}

	photoID, err := id.New()
	if err != nil {
		s.logger.Error("generate photo id failed", "error", err)
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/internal-error",
			Title:  "Internal Server Error",
			Status: http.StatusInternalServerError,
			Detail: "failed to store photo",
		})
		return
	}

	shard := photoID[:2]
	blobKey := "originals/" + shard + "/" + photoID + "." + processed.Ext
	thumbKey := "thumbs/" + shard + "/" + photoID + ".jpg"

	if _, err := s.blobs.Put(r.Context(), blobKey, bytes.NewReader(processed.OriginalBytes)); err != nil {
		s.logger.Error("store photo blob failed", "error", err)
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/internal-error",
			Title:  "Internal Server Error",
			Status: http.StatusInternalServerError,
			Detail: "failed to store photo",
		})
		return
	}
	if _, err := s.blobs.Put(r.Context(), thumbKey, bytes.NewReader(processed.ThumbBytes)); err != nil {
		_ = s.blobs.Delete(r.Context(), blobKey)
		s.logger.Error("store photo thumb failed", "error", err)
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/internal-error",
			Title:  "Internal Server Error",
			Status: http.StatusInternalServerError,
			Detail: "failed to store photo thumbnail",
		})
		return
	}

	var caption *string
	if rawCaption != "" {
		caption = &rawCaption
	}
	wVal, hVal := processed.Width, processed.Height
	photo := store.Photo{
		ID:         photoID,
		UploadedBy: user.ID,
		TargetType: targetType,
		TargetID:   targetID,
		Category:   category,
		Visibility: visibility,
		BlobKey:    blobKey,
		ThumbKey:   thumbKey,
		MIMEType:   processed.MIMEType,
		Width:      &wVal,
		Height:     &hVal,
		SizeBytes:  processed.SizeBytes,
		Caption:    caption,
		CreatedAt:  time.Now().UTC(),
	}
	if err := s.photos.CreatePhoto(r.Context(), photo); err != nil {
		_ = s.blobs.Delete(r.Context(), blobKey)
		_ = s.blobs.Delete(r.Context(), thumbKey)
		s.logger.Error("create photo metadata failed", "error", err)
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/internal-error",
			Title:  "Internal Server Error",
			Status: http.StatusInternalServerError,
			Detail: "failed to save photo metadata",
		})
		return
	}

	WriteJSON(w, http.StatusCreated, toPhotoResponse(&photo))
}

func (s *Server) handleGetPhotoFile(w http.ResponseWriter, r *http.Request) {
	s.streamPhoto(w, r, false)
}

func (s *Server) handleGetPhotoThumb(w http.ResponseWriter, r *http.Request) {
	s.streamPhoto(w, r, true)
}

func (s *Server) streamPhoto(w http.ResponseWriter, r *http.Request, thumb bool) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeUnauthorized(w, "authentication required")
		return
	}
	photoID := r.PathValue("photoId")
	photo, err := s.photos.GetPhotoByID(r.Context(), photoID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			WriteProblem(w, Problem{
				Type:   "https://coffeelog.local/problems/not-found",
				Title:  "Not Found",
				Status: http.StatusNotFound,
				Detail: "photo not found",
			})
			return
		}
		s.logger.Error("get photo metadata failed", "error", err)
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/internal-error",
			Title:  "Internal Server Error",
			Status: http.StatusInternalServerError,
			Detail: "failed to load photo",
		})
		return
	}

	// Never leak existence of another user's private photo.
	if photo.Visibility == "private" && photo.UploadedBy != user.ID {
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/not-found",
			Title:  "Not Found",
			Status: http.StatusNotFound,
			Detail: "photo not found",
		})
		return
	}

	key := photo.BlobKey
	contentType := photo.MIMEType
	if thumb {
		key = photo.ThumbKey
		contentType = "image/jpeg"
	}

	rc, err := s.blobs.Open(r.Context(), key)
	if err != nil {
		if errors.Is(err, media.ErrBlobNotFound) {
			WriteProblem(w, Problem{
				Type:   "https://coffeelog.local/problems/not-found",
				Title:  "Not Found",
				Status: http.StatusNotFound,
				Detail: "photo file not found",
			})
			return
		}
		s.logger.Error("open photo blob failed", "error", err)
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/internal-error",
			Title:  "Internal Server Error",
			Status: http.StatusInternalServerError,
			Detail: "failed to read photo",
		})
		return
	}
	defer func() { _ = rc.Close() }()

	w.Header().Set("Content-Type", contentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, max-age=3600")
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, rc)
}

func (s *Server) handleDeletePhoto(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeUnauthorized(w, "authentication required")
		return
	}
	photoID := r.PathValue("photoId")
	photo, err := s.photos.GetPhotoByID(r.Context(), photoID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			WriteProblem(w, Problem{
				Type:   "https://coffeelog.local/problems/not-found",
				Title:  "Not Found",
				Status: http.StatusNotFound,
				Detail: "photo not found",
			})
			return
		}
		s.logger.Error("get photo for delete failed", "error", err)
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/internal-error",
			Title:  "Internal Server Error",
			Status: http.StatusInternalServerError,
			Detail: "failed to load photo",
		})
		return
	}

	if user.ID != photo.UploadedBy && user.Role != store.RoleAdmin {
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/forbidden",
			Title:  "Forbidden",
			Status: http.StatusForbidden,
			Detail: "only the photo owner or an admin can delete this photo",
		})
		return
	}

	if err := s.photos.DeletePhoto(r.Context(), photo.ID); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			WriteProblem(w, Problem{
				Type:   "https://coffeelog.local/problems/not-found",
				Title:  "Not Found",
				Status: http.StatusNotFound,
				Detail: "photo not found",
			})
			return
		}
		s.logger.Error("delete photo metadata failed", "error", err)
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/internal-error",
			Title:  "Internal Server Error",
			Status: http.StatusInternalServerError,
			Detail: "failed to delete photo",
		})
		return
	}

	if err := s.blobs.Delete(r.Context(), photo.BlobKey); err != nil {
		s.logger.Error("delete photo blob failed", "error", err, "key", photo.BlobKey)
	}
	if err := s.blobs.Delete(r.Context(), photo.ThumbKey); err != nil {
		s.logger.Error("delete photo thumb failed", "error", err, "key", photo.ThumbKey)
	}

	w.WriteHeader(http.StatusNoContent)
}
