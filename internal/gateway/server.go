package gateway

import (
	"cmp"
	"log/slog"
	"net/http"
	"net/netip"
	"time"

	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"

	"github.com/deivi/api-gateway/internal/auth"
	"github.com/deivi/api-gateway/internal/obs"
	"github.com/deivi/api-gateway/internal/resilience"
	"github.com/deivi/api-gateway/internal/routing"
)

// defaultRequestDeadline mirrors the default of REQUEST_DEADLINE_MS, for callers that leave it out.
const defaultRequestDeadline = 15 * time.Second

// HealthView is the poller's verdict per instance; *health.Snapshot satisfies it.
type HealthView interface {
	Healthy(instance string) bool
}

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
	Upstream         http.RoundTripper    // nil = the pool of RNF-10
	Ejector          *resilience.Ejector  // nil = a fresh one
	Budgets          *resilience.Budgets  // nil = a fresh one
	Breakers         *resilience.Breakers // nil = a fresh one
	Health           HealthView           // nil = every instance healthy
	Hijacked         *Hijacked            // connections taken over, for the shutdown; nil = not tracked
	RequestDeadline  time.Duration        // REQUEST_DEADLINE_MS; 0 = 15 s
	Tracing          trace.TracerProvider // nil = no traces (CA-31.1)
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
	if opts.Tracing == nil {
		opts.Tracing = noop.NewTracerProvider()
	}
	h := newProxy(newRoundTripper(opts), opts.TrustedProxies, log)
	if opts.RateLimiter != nil {
		h = rateLimit(opts.RateLimiter, opts.TrustedProxies, opts.Now, opts.Metrics, log, h)
	}
	h = authenticate(opts.Auth, log, h)
	h = routeMatch(tables, h)
	h = sizeLimit(opts.MaxBodyBytes, h)
	h = cors(opts.CORSOrigins, opts.CORSAllowHeaders, h)
	return logging(log, opts.Metrics, opts.Hijacked, opts.Tracing.Tracer(tracerName), opts.Now, h)
}

// newRoundTripper is the proxy's transport over opts.Upstream, or over the RNF-10 pool.
func newRoundTripper(opts Options) *transport {
	if opts.Upstream == nil {
		opts.Upstream = newTransport(cmp.Or(opts.RequestDeadline, defaultRequestDeadline))
	}
	if opts.Ejector == nil {
		opts.Ejector = resilience.NewEjector(time.Now)
	}
	if opts.Budgets == nil {
		opts.Budgets = resilience.NewBudgets(time.Now)
	}
	if opts.Breakers == nil {
		opts.Breakers = resilience.NewBreakers(time.Now)
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.Metrics == nil {
		opts.Metrics = obs.NewMetrics(nil)
	}
	return &transport{
		inner:    opts.Upstream,
		bal:      &balancer{inRotation: inRotation(opts)},
		ejector:  opts.Ejector,
		budgets:  opts.Budgets,
		breakers: opts.Breakers,
		deadline: cmp.Or(opts.RequestDeadline, defaultRequestDeadline),
		metrics:  opts.Metrics,
		now:      opts.Now,
	}
}

// inRotation is the balancing's view of an instance: out if ejected or past the poller's threshold,
// whichever comes first (S-20, CA-03.6).
func inRotation(opts Options) func(string) bool {
	return func(i string) bool {
		return !opts.Ejector.Ejected(i) && (opts.Health == nil || opts.Health.Healthy(i))
	}
}

// Sources are the gauges of the breaker and of the instances, over the routes in the current table
// and the state of opts; the caller passes the same Breakers and Ejector it gives NewHandler.
func Sources(tables Tables, opts Options) obs.Sources {
	routes := func() []routing.Route {
		if t := tables.Current(); t != nil {
			return t.Entries()
		}
		return nil
	}
	return obs.Sources{
		Breakers: func() []obs.BreakerState {
			var out []obs.BreakerState
			seen := map[string]bool{}
			for _, r := range routes() {
				if !seen[r.ServiceID] {
					seen[r.ServiceID] = true
					out = append(out, obs.BreakerState{Service: r.ServiceName, State: int(opts.Breakers.State(r.ServiceID))})
				}
			}
			return out
		},
		Instances: func() []obs.InstanceState {
			var out []obs.InstanceState
			seen := map[[2]string]bool{}
			in := inRotation(opts)
			for _, r := range routes() {
				for _, i := range instances(&r) {
					if k := [2]string{r.ServiceName, i}; !seen[k] {
						seen[k] = true
						out = append(out, obs.InstanceState{Service: r.ServiceName, Instance: i, InRotation: in(i)})
					}
				}
			}
			return out
		},
	}
}
