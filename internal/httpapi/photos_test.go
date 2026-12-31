package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"coffeelog/internal/auth"
	"coffeelog/internal/httpapi"
	"coffeelog/internal/media"
	"coffeelog/internal/store"
	"coffeelog/internal/store/sqlite"
	"coffeelog/migrations"
)

func setupPhotoTestRouter(t *testing.T) (http.Handler, *http.Cookie, *http.Cookie) {
	t.Helper()
	ctx := context.Background()
	db, err := sqlite.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := sqlite.Migrate(ctx, db, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	authSvc, err := auth.NewService(auth.Options{
		Store:          sqlite.NewAuthStore(db),
		TokenSecret:    []byte("0123456789abcdef0123456789abcdef"),
		PasswordParams: auth.FastTestArgon2Params,
	})
	if err != nil {
		t.Fatalf("new auth service: %v", err)
	}
	blobs, err := media.NewLocalBlobStore(t.TempDir())
	if err != nil {
		t.Fatalf("new local blob store: %v", err)
	}
	h := httpapi.NewRouter(httpapi.Dependencies{
		AppName:      "Coffee Log",
		DB:           db,
		Auth:         authSvc,
		Photos:       sqlite.NewPhotoStore(db),
		Blobs:        blobs,
		CookieSecure: false,
		Logger:       slog.New(slog.NewTextHandler(io.Discard, nil)),
	})

	rec := doJSON(t, h, http.MethodPost, "/api/v1/auth/bootstrap", map[string]string{
		"email": "admin@example.com", "display_name": "Admin", "password": "strong-admin-password",
	}, nil, "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("bootstrap = %d (%s)", rec.Code, rec.Body.String())
	}
	adminCookie := findCookie(rec.Result(), "coffeelog_session")

	rec = doJSON(t, h, http.MethodPost, "/api/v1/auth/invites", map[string]any{"max_uses": 2}, adminCookie, "")
	var inv struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &inv)
	rec = doJSON(t, h, http.MethodPost, "/api/v1/auth/register", map[string]string{
		"invite_code": inv.Code, "email": "member@example.com", "display_name": "Member", "password": "strong-member-password",
	}, nil, "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("register member = %d (%s)", rec.Code, rec.Body.String())
	}
	memberCookie := findCookie(rec.Result(), "coffeelog_session")
	return h, adminCookie, memberCookie
}

func makeSamplePNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, color.RGBA{R: 110, G: 75, B: 45, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func uploadMultipart(t *testing.T, h http.Handler, cookie *http.Cookie, fields map[string]string, fileName string, fileBytes []byte) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for k, v := range fields {
		if err := mw.WriteField(k, v); err != nil {
			t.Fatalf("write field %s: %v", k, err)
		}
	}
	if fileBytes != nil {
		fw, err := mw.CreateFormFile("file", fileName)
		if err != nil {
			t.Fatalf("create form file: %v", err)
		}
		if _, err := fw.Write(fileBytes); err != nil {
			t.Fatalf("write form file: %v", err)
		}
	}
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/v1/photos", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestPhotosEndToEndAndVisibility(t *testing.T) {
	h, adminCookie, memberCookie := setupPhotoTestRouter(t)
	pngBytes := makeSamplePNG(t, 800, 400)

	// Unauthenticated upload rejected.
	if rec := uploadMultipart(t, h, nil, map[string]string{
		"target_type": "shop", "target_id": "s1", "category": "interior",
	}, "shop.png", pngBytes); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauth upload = %d, want 401", rec.Code)
	}

	// Invalid MIME rejected.
	if rec := uploadMultipart(t, h, memberCookie, map[string]string{
		"target_type": "shop", "target_id": "s1", "category": "interior",
	}, "bad.html", []byte("<html>nope</html>")); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid mime upload = %d, want 422", rec.Code)
	}

	// Invalid category rejected.
	if rec := uploadMultipart(t, h, memberCookie, map[string]string{
		"target_type": "shop", "target_id": "s1", "category": "vibe",
	}, "shop.png", pngBytes); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid category upload = %d, want 422", rec.Code)
	}

	// Member uploads public photo.
	rec := uploadMultipart(t, h, memberCookie, map[string]string{
		"target_type": "shop", "target_id": "s1", "category": "drink", "caption": "Pour-over", "visibility": "public",
	}, "drink.png", pngBytes)
	if rec.Code != http.StatusCreated {
		t.Fatalf("public upload = %d (%s), want 201", rec.Code, rec.Body.String())
	}
	var pub struct {
		ID       string `json:"id"`
		URL      string `json:"url"`
		ThumbURL string `json:"thumb_url"`
		MIMEType string `json:"mime_type"`
		Width    int    `json:"width"`
		Height   int    `json:"height"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &pub); err != nil {
		t.Fatalf("unmarshal pub photo: %v", err)
	}
	if pub.MIMEType != "image/png" || pub.Width != 800 || pub.Height != 400 {
		t.Errorf("unexpected photo metadata: %+v", pub)
	}

	// Another user (admin) can read public original & thumbnail.
	reqFile := httptest.NewRequest(http.MethodGet, pub.URL, nil)
	reqFile.AddCookie(adminCookie)
	recFile := httptest.NewRecorder()
	h.ServeHTTP(recFile, reqFile)
	if recFile.Code != http.StatusOK || recFile.Header().Get("Content-Type") != "image/png" || recFile.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("public file read = %d ct=%q nosniff=%q", recFile.Code, recFile.Header().Get("Content-Type"), recFile.Header().Get("X-Content-Type-Options"))
	}

	reqThumb := httptest.NewRequest(http.MethodGet, pub.ThumbURL, nil)
	reqThumb.AddCookie(adminCookie)
	recThumb := httptest.NewRecorder()
	h.ServeHTTP(recThumb, reqThumb)
	if recThumb.Code != http.StatusOK || recThumb.Header().Get("Content-Type") != "image/jpeg" {
		t.Fatalf("public thumb read = %d ct=%q", recThumb.Code, recThumb.Header().Get("Content-Type"))
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(recThumb.Body.Bytes()))
	if err != nil || cfg.Width != 640 || cfg.Height != 320 {
		t.Fatalf("thumb dims = %dx%d err=%v, want 640x320", cfg.Width, cfg.Height, err)
	}

	// Admin uploads private photo.
	rec = uploadMultipart(t, h, adminCookie, map[string]string{
		"target_type": "shop", "target_id": "s1", "category": "menu", "visibility": "private",
	}, "menu.png", pngBytes)
	if rec.Code != http.StatusCreated {
		t.Fatalf("private upload = %d (%s)", rec.Code, rec.Body.String())
	}
	var priv store.Photo
	_ = json.Unmarshal(rec.Body.Bytes(), &priv)

	// Owner can read private photo.
	if rec := doJSON(t, h, http.MethodGet, "/api/v1/photos/"+priv.ID+"/file", nil, adminCookie, ""); rec.Code != http.StatusOK {
		t.Fatalf("owner private read = %d, want 200", rec.Code)
	}
	// Non-owner gets 404 (not 403) so existence is not leaked.
	if rec := doJSON(t, h, http.MethodGet, "/api/v1/photos/"+priv.ID+"/file", nil, memberCookie, ""); rec.Code != http.StatusNotFound {
		t.Fatalf("other user private read = %d, want 404", rec.Code)
	}
	if rec := doJSON(t, h, http.MethodGet, "/api/v1/photos/"+priv.ID+"/thumb", nil, memberCookie, ""); rec.Code != http.StatusNotFound {
		t.Fatalf("other user private thumb = %d, want 404", rec.Code)
	}

	// Member cannot delete admin's photo (403); admin can delete member's photo (204).
	if rec := doJSON(t, h, http.MethodDelete, "/api/v1/photos/"+priv.ID, nil, memberCookie, ""); rec.Code != http.StatusForbidden {
		t.Fatalf("member delete admin photo = %d, want 403", rec.Code)
	}
	if rec := doJSON(t, h, http.MethodDelete, "/api/v1/photos/"+pub.ID, nil, adminCookie, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("admin delete public photo = %d, want 204", rec.Code)
	}
	if rec := doJSON(t, h, http.MethodGet, pub.URL, nil, adminCookie, ""); rec.Code != http.StatusNotFound {
		t.Fatalf("read deleted photo = %d, want 404", rec.Code)
	}
	// Owner can delete own private photo.
	if rec := doJSON(t, h, http.MethodDelete, "/api/v1/photos/"+priv.ID, nil, adminCookie, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("owner delete private photo = %d, want 204", rec.Code)
	}
}
