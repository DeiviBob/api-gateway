package admin

import (
	"context"
	"net/http"
	"time"

	"github.com/deivi/api-gateway/internal/platform/httpx"
)

// readyDBTimeout is the limit of the database check of /readyz (CA-32.2).
const readyDBTimeout = time.Second

// healthz answers without checking any dependency (CA-32.1).
func healthz(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }

// readyz needs no shutdown in progress, a loaded table and a database that answers in < 1 s (CA-32.2, CA-32.3).
// Redis is not checked: the gateway works degraded without it (CA-32.4).
func (s *server) readyz(w http.ResponseWriter, r *http.Request) {
	if s.ShuttingDown != nil && s.ShuttingDown.Load() { // out of rotation while the public port drains (RN-19)
		httpx.Error(w, r, http.StatusServiceUnavailable, "shutting down")
		return
	}
	if s.Tables.Current() == nil {
		httpx.Error(w, r, http.StatusServiceUnavailable, "routes not loaded")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), readyDBTimeout)
	defer cancel()
	if err := s.DB.Ping(ctx); err != nil {
		s.Log.Warn("readyz: database unavailable", "request_id", httpx.RequestID(r.Context()), "error", err)
		httpx.Error(w, r, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	w.WriteHeader(http.StatusOK)
}
