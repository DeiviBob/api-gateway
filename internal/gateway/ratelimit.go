package gateway

import (
	"context"
	"log/slog"
	"math"
	"net/http"
	"net/netip"
	"strconv"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"github.com/deivi/api-gateway/internal/auth"
	"github.com/deivi/api-gateway/internal/obs"
	"github.com/deivi/api-gateway/internal/platform/httpx"
	"github.com/deivi/api-gateway/internal/ratelimit"
)

// RateLimiter is satisfied by *ratelimit.Limiter.
type RateLimiter interface {
	Allow(ctx context.Context, now time.Time, reqID string, limits ...ratelimit.Limit) (ratelimit.Decision, error)
}

// rateLimit applies the route's per-client limit and the API key's limit in one store call (HU-12).
// The client is the authenticated user, or the IP (CA-12.7). With neither limit it does nothing
// (CA-12.5); a store failure lets the request through and counts it (CA-12.8, RN-03).
func rateLimit(l RateLimiter, trusted []netip.Prefix, now func() time.Time, metrics *obs.Metrics, log *slog.Logger, next http.Handler) http.Handler {
	var down atomic.Bool // log the store's failure and recovery once, not per request
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m := r.Context().Value(matchKey{}).(match)
		id, authed := auth.FromContext(r.Context())
		client := id.UserID
		if !authed {
			client = httpx.ClientIP(r, trusted).String()
		}
		limits := make([]ratelimit.Limit, 0, 2)
		if m.route.RateLimitRPM > 0 {
			limits = append(limits, ratelimit.Limit{Key: ratelimit.RouteKey(m.route.ID, client), RPM: m.route.RateLimitRPM})
		}
		if id.APIKeyID != "" && id.KeyRPM > 0 {
			limits = append(limits, ratelimit.Limit{Key: ratelimit.ConsumerKey(id.APIKeyID), RPM: id.KeyRPM})
		}
		if len(limits) == 0 {
			next.ServeHTTP(w, r)
			return
		}
		ctx, span := startSpan(r.Context(), "ratelimit") // CA-31.3; only when the store is asked
		d, err := l.Allow(ctx, now(), httpx.RequestID(r.Context()), limits...)
		span.SetAttributes(attribute.Bool("gateway.ratelimit.allowed", err != nil || d.Allowed))
		endSpan(span, err)
		if err != nil {
			metrics.RateLimitStoreError()
			if !down.Swap(true) {
				log.Error("rate limit store unavailable, letting requests through", "error", err)
			}
			next.ServeHTTP(w, r)
			return
		}
		if down.Swap(false) {
			log.Info("rate limit store back")
		}
		h := w.Header()
		h.Set("X-RateLimit-Limit", strconv.Itoa(d.Limit))
		h.Set("X-RateLimit-Remaining", strconv.Itoa(d.Remaining))
		h.Set("X-RateLimit-Reset", seconds(d.Reset))
		if !d.Allowed {
			h.Set("Retry-After", seconds(d.RetryAfter))
			httpx.Error(w, r, http.StatusTooManyRequests, "rate limit exceeded")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// seconds rounds up (CA-12.2).
func seconds(d time.Duration) string {
	return strconv.FormatInt(int64(math.Ceil(d.Seconds())), 10)
}
