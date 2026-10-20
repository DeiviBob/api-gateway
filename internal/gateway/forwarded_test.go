package gateway

import (
	"net/http"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"github.com/deivi/api-gateway/internal/catalog"
	"github.com/deivi/api-gateway/internal/ratelimit"
)

// Headers about the client's address and the public URL (CA-04.5, CA-04.8, C-13). The gateway is the only
// one that says them to the upstream; a trusted proxy's chain and port, scheme and the like are kept.
var (
	// gatewayOwned are the ones the client never picks: the gateway sets or drops them (X-Forwarded-Host and
	// -Proto have their own rules, CA-04.5 and CA-04.6).
	gatewayOwned = []string{"X-Forwarded-For", "X-Real-IP", "X-Forwarded-Prefix"}
	// proxyOwned come from a trusted proxy in their canonical spelling and from no one else.
	proxyOwned = []string{"X-Forwarded-Port", "X-Forwarded-Ssl", "X-Forwarded-Scheme", "X-Forwarded-Server", "True-Client-IP"}
)

// spellings gives name as a client may write it: the canonical one first, then the ones with "_", which
// WSGI, PHP and Rack read as the same variable (B-48). A lowercase spelling with "-" is the canonical one
// once the server reads it, so it is not a case of its own.
func spellings(name string) []string {
	under := strings.ReplaceAll(name, "-", "_")
	return []string{http.CanonicalHeaderKey(name), under, strings.ToLower(under), http.CanonicalHeaderKey(under)}
}

// arrived returns, of what the upstream received, the keys that are a spelling of name.
func arrived(h http.Header, name string) map[string][]string {
	out := map[string][]string{}
	for k, v := range h {
		if equalFoldDash(k, name) {
			out[k] = v
		}
	}
	return out
}

func forwardedRoute(url string) catalog.Route {
	return catalog.Route{ID: "a", ServiceName: "orders", PublicPrefix: "/api/v1/orders", PathPattern: "/api/v1/orders/orders", UpstreamURL: url, StripPrefix: true}
}

// only checks that of the spellings of name the upstream got exactly the canonical one, with want.
func only(t *testing.T, who string, h http.Header, name string, want ...string) {
	t.Helper()
	got := arrived(h, name)
	canonical := http.CanonicalHeaderKey(name)
	if len(want) == 0 {
		if len(got) != 0 {
			t.Errorf("%s: %s reached the upstream: %q", who, name, got)
		}
		return
	}
	if len(got) != 1 || len(got[canonical]) != len(want) {
		t.Errorf("%s: %s = %q; want only %q", who, name, got, want)
		return
	}
	for i, v := range want {
		if got[canonical][i] != v {
			t.Errorf("%s: %s = %q; want %q", who, name, got[canonical], want)
		}
	}
}

// C-13 (H-129, H-130): from a peer that is not in TRUSTED_PROXIES, nothing the client says about its
// address or the public URL reaches the upstream, in any spelling; the gateway says its own.
func TestCA_04_8_UntrustedPeerCannotSpeakForwardedHeaders(t *testing.T) {
	url, got := upstream(t)
	trusted := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}
	for _, tr := range [][]netip.Prefix{nil, trusted} {
		*got = seen{}
		h, _ := newHandler(t, tr, forwardedRoute(url))
		do(h, "GET", "/api/v1/orders/orders/42", func(r *http.Request) {
			r.RemoteAddr = "203.0.113.9:5555"
			for _, name := range append(append([]string{}, gatewayOwned...), proxyOwned...) {
				for _, k := range spellings(name) {
					r.Header[k] = []string{"6.6.6.6"}
				}
			}
		})
		who := "untrusted peer"
		only(t, who, got.Header, "X-Forwarded-For", "203.0.113.9")
		only(t, who, got.Header, "X-Real-IP", "203.0.113.9")
		only(t, who, got.Header, "X-Forwarded-Prefix", "/api/v1/orders")
		for _, name := range proxyOwned {
			only(t, who, got.Header, name)
		}
	}
}

