package gateway

import (
	"context"
	"errors"
	"net/http"

	"github.com/deivi/api-gateway/internal/platform/httpx"
	"github.com/deivi/api-gateway/internal/routing"
)

type matchKey struct{}

// match is what RouteMatch hands to the later stages.
type match struct {
	route *routing.Route
	path  string // normalized and decoded (routing.Normalize)
}

// routeMatch normalizes the path and resolves the route: 400 `invalid path` (CA-01.8)
// or 404 `route not found`, before any upstream is called.
func routeMatch(tables Tables, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path, err := routing.Normalize(r.URL.EscapedPath())
		if errors.Is(err, routing.ErrInvalidPath) {
			httpx.Error(w, r, http.StatusBadRequest, "invalid path")
			return
		}
		tbl := tables.Current()
		if tbl == nil { // the public port only opens once a table is loaded (D-16); this is a safety net
			httpx.Error(w, r, http.StatusNotFound, "route not found")
			return
		}
		route, ok := tbl.Lookup(r.Method, r.Host, path)
		if !ok {
			httpx.Error(w, r, http.StatusNotFound, "route not found")
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), matchKey{}, match{route, path})))
	})
}
