package gateway

import (
	"cmp"
	"log/slog"
	"net/http"
	"net/netip"
	"time"

	"github.com/deivi/api-gateway/internal/auth"
	"github.com/deivi/api-gateway/internal/obs"
	"github.com/deivi/api-gateway/internal/resilience"
	"github.com/deivi/api-gateway/internal/routing"
)

// defaultRequestDeadline mirrors the default of REQUEST_DEADLINE_MS, for callers that leave it out.
const defaultRequestDeadline = 15 * time.Second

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
	Upstream         http.RoundTripper   // nil = the pool of RNF-10
	Ejector          *resilience.Ejector // nil = a fresh one
	Budgets          *resilience.Budgets // nil = a fresh one
	RequestDeadline  time.Duration       // REQUEST_DEADLINE_MS; 0 = 15 s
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
	h := newProxy(newRoundTripper(opts), opts.TrustedProxies, log)
	if opts.RateLimiter != nil {
		h = rateLimit(opts.RateLimiter, opts.TrustedProxies, opts.Now, opts.Metrics, log, h)
	}
	h = authenticate(opts.Auth, log, h)
	h = routeMatch(tables, h)
	h = sizeLimit(opts.MaxBodyBytes, h)
	h = cors(opts.CORSOrigins, opts.CORSAllowHeaders, h)
	return logging(log, opts.Metrics, h)
}

// newRoundTripper is the proxy's transport over opts.Upstream, or over the RNF-10 pool.
func newRoundTripper(opts Options) *transport {
	if opts.Upstream == nil {
		opts.Upstream = newTransport()
	}
	if opts.Ejector == nil {
		opts.Ejector = resilience.NewEjector(time.Now)
	}
	if opts.Budgets == nil {
		opts.Budgets = resilience.NewBudgets(time.Now)
	}
	if opts.Metrics == nil {
		opts.Metrics = obs.NewMetrics(nil)
	}
	return &transport{
		inner:    opts.Upstream,
		bal:      &balancer{inRotation: func(i string) bool { return !opts.Ejector.Ejected(i) }},
		ejector:  opts.Ejector,
		budgets:  opts.Budgets,
		deadline: cmp.Or(opts.RequestDeadline, defaultRequestDeadline),
		metrics:  opts.Metrics,
	}
}
