package admin

import (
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
	setTarget(r, in.Name)
	res, err := s.Registry.Register(r.Context(), in, string(roleFrom(r)), httpx.RequestID(r.Context()))
	for _, warning := range res.Warnings { // CA-17.9
		s.Log.Warn("register: "+warning, "request_id", httpx.RequestID(r.Context()), "service", in.Name)
	}
	if s.written(w, r, "register", res.AuditID, err) {
		httpx.WriteJSON(w, http.StatusCreated, struct {
			Status string `json:"status"`
			Routes int    `json:"routes"`
		}{"registered", res.Routes})
	}
}
