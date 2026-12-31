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
	assets := fstest.MapFS{
		"index.html":           &fstest.MapFile{Data: []byte("<!doctype html><html><body>Coffee Log</body></html>")},
		"assets/app-123.js":    &fstest.MapFile{Data: []byte("console.log('ok');")},
		"manifest.webmanifest": &fstest.MapFile{Data: []byte(`{"name":"Coffee Log"}`)},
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

	t.Run("unknown api route returns RFC 7807 404 never index.html", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/does-not-exist", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound || rec.Header().Get("Content-Type") != problemContentType {
			t.Fatalf("GET /api/v1/does-not-exist = %d ct=%q", rec.Code, rec.Header().Get("Content-Type"))
		}
	})
}