// C-13: from a proxy in TRUSTED_PROXIES the chain stays with the peer added, and its port, scheme and the
// like pass in their canonical spelling; the gateway still says X-Real-IP and X-Forwarded-Prefix.
func TestCA_04_8_TrustedProxyKeepsItsChainAndItsHeaders(t *testing.T) {
	url, got := upstream(t)
	trusted := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}
	h, _ := newHandler(t, trusted, forwardedRoute(url))
	do(h, "GET", "/api/v1/orders/orders/42", func(r *http.Request) {
		r.RemoteAddr = "10.0.0.5:5555"
		r.Header["X-Forwarded-For"] = []string{"198.51.100.1", "10.0.0.9"}
		r.Header["X-Real-Ip"] = []string{"6.6.6.6"}
		r.Header["X-Forwarded-Prefix"] = []string{"//evil.example"}
		r.Header["X-Forwarded-Port"] = []string{"443"}
		r.Header["X-Forwarded-Ssl"] = []string{"on"}
		r.Header["X-Forwarded-Scheme"] = []string{"https"}
		r.Header["X-Forwarded-Server"] = []string{"edge-1"}
		r.Header["True-Client-Ip"] = []string{"198.51.100.1"}
		for _, name := range append(append([]string{}, gatewayOwned...), proxyOwned...) { // the "_" spellings never go through
			for _, k := range spellings(name)[1:] {
				r.Header[k] = []string{"6.6.6.6"}
			}
		}
	})
	who := "trusted proxy"
	only(t, who, got.Header, "X-Forwarded-For", "198.51.100.1, 10.0.0.9, 10.0.0.5")
	only(t, who, got.Header, "X-Real-IP", "198.51.100.1")
	only(t, who, got.Header, "X-Forwarded-Prefix", "/api/v1/orders")
	only(t, who, got.Header, "X-Forwarded-Port", "443")
	only(t, who, got.Header, "X-Forwarded-Ssl", "on")
	only(t, who, got.Header, "X-Forwarded-Scheme", "https")
	only(t, who, got.Header, "X-Forwarded-Server", "edge-1")
	only(t, who, got.Header, "True-Client-IP", "198.51.100.1")
}

// C-13: X-Forwarded-Prefix is the public prefix that strip_prefix took off, and nothing else.
func TestCA_04_5_ForwardedPrefixIsWhatStripPrefixRemoved(t *testing.T) {
	url, got := upstream(t)
	for _, c := range []struct {
		name   string
		route  func(*catalog.Route)
		target string
		want   []string
	}{
		{"strip_prefix", nil, "/api/v1/orders/orders/42", []string{"/api/v1/orders"}},
		{"the prefix itself", func(r *catalog.Route) { r.PathPattern = "/api/v1/orders" }, "/api/v1/orders", []string{"/api/v1/orders"}},
		{"strip_prefix false", func(r *catalog.Route) { r.StripPrefix = false }, "/api/v1/orders/orders/42", nil},
		{"no public prefix", func(r *catalog.Route) { r.PublicPrefix = ""; r.PathPattern = "/x" }, "/x", nil},
		{"path outside the prefix", func(r *catalog.Route) { r.PublicPrefix = "/other"; r.PathPattern = "/api/v1/orders" }, "/api/v1/orders", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			*got = seen{}
			route := forwardedRoute(url)
			if c.route != nil {
				c.route(&route)
			}
			h, _ := newHandler(t, nil, route)
			do(h, "GET", c.target, func(r *http.Request) { r.Header["X-Forwarded-Prefix"] = []string{"//evil.example"} })
			only(t, c.name, got.Header, "X-Forwarded-Prefix", c.want...)
		})
	}
}

// C-13, CA-12.7: X-Real-IP is the client the rate limit counts, with or without a trusted proxy.
func TestCA_04_5_RealIPIsTheRateLimitClient(t *testing.T) {
	url, got := upstream(t)
	trusted := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr(), MaxRetries: -1})
	t.Cleanup(func() { _ = rdb.Close() })
	route := forwardedRoute(url)
	route.RateLimitRPM = 5
	clock := &testClock{t: time.Date(2026, 10, 18, 12, 0, 0, 0, time.UTC)}
	h, _ := newHandlerOpts(t, Options{RateLimiter: ratelimit.New(rdb), Now: clock.now, TrustedProxies: trusted}, route)
	for _, c := range []struct{ peer, xff, wantIP string }{
		{"10.0.0.5", "198.51.100.1", "198.51.100.1"},   // behind a trusted proxy: the client of the chain
		{"203.0.113.1", "198.51.100.9", "203.0.113.1"}, // an untrusted peer is who it is
	} {
		*got = seen{}
		do(h, "GET", "/api/v1/orders/orders/42", fromIP(c.peer), func(r *http.Request) { r.Header.Set("X-Forwarded-For", c.xff) })
		only(t, c.peer, got.Header, "X-Real-IP", c.wantIP)
		if !mr.Exists("rl:r:a:" + c.wantIP) {
			t.Errorf("%s: no rate limit key for %s; keys %v", c.peer, c.wantIP, mr.Keys())
		}
	}
}
