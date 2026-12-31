package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"coffeelog/internal/auth"
	"coffeelog/internal/store"
)

type passkeyFinishRegisterRequest struct {
	ChallengeID string          `json:"challenge_id"`
	Nickname    string          `json:"nickname"`
	Credential  json.RawMessage `json:"credential"`
}

type passkeyBeginLoginRequest struct {
	Email string `json:"email"`
}

type passkeyFinishLoginRequest struct {
	ChallengeID string          `json:"challenge_id"`
	IssueTokens bool            `json:"issue_tokens"`
	Credential  json.RawMessage `json:"credential"`
}

type renamePasskeyRequest struct {
	Nickname string `json:"nickname"`
}

func (s *Server) handleListPasskeys(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeUnauthorized(w, "authentication required")
		return
	}
	items, err := s.passkeys.ListCredentials(r.Context(), user.ID)
	if err != nil {
		s.logger.Error("list passkeys failed", "error", err)
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/internal-error",
			Title:  "Internal Server Error",
			Status: http.StatusInternalServerError,
			Detail: "failed to list passkeys",
		})
		return
	}
	WriteJSON(w, http.StatusOK, struct {
		Items []store.PasskeyCredential `json:"items"`
	}{Items: items})
}

func (s *Server) handleBeginPasskeyRegistration(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeUnauthorized(w, "authentication required")
		return
	}
	res, err := s.passkeys.BeginRegistration(r.Context(), user)
	if err != nil {
		s.writePasskeyError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, res)
}

func (s *Server) handleFinishPasskeyRegistration(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeUnauthorized(w, "authentication required")
		return
	}
	var req passkeyFinishRegisterRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	cred, err := s.passkeys.FinishRegistration(r.Context(), user, req.ChallengeID, req.Nickname, req.Credential)
	if err != nil {
		s.writePasskeyError(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, cred)
}

func (s *Server) handleBeginPasskeyLogin(w http.ResponseWriter, r *http.Request) {
	var req passkeyBeginLoginRequest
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
	res, err := s.passkeys.BeginLogin(r.Context(), req.Email)
	if err != nil {
		s.writePasskeyError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, res)
}

func (s *Server) handleFinishPasskeyLogin(w http.ResponseWriter, r *http.Request) {
	var req passkeyFinishLoginRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	res, err := s.passkeys.FinishLogin(r.Context(), req.ChallengeID, req.Credential, r.UserAgent(), req.IssueTokens)
	if err != nil {
		s.writePasskeyError(w, err)
		return
	}
	s.setSessionCookie(w, res.SessionToken)
	WriteJSON(w, http.StatusOK, authSessionResponse{
		User:   res.User,
		Tokens: res.Tokens,
	})
}

func (s *Server) handleRenamePasskey(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeUnauthorized(w, "authentication required")
		return
	}
	var req renamePasskeyRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	cred, err := s.passkeys.RenameCredential(r.Context(), user.ID, r.PathValue("credentialId"), req.Nickname)
	if err != nil {
		s.writePasskeyError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, cred)
}

func (s *Server) handleDeletePasskey(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeUnauthorized(w, "authentication required")
		return
	}
	if err := s.passkeys.DeleteCredential(r.Context(), user.ID, r.PathValue("credentialId")); err != nil {
		s.writePasskeyError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) writePasskeyError(w http.ResponseWriter, err error) {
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
	case errors.Is(err, auth.ErrPasskeyVerificationFailed), errors.Is(err, auth.ErrPasskeyChallengeInvalid):
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/validation",
			Title:  "Validation Failed",
			Status: http.StatusUnprocessableEntity,
			Detail: err.Error(),
		})
	case errors.Is(err, auth.ErrInvalidCredentials):
		writeUnauthorized(w, "invalid passkey or credentials")
	case errors.Is(err, store.ErrNotFound):
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/not-found",
			Title:  "Not Found",
			Status: http.StatusNotFound,
			Detail: "passkey not found",
		})
	case errors.Is(err, store.ErrLastAuthFactor):
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/conflict",
			Title:  "Conflict",
			Status: http.StatusConflict,
			Detail: "cannot remove your last sign-in method",
		})
	case errors.Is(err, store.ErrConflict):
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/conflict",
			Title:  "Conflict",
			Status: http.StatusConflict,
			Detail: "passkey credential already exists",
		})
	default:
		s.logger.Error("passkey request failed", "error", err)
		WriteProblem(w, Problem{
			Type:   "https://coffeelog.local/problems/internal-error",
			Title:  "Internal Server Error",
			Status: http.StatusInternalServerError,
			Detail: "an unexpected passkey error occurred",
		})
	}
}
