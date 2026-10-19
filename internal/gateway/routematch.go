package gateway

import (
	"cmp"
	"context"
	"errors"
	"net/http"

	"github.com/deivi/api-gateway/internal/config"
	"github.com/deivi/api-gateway/internal/platform/httpx"
	"github.com/deivi/api-gateway/internal/routing"
)

type matchKey struct{}

// match is what RouteMatch hands to the later stages.
type match struct {
	route *routing.Route
	path  string // normalized and decoded (routing.Normalize)
	raw   string // the same path escaped, for the upstream
}

// routeMatch normalizes the path and resolves the route: 414 `uri too long` (CA-07.4), 400 `invalid path`
// (CA-01.8) or 404 `route not found`, before any upstream is called.
func routeMatch(tables Tables, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// RawPath is the path as sent; EscapedPath drops it (and re-escapes a decoded %2F) when it holds a raw `{`, `"`… (H-25).
		sent := cmp.Or(r.URL.RawPath, r.URL.EscapedPath())
		if len(sent) > config.MaxPathBytes { // the lookup walks the path once per route (H-71)
			httpx.Error(w, r, http.StatusRequestURITooLong, "uri too long")
			return
		}
		path, raw, err := routing.Normalize(sent)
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
		stateOf(r.Context()).service = route.ServiceName
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), matchKey{}, match{route, path, raw})))
	})
}
