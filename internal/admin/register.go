package admin

import (
	"errors"
	"net/http"

	"github.com/deivi/api-gateway/internal/catalog"
	"github.com/deivi/api-gateway/internal/platform/httpx"
)

// register handles POST /gateway/register and rebuilds the table before answering (CA-16.8).
func (s *server) register(w http.ResponseWriter, r *http.Request) {
	var in catalog.RegisterInput
	if !s.decode(w, r, &in) {
		return
	}
	reqID := httpx.RequestID(r.Context())
	res, err := s.Registry.Register(r.Context(), in, string(roleFrom(r)), reqID)
	switch {
	case errors.Is(err, catalog.ErrInvalid), errors.Is(err, catalog.ErrDiscovery):
		status := http.StatusBadRequest
		if errors.Is(err, catalog.ErrDiscovery) {
			status = http.StatusBadGateway
		}
		httpx.Error(w, r, status, err.Error())
		return
	case err != nil:
		s.internalError(w, r, "register", err)
		return
	}
	// shortcut: the change is saved even if the rebuild fails; the audit row with result=error is T-16 (S-04).
	if err := s.Tables.Reload(r.Context()); err != nil {
		s.Log.Error("register: table rebuild failed", "request_id", reqID, "error", err)
		httpx.Error(w, r, http.StatusInternalServerError, "table rebuild failed")
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, struct {
		Status string `json:"status"`
		Routes int    `json:"routes"`
	}{"registered", res.Routes})
}
