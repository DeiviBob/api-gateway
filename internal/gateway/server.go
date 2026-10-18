package gateway

import (
	"log/slog"
	"net/http"
	"net/netip"
	"time"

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
	RateLimiter      RateLimiter  // nil = no rate limit stage
	Now              func() time.Time
}

// NewHandler builds the public pipeline: Logging → CORS → SizeLimit → RouteMatch → Auth → RateLimit → Proxy;
// Filters run inside the proxy, on the outgoing headers.
func NewHandler(tables Tables, opts Options, log *slog.Logger) http.Handler {
	if opts.Metrics == nil {
		opts.Metrics = obs.NewMetrics(nil)
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	h := newProxy(opts.TrustedProxies, log)
	if opts.RateLimiter != nil {
		h = rateLimit(opts.RateLimiter, opts.TrustedProxies, opts.Now, opts.Metrics, log, h)
	}
	h = authenticate(opts.Auth, log, h)
	h = routeMatch(tables, h)
	h = sizeLimit(opts.MaxBodyBytes, h)
	h = cors(opts.CORSOrigins, opts.CORSAllowHeaders, h)
	return logging(log, opts.Metrics, h)
}
