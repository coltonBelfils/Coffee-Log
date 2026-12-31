package httpapi

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

type okPinger struct{}

func (okPinger) PingContext(context.Context) error { return nil }

func TestSPAHandlerAndAPIIsolation(t *testing.T) {
	png := []byte("\x89PNG\r\n\x1a\n")
	assets := fstest.MapFS{
		"index.html":           &fstest.MapFile{Data: []byte("<!doctype html><html><body>Coffee Log</body></html>")},
		"assets/app-123.js":    &fstest.MapFile{Data: []byte("console.log('ok');")},
		"manifest.webmanifest": &fstest.MapFile{Data: []byte(`{"name":"Coffee Log"}`)},
		"pwa-192x192.png":      &fstest.MapFile{Data: png},
		"apple-touch-icon.png": &fstest.MapFile{Data: png},
		"sw.js":                &fstest.MapFile{Data: []byte("self.addEventListener('fetch',()=>{});")},
	}

	h := NewRouter(Dependencies{
		AppName:   "Coffee Log",
		DB:        okPinger{},
		WebAssets: assets,
		Logger:    slog.New(slog.NewTextHandler(io.Discard, nil)),
	})

	t.Run("root serves index with no-cache", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Coffee Log") {
			t.Fatalf("GET / = %d %q", rec.Code, rec.Body.String())
		}
		if cc := rec.Header().Get("Cache-Control"); cc != "no-cache" {
			t.Errorf("Cache-Control = %q, want no-cache", cc)
		}
	})

	t.Run("client route falls back to index.html", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/account", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Coffee Log") {
			t.Fatalf("GET /account = %d %q", rec.Code, rec.Body.String())
		}
	})

	t.Run("hashed asset gets immutable cache header", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/assets/app-123.js", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /assets/app-123.js = %d", rec.Code)
		}
		if cc := rec.Header().Get("Cache-Control"); !strings.Contains(cc, "immutable") {
			t.Errorf("Cache-Control = %q, want immutable", cc)
		}
	})

	t.Run("sw.js gets no-cache", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/sw.js", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-cache" {
			t.Fatalf("GET /sw.js = %d cc=%q", rec.Code, rec.Header().Get("Cache-Control"))
		}
	})

	t.Run("manifest is served as a manifest and always revalidated", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/manifest.webmanifest", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /manifest.webmanifest = %d", rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/manifest+json") {
			t.Errorf("Content-Type = %q, want application/manifest+json", ct)
		}
		if cc := rec.Header().Get("Cache-Control"); cc != "no-cache" {
			t.Errorf("Cache-Control = %q, want no-cache", cc)
		}
	})

	for _, name := range []string{"/pwa-192x192.png", "/apple-touch-icon.png"} {
		t.Run("icon "+name+" is served as a cacheable PNG", func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, name, nil)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/png" {
				t.Fatalf("GET %s = %d ct=%q", name, rec.Code, rec.Header().Get("Content-Type"))
			}
			if rec.Body.String() != string(png) {
				t.Errorf("GET %s returned a different body", name)
			}
			// Icon names carry no content hash, so they may be reused only for a while.
			if cc := rec.Header().Get("Cache-Control"); cc != "public, max-age=86400" {
				t.Errorf("Cache-Control = %q, want public, max-age=86400", cc)
			}
		})
	}

	t.Run("missing icon is a 404, never index.html", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/pwa-999x999.png", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound || strings.Contains(rec.Body.String(), "<html>") {
			t.Fatalf("GET /pwa-999x999.png = %d %q", rec.Code, rec.Body.String())
		}
	})

	t.Run("unknown api route returns RFC 7807 404 never index.html", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/does-not-exist", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound || rec.Header().Get("Content-Type") != problemContentType {
			t.Fatalf("GET /api/v1/does-not-exist = %d ct=%q", rec.Code, rec.Header().Get("Content-Type"))
		}
	})
}
