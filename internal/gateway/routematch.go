package gateway

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"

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

// routeMatch normalizes the path and resolves the route: 414 `uri too long` (CA-07.4), 400 `method override
// not allowed` (CA-07.6), 400 `invalid path` (CA-01.8) or 404 `route not found`, before any upstream is called.
func routeMatch(tables Tables, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// RawPath is the path as sent; EscapedPath drops it (and re-escapes a decoded %2F) when it holds a raw `{`, `"`… (H-25).
		sent := cmp.Or(r.URL.RawPath, r.URL.EscapedPath())
		if len(sent) > config.MaxPathBytes { // the lookup walks the path once per route (H-71)
			httpx.Error(w, r, http.StatusRequestURITooLong, "uri too long")
			return
		}
		if methodOverride(r) { // before Normalize: an override is refused whatever the path (C-09)
			httpx.Error(w, r, http.StatusBadRequest, "method override not allowed")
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

// methodOverrideHeaders are the headers frameworks read to run another method than the one sent.
var methodOverrideHeaders = [...]string{"X-HTTP-Method-Override", "X-HTTP-Method", "X-Method-Override"}

// methodOverride reports whether the request asks for another method than the one the auth and the route
// saw: an override header, with any value and in any spelling a CGI-style server would fold to it ("_"
// for "-"), or a "_method" parameter in the query of a POST (CA-07.6, C-09). It is refused rather than
// stripped: stripping would run, silently, the POST that carries a DELETE. The body is not read (S-39).
func methodOverride(r *http.Request) bool {
	for k := range r.Header {
		for _, name := range methodOverrideHeaders {
			if equalFoldDash(k, name) {
				return true
			}
		}
	}
	if !strings.EqualFold(r.Method, http.MethodPost) { // as the route takes it (B-36)
		return false
	}
	for q := r.URL.RawQuery; q != ""; {
		var pair string
		pair, q, _ = strings.Cut(q, "&")
		key, _, _ := strings.Cut(pair, "=")
		if strings.ContainsAny(key, "%+") {
			key, _ = url.QueryUnescape(key)
		}
		if key == "_method" {
			return true
		}
	}
	return false
}
