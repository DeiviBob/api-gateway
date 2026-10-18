package gateway

import (
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/deivi/api-gateway/internal/config"
	"github.com/deivi/api-gateway/internal/platform/httpx"
)

const (
	corsFixedHeaders = "Authorization, Content-Type, X-API-Key, X-Request-Id, Accept, Origin"
	corsMethods      = "GET, POST, PUT, PATCH, DELETE, OPTIONS"
)

// cors answers CORS before routing and auth, so a preflight never sees a 404 or 401 (fuente §4.2).
// Upstream Access-Control-* headers are dropped in the proxy (CA-06.6), so these are the only ones.
func cors(origins, extraHeaders []string, next http.Handler) http.Handler {
	allowHeaders := strings.Join(append([]string{corsFixedHeaders}, extraHeaders...), ", ")
	wildcard := slices.Contains(origins, "*")
	maxAge := strconv.Itoa(int(config.CORSMaxAge.Seconds()))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin == "" { // not a CORS request (CA-06.1)
			next.ServeHTTP(w, r)
			return
		}
		listed := slices.Contains(origins, origin)
		if !listed && !wildcard {
			httpx.Error(w, r, http.StatusForbidden, "origin not allowed")
			return
		}
		h := w.Header()
		h.Set("Access-Control-Allow-Origin", origin)
		if listed { // never with the wildcard (CA-06.4)
			h.Set("Access-Control-Allow-Credentials", "true")
		}
		h.Set("Access-Control-Allow-Headers", allowHeaders)
		h.Set("Access-Control-Allow-Methods", corsMethods)
		h.Set("Vary", "Origin")
		if r.Method == http.MethodOptions { // preflight (CA-06.5)
			h.Set("Access-Control-Max-Age", maxAge)
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
