package gateway

import (
	"log/slog"
	"net/http"
	"net/netip"

	"github.com/deivi/api-gateway/internal/routing"
)

// Tables gives the current route table; *routing.Reloader satisfies it.
type Tables interface {
	Current() *routing.Table
}

// Options are the settings of the public pipeline, from config.
type Options struct {
	TrustedProxies   []netip.Prefix
	CORSOrigins      []string // "*" = any origin, without credentials
	CORSAllowHeaders []string // added to the fixed list (S-05)
	MaxBodyBytes     int64
}

// NewHandler builds the public pipeline: Logging → CORS → SizeLimit → RouteMatch → Proxy. The stages of
// later tasks (Auth, RateLimit, Filters) slot in after RouteMatch, in that order.
func NewHandler(tables Tables, opts Options, log *slog.Logger) http.Handler {
	h := routeMatch(tables, newProxy(opts.TrustedProxies, log))
	h = sizeLimit(opts.MaxBodyBytes, h)
	h = cors(opts.CORSOrigins, opts.CORSAllowHeaders, h)
	return logging(log, h)
}
