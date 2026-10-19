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
	var raw map[string]json.RawMessage
	if !s.decode(w, r, &raw) {
		return
	}
	in := catalog.NewRouteInput()
	err := catalog.DecodeRoute(raw, &in)
	var route catalog.Route
	var auditID string
	if err == nil {
		route, auditID, err = s.Registry.CreateRoute(r.Context(), in, string(roleFrom(r)), httpx.RequestID(r.Context()))
	}
	if s.written(w, r, "create route", auditID, err) {
		setTarget(r, route.ID)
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

// setWeight handles PATCH /gateway/routes/{id}/weight (CA-19.1).
func (s *server) setWeight(w http.ResponseWriter, r *http.Request) {
	id, ok := pathRouteID(w, r)
	var in struct {
		Weight *int `json:"weight"`
	}
	if !ok || !s.decodeRequired(w, r, &in, func() bool { return in.Weight != nil }) {
		return
	}
	auditID, err := s.Registry.SetWeight(r.Context(), id, *in.Weight, string(roleFrom(r)), httpx.RequestID(r.Context()))
	if s.written(w, r, "set weight", auditID, err) {
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"status": "updated", "weight": *in.Weight})
	}
}

// setRateLimit handles PATCH /gateway/routes/{id}/rate-limit (CA-19.2).
func (s *server) setRateLimit(w http.ResponseWriter, r *http.Request) {
	id, ok := pathRouteID(w, r)
	var in struct {
		RPM *int `json:"rate_limit_rpm"`
	}
	if !ok || !s.decodeRequired(w, r, &in, func() bool { return in.RPM != nil }) {
		return
	}
	auditID, err := s.Registry.SetRateLimit(r.Context(), id, *in.RPM, string(roleFrom(r)), httpx.RequestID(r.Context()))
	if s.written(w, r, "set rate limit", auditID, err) {
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"status": "updated", "rate_limit_rpm": *in.RPM})
	}
}

// replaceUpstreams handles PUT /gateway/routes/{id}/upstreams (CA-19.3).
func (s *server) replaceUpstreams(w http.ResponseWriter, r *http.Request) {
	id, ok := pathRouteID(w, r)
	var in struct {
		URLs []string `json:"upstream_urls"`
	}
	if !ok || !s.decode(w, r, &in) {
		return
	}
	auditID, err := s.Registry.ReplaceUpstreams(r.Context(), id, in.URLs, string(roleFrom(r)), httpx.RequestID(r.Context()))
	if s.written(w, r, "replace upstreams", auditID, err) {
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"status": "updated", "upstream_urls": in.URLs})
	}
}
