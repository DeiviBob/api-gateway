package admin

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/deivi/api-gateway/internal/catalog"
	"github.com/deivi/api-gateway/internal/platform/httpx"
)

// reloadTimeout bounds the table rebuild that follows a write.
const reloadTimeout = 5 * time.Second

// register handles POST /gateway/register and rebuilds the table before answering (CA-16.8).
func (s *server) register(w http.ResponseWriter, r *http.Request) {
	var in catalog.RegisterInput
	if !s.decode(w, r, &in) {
		return
	}
	reqID := httpx.RequestID(r.Context())
	res, err := s.Registry.Register(r.Context(), in, string(roleFrom(r)), reqID)
	switch {
	case errors.Is(err, catalog.ErrInvalid):
		httpx.Error(w, r, http.StatusBadRequest, err.Error())
		return
	case errors.Is(err, catalog.ErrConflict):
		httpx.Error(w, r, http.StatusConflict, err.Error())
		return
	case errors.Is(err, catalog.ErrDiscovery):
		httpx.Error(w, r, http.StatusBadGateway, err.Error())
		return
	case err != nil:
		s.internalError(w, r, "register", err)
		return
	}
	// shortcut: the change is saved even if the rebuild fails; the audit row with result=error is T-16 (S-04).
	// The change is committed: a client that hangs up must not leave the table stale (CA-25.2).
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), reloadTimeout)
	defer cancel()
	if err := s.Tables.Reload(ctx); err != nil {
		s.Log.Error("register: table rebuild failed", "request_id", reqID, "error", err)
		httpx.Error(w, r, http.StatusInternalServerError, "table rebuild failed")
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, struct {
		Status string `json:"status"`
		Routes int    `json:"routes"`
	}{"registered", res.Routes})
}
