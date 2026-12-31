package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
)

type stubPinger struct {
	err error
}

func (s stubPinger) PingContext(context.Context) error { return s.err }

func TestHealthEndpoint(t *testing.T) {
	discard := slog.New(slog.NewTextHandler(io.Discard, nil))

	t.Run("healthy", func(t *testing.T) {
		h := NewRouter(Dependencies{
			AppName: "Coffee Log",
			DB:      stubPinger{},
			Logger:  discard,
		})
		req := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
		}
		var body HealthResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("unmarshal response: %v", err)
		}
		if body.Status != "ok" || body.DB != "ok" || body.AppName != "Coffee Log" {
			t.Errorf("unexpected health payload: %+v", body)
		}
	})

	t.Run("degraded database", func(t *testing.T) {
		h := NewRouter(Dependencies{
			AppName: "Coffee Log",
			DB:      stubPinger{err: errors.New("boom")},
			Logger:  discard,
		})
		req := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("status = %d, want 503", rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); ct != problemContentType {
			t.Errorf("Content-Type = %q, want %q", ct, problemContentType)
		}
		var p Problem
		if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
			t.Fatalf("unmarshal problem: %v", err)
		}
		if p.Status != http.StatusServiceUnavailable {
			t.Errorf("problem.Status = %d, want 503", p.Status)
		}
	})

	t.Run("unknown route returns RFC 7807 404", func(t *testing.T) {
		h := NewRouter(Dependencies{
			AppName: "Coffee Log",
			DB:      stubPinger{},
			Logger:  discard,
		})
		req := httptest.NewRequest(http.MethodGet, "/api/v1/does-not-exist", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); ct != problemContentType {
			t.Errorf("Content-Type = %q, want %q", ct, problemContentType)
		}
	})
}

func TestRecoverMiddlewareReturnsProblem(t *testing.T) {
	discard := slog.New(slog.NewTextHandler(io.Discard, nil))
	panicky := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("unexpected failure")
	})

	req := httptest.NewRequest(http.MethodGet, "/panic", nil)
	rec := httptest.NewRecorder()
	recoverMiddleware(discard, panicky).ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != problemContentType {
		t.Errorf("Content-Type = %q, want %q", ct, problemContentType)
	}
	var p Problem
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatalf("unmarshal problem: %v", err)
	}
	if p.Status != http.StatusInternalServerError {
		t.Errorf("problem.Status = %d, want 500", p.Status)
	}
}
