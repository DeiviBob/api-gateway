package admin

import (
	"errors"
	"net/http"

	"github.com/deivi/api-gateway/internal/apikeys"
	"github.com/deivi/api-gateway/internal/platform/httpx"
)

// keyResult maps an apikeys error to its status and reports whether the caller may answer success.
// API keys are not part of the route table, so nothing is reloaded.
func (s *server) keyResult(w http.ResponseWriter, r *http.Request, op string, err error) bool {
	switch {
	case err == nil:
		return true
	case errors.Is(err, apikeys.ErrInvalid):
		httpx.Error(w, r, http.StatusBadRequest, err.Error())
	case errors.Is(err, apikeys.ErrNotFound):
		httpx.Error(w, r, http.StatusNotFound, "api key not found")
	default:
		s.internalError(w, r, op, err)
	}
	return false
}

// createAPIKey handles POST /gateway/apikeys (CA-21.1, CA-21.2).
func (s *server) createAPIKey(w http.ResponseWriter, r *http.Request) {
	var in apikeys.CreateInput
	if !s.decode(w, r, &in) {
		return
	}
	created, err := s.APIKeys.Create(r.Context(), in, string(roleFrom(r)), httpx.RequestID(r.Context()))
	if s.keyResult(w, r, "create api key", err) {
		setTarget(r, created.ID)
		httpx.WriteJSON(w, http.StatusCreated, created)
	}
}

// listAPIKeys handles GET /gateway/apikeys (CA-21.3).
func (s *server) listAPIKeys(w http.ResponseWriter, r *http.Request) {
	keys, err := s.APIKeys.List(r.Context())
	if s.keyResult(w, r, "list api keys", err) {
		httpx.WriteJSON(w, http.StatusOK, keys)
	}
}

// revokeAPIKey handles DELETE /gateway/apikeys/{id} (CA-21.4).
func (s *server) revokeAPIKey(w http.ResponseWriter, r *http.Request) {
	err := s.APIKeys.Revoke(r.Context(), r.PathValue("id"), string(roleFrom(r)), httpx.RequestID(r.Context()))
	if s.keyResult(w, r, "revoke api key", err) {
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "revoked"})
	}
}

// rotateAPIKey handles POST /gateway/apikeys/{id}/rotate; the body is optional (CA-22.1).
func (s *server) rotateAPIKey(w http.ResponseWriter, r *http.Request) {
	var in struct {
		GraceSeconds *int `json:"grace_seconds"`
	}
	if !s.decodeOptional(w, r, &in) {
		return
	}
	created, err := s.APIKeys.Rotate(r.Context(), r.PathValue("id"), in.GraceSeconds, string(roleFrom(r)), httpx.RequestID(r.Context()))
	if s.keyResult(w, r, "rotate api key", err) {
		httpx.WriteJSON(w, http.StatusCreated, created)
	}
}
