package httpapi

import (
	"net/http"
	"strings"

	"coffeelog/internal/auth"
)

const sessionCookieName = "coffeelog_session"

func (s *Server) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.auth == nil {
			WriteProblem(w, Problem{
				Type:   "https://coffeelog.local/problems/service-unavailable",
				Title:  "Service Unavailable",
				Status: http.StatusServiceUnavailable,
				Detail: "authentication is not configured",
			})
			return
		}

		// Prefer Authorization: Bearer <token> for native clients, then web session cookie.
		if authz := strings.TrimSpace(r.Header.Get("Authorization")); authz != "" {
			raw, ok := cutBearerToken(authz)
			if !ok {
				writeUnauthorized(w, "invalid authorization header")
				return
			}
			user, err := s.auth.AuthenticateBearer(r.Context(), raw)
			if err != nil {
				writeUnauthorized(w, "invalid or expired access token")
				return
			}
			next(w, r.WithContext(auth.WithUser(r.Context(), user)))
			return
		}

		cookie, err := r.Cookie(sessionCookieName)
		if err != nil || strings.TrimSpace(cookie.Value) == "" {
			writeUnauthorized(w, "authentication required")
			return
		}
		user, tokenHash, err := s.auth.AuthenticateSession(r.Context(), cookie.Value)
		if err != nil {
			writeUnauthorized(w, "invalid or expired session")
			return
		}
		ctx := auth.WithUser(r.Context(), user)
		ctx = auth.WithSessionTokenHash(ctx, tokenHash)
		next(w, r.WithContext(ctx))
	}
}

func (s *Server) requireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		user, ok := auth.UserFromContext(r.Context())
		if !ok || user.Role != "admin" {
			WriteProblem(w, Problem{
				Type:   "https://coffeelog.local/problems/forbidden",
				Title:  "Forbidden",
				Status: http.StatusForbidden,
				Detail: "admin privileges required",
			})
			return
		}
		next(w, r)
	})
}

func cutBearerToken(header string) (string, bool) {
	scheme, token, ok := strings.Cut(header, " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return "", false
	}
	trimmed := strings.TrimSpace(token)
	if trimmed == "" {
		return "", false
	}
	return trimmed, true
}

func writeUnauthorized(w http.ResponseWriter, detail string) {
	WriteProblem(w, Problem{
		Type:   "https://coffeelog.local/problems/unauthorized",
		Title:  "Unauthorized",
		Status: http.StatusUnauthorized,
		Detail: detail,
	})
}
