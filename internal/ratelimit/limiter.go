package ratelimit

import (
	"context"
	"crypto/rand"
	_ "embed"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/deivi/api-gateway/internal/config"
)

//go:embed sliding_window.lua
var slidingWindowSrc string

var slidingWindow = redis.NewScript(slidingWindowSrc)

// Limit is one window to check: its Redis key and requests per minute; RPM ≤ 0 means no limit (CA-12.5).
type Limit struct {
	Key string
	RPM int
}

// RouteKey is the per-route, per-client window (fuente §7.1).
func RouteKey(routeID, client string) string { return "rl:r:" + routeID + ":" + client }

// ConsumerKey is the window of an API key across all routes (CA-12.4).
func ConsumerKey(apiKeyID string) string { return "rl:k:" + apiKeyID }

// Decision is the outcome for the request. Limit, Remaining and Reset describe the limit with the
// least room left (CA-12.6); Limit is 0 when no limit applied.
type Decision struct {
	Allowed    bool
	Limit      int
	Remaining  int
	Reset      time.Duration // until the oldest request of that window leaves it
	RetryAfter time.Duration // when denied: until every exceeded window has room again (CA-12.2)
}

// Limiter checks every limit of a request in one EVALSHA, so all gateway instances share the
// windows (CA-12.3) and the check is atomic.
type Limiter struct {
	rdb    redis.Scripter
	window time.Duration
}

// New returns a limiter with the fixed one-minute window of fuente §10.
func New(rdb redis.Scripter) *Limiter { return &Limiter{rdb: rdb, window: config.RateLimitWindow} }

// Allow counts the request in every window if none is full, and only then (a rejected request uses no
// room). now is the gateway's clock, not Redis's. An error means the store failed; the caller fails open.
func (l *Limiter) Allow(ctx context.Context, now time.Time, reqID string, limits ...Limit) (Decision, error) {
	active := limits[:0:0]
	for _, lim := range limits {
		if lim.RPM > 0 {
			active = append(active, lim)
		}
	}
	if len(active) == 0 {
		return Decision{Allowed: true}, nil
	}
	nowMS := now.UnixMilli()
	keys := make([]string, len(active))
	// The random part keeps two requests in the same ms apart, even with a client-chosen request id.
	args := []any{nowMS, l.window.Milliseconds(), fmt.Sprintf("%d-%s-%s", nowMS, reqID, rand.Text())}
	for i, lim := range active {
		keys[i] = lim.Key
		args = append(args, lim.RPM)
	}
	res, err := slidingWindow.Run(ctx, l.rdb, keys, args...).Int64Slice()
	if err != nil {
		return Decision{}, fmt.Errorf("ratelimit: %w", err)
	}
	if len(res) != 1+2*len(active) {
		return Decision{}, fmt.Errorf("ratelimit: unexpected reply of %d values", len(res))
	}
	d := Decision{Allowed: res[0] == 1}
	for i, lim := range active {
		count, oldest := int(res[1+2*i]), res[2+2*i]
		reset := time.Duration(oldest+l.window.Milliseconds()-nowMS) * time.Millisecond
		remaining := max(lim.RPM-count, 0)
		if i == 0 || remaining < d.Remaining {
			d.Limit, d.Remaining, d.Reset = lim.RPM, remaining, reset
		}
		if !d.Allowed && count >= lim.RPM {
			d.RetryAfter = max(d.RetryAfter, reset)
		}
	}
	return d, nil
}
