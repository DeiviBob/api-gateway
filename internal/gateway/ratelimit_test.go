package gateway

import (
	"bytes"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"github.com/deivi/api-gateway/internal/auth"
	"github.com/deivi/api-gateway/internal/catalog"
	"github.com/deivi/api-gateway/internal/obs"
	"github.com/deivi/api-gateway/internal/ratelimit"
	"github.com/deivi/api-gateway/internal/routing"
)

// keyUser authenticates X-Key as an API key with a 3 rpm consumer limit; no header = anonymous 401.
type keyUser struct{}

func (keyUser) Authenticate(r *http.Request, _ *routing.Route) (auth.Identity, error) {
	k := r.Header.Get("X-Key")
	if k == "" {
		return auth.Identity{}, auth.Unauthorized("missing key")
	}
	return auth.Identity{UserID: "apikey:" + k, APIKeyID: k, KeyRPM: 3}, nil
}

type testClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *testClock) now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }

func (c *testClock) advance(d time.Duration) { c.mu.Lock(); c.t = c.t.Add(d); c.mu.Unlock() }

type rlEnv struct {
	h       http.Handler
	mr      *miniredis.Miniredis
	clock   *testClock
	metrics *obs.Metrics
	logs    *bytes.Buffer
}

func rlHandler(t *testing.T, trusted []netip.Prefix, routes ...catalog.Route) rlEnv {
	t.Helper()
	url, _ := upstream(t)
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr(), MaxRetries: -1})
	t.Cleanup(func() { _ = rdb.Close() })
	reg := auth.NewRegistry()
	reg.Register("key", keyUser{})
	for i := range routes {
		routes[i].UpstreamURL = url
	}
	clock := &testClock{t: time.Date(2026, 10, 18, 12, 0, 0, 0, time.UTC)}
	m := obs.NewMetrics(nil)
	h, logs := newHandlerOpts(t, Options{
		Auth: reg, RateLimiter: ratelimit.New(rdb), Now: clock.now, Metrics: m, TrustedProxies: trusted,
	}, routes...)
	return rlEnv{h, mr, clock, m, logs}
}

func fromIP(ip string) func(*http.Request) {
	return func(r *http.Request) { r.RemoteAddr = ip + ":1234" }
}

func withKey(k string) func(*http.Request) { return func(r *http.Request) { r.Header.Set("X-Key", k) } }

func TestCA_12_4_ConsumerLimitAcrossRoutes(t *testing.T) {
	e := rlHandler(t, nil,
		catalog.Route{ID: "a", ServiceName: "s", PathPattern: "/a", AuthType: "key"},
		catalog.Route{ID: "b", ServiceName: "s", PathPattern: "/b", AuthType: "key", RateLimitRPM: 100})
	for i, p := range []string{"/a", "/b", "/a"} {
		if w := do(e.h, "GET", p, withKey("k1")); w.Code != http.StatusTeapot {
			t.Fatalf("request %d: %d", i+1, w.Code)
		}
	}
	w := do(e.h, "GET", "/b", withKey("k1"))
	if w.Code != http.StatusTooManyRequests || strings.TrimSpace(w.Body.String()) != "rate limit exceeded" {
		t.Fatalf("4th request of a 3 rpm key: %d %q", w.Code, w.Body.String())
	}
	if w := do(e.h, "GET", "/a", withKey("k2")); w.Code != http.StatusTeapot {
		t.Fatalf("another key: %d", w.Code)
	}
}

func TestCA_12_4_RouteLimitAloneAlsoDenies(t *testing.T) {
	e := rlHandler(t, nil, catalog.Route{ID: "a", PathPattern: "/a", AuthType: "key", RateLimitRPM: 1})
	do(e.h, "GET", "/a", withKey("k1"))
	if w := do(e.h, "GET", "/a", withKey("k1")); w.Code != http.StatusTooManyRequests {
		t.Fatalf("route limit 1: %d", w.Code)
	}
}

func TestCA_12_5_NoLimitsNoHeaders(t *testing.T) {
	e := rlHandler(t, nil, catalog.Route{ID: "a", PathPattern: "/a"})
	w := do(e.h, "GET", "/a")
	if w.Header().Get("X-RateLimit-Limit") != "" || len(e.mr.Keys()) != 0 {
		t.Fatalf("headers %v, keys %v", w.Header(), e.mr.Keys())
	}
}

