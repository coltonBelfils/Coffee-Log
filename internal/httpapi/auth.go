package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"coffeelog/internal/auth"
	"coffeelog/internal/store"
)

const maxJSONBodyBytes = 1 << 20

type bootstrapRequest struct {
	Email       string `json:"email"`
	DisplayName string `json:"display_name"`
	Password    string `json:"password"`
}

type loginRequest struct {
	Email       string `json:"email"`
	Password    string `json:"password"`
	IssueTokens bool   `json:"issue_tokens"`
}

type logoutRequest struct {
	RefreshToken string `json:"refresh_token"`
}

type refreshTokenRequest struct {
	RefreshToken string `json:"refresh_token"`
}

type registerRequest struct {
	InviteCode  string `json:"invite_code"`
	Email       string `json:"email"`
	DisplayName string `json:"display_name"`
	Password    string `json:"password"`
}

type createInviteRequest struct {
	Label          *string `json:"label"`
	MaxUses        int     `json:"max_uses"`
	ExpiresInHours int     `json:"expires_in_hours"`
}

type authSessionResponse struct {
	User   *store.User     `json:"user"`
	Tokens *auth.TokenPair `json:"tokens,omitempty"`
}

type inviteCreatedResponse struct {
	Invite *store.Invite `json:"invite"`
	Code   string        `json:"code"`
}

func (s *Server) handleAuthStatus(w http.ResponseWriter, r *http.Request) {
	status, err := s.auth.Status(r.Context())
	if err != nil {
		s.logger.Error("auth status failed", "error", err)
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/internal-error",
			Title:  "Internal Server Error",
			Status: http.StatusInternalServerError,
			Detail: "failed to load auth status",
		})
		return
	}
	WriteJSON(w, http.StatusOK, status)
}

func (s *Server) handleBootstrap(w http.ResponseWriter, r *http.Request) {
	var req bootstrapRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	res, err := s.auth.Bootstrap(r.Context(), req.Email, req.DisplayName, req.Password, r.UserAgent())
	if err != nil {
		s.writeAuthError(w, err)
		return
	}
	s.setSessionCookie(w, res.SessionToken)
	WriteJSON(w, http.StatusCreated, authSessionResponse{User: res.User})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	res, err := s.auth.Login(r.Context(), req.Email, req.Password, r.UserAgent(), req.IssueTokens)
	if err != nil {
		s.writeAuthError(w, err)
		return
	}
	s.setSessionCookie(w, res.SessionToken)
	WriteJSON(w, http.StatusOK, authSessionResponse{
		User:   res.User,
		Tokens: res.Tokens,
	})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	var tokenHash string
	if c, err := r.Cookie(sessionCookieName); err == nil && c.Value != "" {
		tokenHash = auth.HashToken(c.Value)
	}
	var req logoutRequest
	if r.Body != nil {
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxJSONBodyBytes))
		if err := dec.Decode(&req); err != nil && !errors.Is(err, io.EOF) {
			WriteProblem(w, Problem{
				Type:   "https://coffeelog.local/problems/validation",
				Title:  "Validation Failed",
				Status: http.StatusUnprocessableEntity,
				Detail: "invalid JSON body",
			})
			return
		}
	}
	if err := s.auth.Logout(r.Context(), tokenHash, req.RefreshToken); err != nil {
		s.logger.Error("logout failed", "error", err)
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/internal-error",
			Title:  "Internal Server Error",
			Status: http.StatusInternalServerError,
			Detail: "failed to revoke session",
		})
		return
	}
	s.clearSessionCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleRefreshToken(w http.ResponseWriter, r *http.Request) {
	var req refreshTokenRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	pair, err := s.auth.Refresh(r.Context(), req.RefreshToken)
	if err != nil {
		s.writeAuthError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, pair)
}

func (s *Server) handleRegister(w http.ResponseWriter, r *http.Request) {
	var req registerRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	res, err := s.auth.Register(r.Context(), req.InviteCode, req.Email, req.DisplayName, req.Password, r.UserAgent())
	if err != nil {
		s.writeAuthError(w, err)
		return
	}
	s.setSessionCookie(w, res.SessionToken)
	WriteJSON(w, http.StatusCreated, authSessionResponse{User: res.User})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeUnauthorized(w, "authentication required")
		return
	}
	WriteJSON(w, http.StatusOK, user)
}

