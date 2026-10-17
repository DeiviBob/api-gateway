package admin

import (
	"net/http"
	"uuid"

	"github.com/deivi/api-gateway/internal/catalog"
	"github.com/deivi/api-gateway/internal/platform/httpx"
)

// listRoutes serves the in-memory table: only active services, and no database round trip (CA-18.7).
func (s *server) listRoutes(w http.ResponseWriter, _ *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, s.Tables.Current().Routes())
}

// createRoute handles POST /gateway/routes (CA-18.1).
func (s *server) createRoute(w http.ResponseWriter, r *http.Request) {
	in := catalog.NewRouteInput()
	if !s.decode(w, r, &in) {
		return
	}
	route, auditID, err := s.Registry.CreateRoute(r.Context(), in, string(roleFrom(r)), httpx.RequestID(r.Context()))
	if s.written(w, r, "create route", auditID, err) {
		httpx.WriteJSON(w, http.StatusCreated, route)
	}
}

// deleteRoute handles DELETE /gateway/routes/{id}; a malformed id is just a missing route (CA-18.8).
func (s *server) deleteRoute(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httpx.Error(w, r, http.StatusNotFound, "route not found")
		return
	}
	auditID, err := s.Registry.DeleteRoute(r.Context(), id.String(), string(roleFrom(r)), httpx.RequestID(r.Context()))
	if s.written(w, r, "delete route", auditID, err) {
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
	}
}
