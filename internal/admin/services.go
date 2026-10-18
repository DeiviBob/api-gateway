package admin

import (
	"net/http"

	"github.com/deivi/api-gateway/internal/platform/httpx"
)

// deleteService handles DELETE /gateway/services/{name} (CA-20.1).
func (s *server) deleteService(w http.ResponseWriter, r *http.Request) {
	auditID, err := s.Registry.DeleteService(r.Context(), r.PathValue("name"), string(roleFrom(r)), httpx.RequestID(r.Context()))
	if s.written(w, r, "delete service", auditID, err) {
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "deregistered"})
	}
}

// deactivateService handles POST /gateway/services/{name}/deactivate (CA-20.2).
func (s *server) deactivateService(w http.ResponseWriter, r *http.Request) {
	auditID, err := s.Registry.DeactivateService(r.Context(), r.PathValue("name"), string(roleFrom(r)), httpx.RequestID(r.Context()))
	if s.written(w, r, "deactivate service", auditID, err) {
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "deactivated"})
	}
}