func (s *Server) handleListInvites(w http.ResponseWriter, r *http.Request) {
	invites, err := s.auth.ListInvites(r.Context())
	if err != nil {
		s.logger.Error("list invites failed", "error", err)
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/internal-error",
			Title:  "Internal Server Error",
			Status: http.StatusInternalServerError,
			Detail: "failed to list invites",
		})
		return
	}
	WriteJSON(w, http.StatusOK, struct {
		Items []store.Invite `json:"items"`
	}{Items: invites})
}

func (s *Server) handleCreateInvite(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeUnauthorized(w, "authentication required")
		return
	}
	var req createInviteRequest
	if r.Body != nil {
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxJSONBodyBytes))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&req); err != nil && !errors.Is(err, io.EOF) {
			WriteProblem(w, Problem{
				Type:   "https://coffeelog.local/problems/validation",
				Title:  "Validation Failed",
				Status: http.StatusUnprocessableEntity,
				Detail: "invalid JSON body",
			})
			return
		}
	}
	inv, code, err := s.auth.CreateInvite(r.Context(), user.ID, req.Label, req.MaxUses, req.ExpiresInHours)
	if err != nil {
		s.writeAuthError(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, inviteCreatedResponse{Invite: inv, Code: code})
}

func (s *Server) handleRevokeInvite(w http.ResponseWriter, r *http.Request) {
	err := s.auth.RevokeInvite(r.Context(), r.PathValue("inviteId"))
	if errors.Is(err, store.ErrNotFound) {
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/not-found",
			Title:  "Not Found",
			Status: http.StatusNotFound,
			Detail: "invite not found",
		})
		return
	}
	if err != nil {
		s.writeAuthError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) setSessionCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   s.cookieSecure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(s.auth.SessionTTL().Seconds()),
	})
}

func (s *Server) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   s.cookieSecure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
		Expires:  time.Unix(0, 0).UTC(),
	})
}

func (s *Server) writeAuthError(w http.ResponseWriter, err error) {
	var verr *auth.ValidationError
	switch {
	case errors.As(err, &verr):
		fields := make([]FieldError, 0, len(verr.Fields))
		for _, f := range verr.Fields {
			fields = append(fields, FieldError{Field: f.Field, Message: f.Message})
		}
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/validation",
			Title:  "Validation Failed",
			Status: http.StatusUnprocessableEntity,
			Detail: verr.Error(),
			Errors: fields,
		})
	case errors.Is(err, store.ErrBootstrapClosed):
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/conflict",
			Title:  "Conflict",
			Status: http.StatusConflict,
			Detail: "initial admin account has already been created",
		})
	case errors.Is(err, store.ErrConflict):
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/conflict",
			Title:  "Conflict",
			Status: http.StatusConflict,
			Detail: "an account with that email already exists",
		})
	case errors.Is(err, store.ErrInvalidInvite):
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/forbidden",
			Title:  "Forbidden",
			Status: http.StatusForbidden,
			Detail: "invite code is invalid, expired, or already used",
		})
	case errors.Is(err, auth.ErrInvalidCredentials):
		writeUnauthorized(w, "invalid email or password")
	case errors.Is(err, auth.ErrInvalidToken):
		writeUnauthorized(w, "invalid or expired token")
	default:
		s.logger.Error("auth request failed", "error", err)
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/internal-error",
			Title:  "Internal Server Error",
			Status: http.StatusInternalServerError,
			Detail: "an unexpected authentication error occurred",
		})
	}
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	if r.Body == nil {
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/validation",
			Title:  "Validation Failed",
			Status: http.StatusUnprocessableEntity,
			Detail: "request body is required",
		})
		return false
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxJSONBodyBytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/validation",
			Title:  "Validation Failed",
			Status: http.StatusUnprocessableEntity,
			Detail: "invalid JSON body",
		})
		return false
	}
	return true
}