func TestCA_12_6_And_12_2_HeadersOnSuccessAnd429(t *testing.T) {
	e := rlHandler(t, nil, catalog.Route{ID: "a", PathPattern: "/a", RateLimitRPM: 2})
	w := do(e.h, "GET", "/a")
	assertHeaders(t, w, "2", "1", "60", "")
	e.clock.advance(10 * time.Second)
	do(e.h, "GET", "/a")
	e.clock.advance(500 * time.Millisecond)
	w = do(e.h, "GET", "/a")
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("3rd request: %d", w.Code)
	}
	assertHeaders(t, w, "2", "0", "50", "50") // 49.5 s until the first one leaves, rounded up
	if w.Header().Get("X-Request-ID") == "" {
		t.Error("429 without request id")
	}
}

func assertHeaders(t *testing.T, w interface{ Header() http.Header }, limit, remaining, reset, retry string) {
	t.Helper()
	h := w.Header()
	got := []string{h.Get("X-RateLimit-Limit"), h.Get("X-RateLimit-Remaining"), h.Get("X-RateLimit-Reset"), h.Get("Retry-After")}
	if want := []string{limit, remaining, reset, retry}; strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("limit,remaining,reset,retry-after = %v, want %v", got, want)
	}
}

func TestCA_12_7_ClientIPOnlyFromTrustedProxy(t *testing.T) {
	trusted := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}
	e := rlHandler(t, trusted, catalog.Route{ID: "a", PathPattern: "/a", RateLimitRPM: 1})
	xff := func(ip string) func(*http.Request) {
		return func(r *http.Request) { r.Header.Set("X-Forwarded-For", ip) }
	}
	do(e.h, "GET", "/a", fromIP("10.0.0.5"), xff("198.51.100.1"))
	if w := do(e.h, "GET", "/a", fromIP("10.0.0.6"), xff("198.51.100.2")); w.Code != http.StatusTeapot {
		t.Fatalf("other client behind the proxy limited: %d", w.Code)
	}
	if w := do(e.h, "GET", "/a", fromIP("10.0.0.7"), xff("198.51.100.1")); w.Code != http.StatusTooManyRequests {
		t.Fatalf("same client behind another proxy hop: %d", w.Code)
	}
	// An untrusted peer cannot pick its identity through the header.
	do(e.h, "GET", "/a", fromIP("203.0.113.1"), xff("198.51.100.9"))
	if w := do(e.h, "GET", "/a", fromIP("203.0.113.1"), xff("198.51.100.10")); w.Code != http.StatusTooManyRequests {
		t.Fatalf("spoofed X-Forwarded-For escaped the limit: %d", w.Code)
	}
	if !e.mr.Exists("rl:r:a:203.0.113.1") || !e.mr.Exists("rl:r:a:198.51.100.1") {
		t.Fatalf("keys %v", e.mr.Keys())
	}
}

func TestCA_12_8_StoreDownFailsOpen(t *testing.T) {
	e := rlHandler(t, nil, catalog.Route{ID: "a", PathPattern: "/a", RateLimitRPM: 1})
	e.mr.Close()
	if w := do(e.h, "GET", "/a"); w.Code != http.StatusTeapot || w.Header().Get("X-RateLimit-Limit") != "" {
		t.Fatalf("with Redis down: %d %v", w.Code, w.Header())
	}
	if out := scrape(t, e.metrics); !strings.Contains(out, "gateway_ratelimit_store_errors_total 1") {
		t.Fatal("store error not counted")
	}
	if !strings.Contains(e.logs.String(), "rate limit store unavailable") {
		t.Fatal("store error not logged")
	}
}

func TestCA_12_2_RetryAfterRoundsUp(t *testing.T) {
	// T-82 (H-40, m2): 49.2 s to wait is Retry-After 50, never 49 (the client would retry too soon).
	e := rlHandler(t, nil, catalog.Route{ID: "a", PathPattern: "/a", RateLimitRPM: 2})
	do(e.h, "GET", "/a")
	e.clock.advance(10 * time.Second)
	do(e.h, "GET", "/a")
	e.clock.advance(800 * time.Millisecond)
	if w := do(e.h, "GET", "/a"); w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") != "50" {
		t.Fatalf("%d, Retry-After %q, want 429 and 50", w.Code, w.Header().Get("Retry-After"))
	}
}

func TestCA_12_4_AuthenticatedUserIsTheClient(t *testing.T) {
	// T-82 (H-40, m3): two users behind one IP have their own route limit.
	e := rlHandler(t, nil, catalog.Route{ID: "a", PathPattern: "/a", AuthType: "key", RateLimitRPM: 1})
	for _, k := range []string{"k1", "k2"} {
		if w := do(e.h, "GET", "/a", withKey(k), fromIP("10.0.0.1")); w.Code != http.StatusTeapot {
			t.Fatalf("first request of %s from the shared IP: %d", k, w.Code)
		}
	}
}
