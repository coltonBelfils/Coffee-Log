package httpapi

import (
	"context"
	"net/http"
)

// Pinger checks backend database readiness.
type Pinger interface {
	PingContext(ctx context.Context) error
}

// HealthResponse is returned by GET /api/v1/health.
type HealthResponse struct {
	Status  string `json:"status"`
	AppName string `json:"app_name"`
	DB      string `json:"db"`
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if s.db == nil {
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/service-unavailable",
			Title:  "Service Unavailable",
			Status: http.StatusServiceUnavailable,
			Detail: "database is not configured",
		})
		return
	}
	if err := s.db.PingContext(r.Context()); err != nil {
		s.logger.Error("health check database ping failed", "error", err)
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/service-unavailable",
			Title:  "Service Unavailable",
			Status: http.StatusServiceUnavailable,
			Detail: "database health check failed",
		})
		return
	}

	WriteJSON(w, http.StatusOK, HealthResponse{
		Status:  "ok",
		AppName: s.appName,
		DB:      "ok",
	})
}
