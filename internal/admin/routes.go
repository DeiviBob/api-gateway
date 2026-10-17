package admin

import (
	"encoding/json"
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

// pathRouteID parses the {id} of the path; a malformed one is just a missing route (CA-18.8).
func pathRouteID(w http.ResponseWriter, r *http.Request) (string, bool) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httpx.Error(w, r, http.StatusNotFound, "route not found")
		return "", false
	}
	return id.String(), true
}

// updateRoute handles PATCH /gateway/routes/{id}: only the sent fields change (CA-18.4).
func (s *server) updateRoute(w http.ResponseWriter, r *http.Request) {
	id, ok := pathRouteID(w, r)
	if !ok {
		return
	}
	var patch map[string]json.RawMessage
	if !s.decode(w, r, &patch) {
		return
	}
	route, auditID, err := s.Registry.UpdateRoute(r.Context(), id, patch, string(roleFrom(r)), httpx.RequestID(r.Context()))
	if s.written(w, r, "update route", auditID, err) {
		httpx.WriteJSON(w, http.StatusOK, route)
	}
}

// deleteRoute handles DELETE /gateway/routes/{id} (CA-18.6).
func (s *server) deleteRoute(w http.ResponseWriter, r *http.Request) {
	id, ok := pathRouteID(w, r)
	if !ok {
		return
	}
	auditID, err := s.Registry.DeleteRoute(r.Context(), id, string(roleFrom(r)), httpx.RequestID(r.Context()))
	if s.written(w, r, "delete route", auditID, err) {
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
	}
}
