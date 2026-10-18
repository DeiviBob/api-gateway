package gateway

import (
	"log/slog"
	"net/http"
	"net/netip"

	"github.com/deivi/api-gateway/internal/auth"
	"github.com/deivi/api-gateway/internal/obs"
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
	Auth             *auth.Registry
	Metrics          *obs.Metrics // nil = a private registry nobody scrapes
}

// NewHandler builds the public pipeline: Logging → CORS → SizeLimit → RouteMatch → Auth → Proxy. The stages
// of later tasks (RateLimit, Filters) slot in after Auth, in that order.
func NewHandler(tables Tables, opts Options, log *slog.Logger) http.Handler {
	h := authenticate(opts.Auth, log, newProxy(opts.TrustedProxies, log))
	h = routeMatch(tables, h)
	h = sizeLimit(opts.MaxBodyBytes, h)
	h = cors(opts.CORSOrigins, opts.CORSAllowHeaders, h)
	if opts.Metrics == nil {
		opts.Metrics = obs.NewMetrics(nil)
	}
	return logging(log, opts.Metrics, h)
}
