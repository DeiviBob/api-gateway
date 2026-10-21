package gateway

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/deivi/api-gateway/internal/auth"
	"github.com/deivi/api-gateway/internal/catalog"
	"github.com/deivi/api-gateway/internal/config"
	"github.com/deivi/api-gateway/internal/obs"
	"github.com/deivi/api-gateway/internal/routing"
)

type fixedTables struct{ t *routing.Table }

func (f fixedTables) Current() *routing.Table { return f.t }

// seen is what the fake upstream received.
type seen struct {
	URI    string
	Header http.Header
}

func upstream(t *testing.T) (string, *seen) {
	t.Helper()
	got := &seen{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got.URI, got.Header = r.RequestURI, r.Header.Clone()
		w.Header().Set("X-Upstream", "yes")
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Connection", "X-Secret-Hop")
		w.Header().Set("X-Secret-Hop", "1")
		w.Header().Set("Keep-Alive", "timeout=5")
		w.WriteHeader(http.StatusTeapot)
		_, _ = io.WriteString(w, "body from upstream")
	}))
	t.Cleanup(srv.Close)
	return srv.URL, got
}

func newHandler(t *testing.T, trusted []netip.Prefix, routes ...catalog.Route) (http.Handler, *bytes.Buffer) {
	t.Helper()
	return newHandlerOpts(t, Options{TrustedProxies: trusted}, routes...)
}

// newHandlerOpts fills what a test leaves out: a 10 MB body limit, a registry with only "none" and
// auth_type none on routes without one.
func newHandlerOpts(t *testing.T, opts Options, routes ...catalog.Route) (http.Handler, *bytes.Buffer) {
	t.Helper()
	for i := range routes {
		routes[i].ServiceActive = true
		routes[i].AuthType = cmp.Or(routes[i].AuthType, catalog.AuthNone)
	}
	if opts.MaxBodyBytes == 0 {
		opts.MaxBodyBytes = 10 << 20
	}
	if opts.Auth == nil {
		opts.Auth = auth.NewRegistry()
	}
	var logs bytes.Buffer
	return NewHandler(fixedTables{routing.NewTable(1, routes)}, opts, slog.New(slog.NewJSONHandler(&logs, nil))), &logs
}

func do(h http.Handler, method, target string, mutate ...func(*http.Request)) *httptest.ResponseRecorder {
	r := httptest.NewRequestWithContext(context.Background(), method, target, nil)
	r.RemoteAddr = "203.0.113.9:5555"
	for _, m := range mutate {
		m(r)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func ordersRoute(url string, strip bool) catalog.Route {
	return catalog.Route{
		ID: "r1", ServiceName: "orders", PublicPrefix: "/api/v1/orders",
		PathPattern: "/api/v1/orders/orders", UpstreamURL: url, StripPrefix: strip,
	}
}

func TestCA_04_1_StripPrefixKeepsQuery(t *testing.T) {
	url, got := upstream(t)
	h, _ := newHandler(t, nil, ordersRoute(url, true))
	do(h, "GET", "/api/v1/orders/orders/42?x=1")
	if got.URI != "/orders/42?x=1" {
		t.Fatalf("upstream got %q", got.URI)
	}
}

func TestCA_04_2_EmptyPathBecomesSlash(t *testing.T) {
	url, got := upstream(t)
	r := ordersRoute(url, true)
	r.PathPattern = "/api/v1/orders"
	h, _ := newHandler(t, nil, r)
	do(h, "GET", "/api/v1/orders")
	if got.URI != "/" {
		t.Fatalf("upstream got %q", got.URI)
	}
}

func TestCA_04_3_NoStripSendsFullPath(t *testing.T) {
	url, got := upstream(t)
	h, _ := newHandler(t, nil, ordersRoute(url, false))
	do(h, "GET", "/api/v1/orders/orders/42")
	if got.URI != "/api/v1/orders/orders/42" {
		t.Fatalf("upstream got %q", got.URI)
	}
}

func TestCA_04_4_NoPrefixOrOtherPathUnchanged(t *testing.T) {
	url, got := upstream(t)
	noPrefix := catalog.Route{ID: "a", PathPattern: "/x", UpstreamURL: url, StripPrefix: true}
	other := catalog.Route{ID: "b", PublicPrefix: "/api/v1/orders", PathPattern: "/api/v1/ordersbis", UpstreamURL: url, StripPrefix: true}
	h, _ := newHandler(t, nil, noPrefix, other)
	for _, p := range []string{"/x/1", "/api/v1/ordersbis/2"} {
		*got = seen{}
		do(h, "GET", p)
		if got.URI != p {
			t.Errorf("%s: upstream got %q", p, got.URI)
		}
	}
}

func TestCA_01_7_UpstreamGetsNormalizedPath(t *testing.T) {
	url, got := upstream(t)
	h, _ := newHandler(t, nil, catalog.Route{ID: "a", PathPattern: "/api/v1/admin", UpstreamURL: url})
	do(h, "GET", "/api/v1/public/../admin//x")
	if got.URI != "/api/v1/admin/x" {
		t.Fatalf("upstream got %q", got.URI)
	}
}

func TestCA_04_5_ForwardedHeadersAndNoHopByHop(t *testing.T) {
	url, got := upstream(t)
	h, _ := newHandler(t, nil, catalog.Route{ID: "a", PathPattern: "/", UpstreamURL: url})
	w := do(h, "GET", "http://public.example.com/x", func(r *http.Request) {
		r.Header.Add("X-Forwarded-For", "198.51.100.1")
		r.Header.Add("X-Forwarded-For", "198.51.100.2, 198.51.100.3")
		r.Header.Set("Connection", "X-Client-Hop")
		r.Header.Set("X-Client-Hop", "1")
		r.Header.Set("Keep-Alive", "timeout=5")
		r.Header.Set("Forwarded", "for=1.2.3.4")
		r.Header.Set("X-Forwarded-Host", "evil.example") // H-139: replaced by the Host received
	})
	h1 := got.Header
	// C-13: a peer that is not in TRUSTED_PROXIES does not hand its chain over (the trusted case is in
	// TestCA_04_8_TrustedProxyKeepsItsChainAndItsHeaders).
	if xff := h1.Values("X-Forwarded-For"); len(xff) != 1 || xff[0] != "203.0.113.9" {
		t.Errorf("X-Forwarded-For = %q", xff)
	}
	if f := h1.Get("Forwarded"); f != "" {
		t.Errorf("incoming Forwarded reached the upstream: %q", f)
	}
	if xfh := h1.Values("X-Forwarded-Host"); len(xfh) != 1 || xfh[0] != "public.example.com" || h1.Get("X-Forwarded-Proto") != "http" {
		t.Errorf("X-Forwarded-Host/Proto = %q/%q", xfh, h1.Get("X-Forwarded-Proto"))
	}
	for _, k := range []string{"X-Client-Hop", "Keep-Alive"} {
		if h1.Get(k) != "" {
			t.Errorf("upstream received hop-by-hop %s", k)
		}
	}
	for _, k := range []string{"X-Secret-Hop", "Keep-Alive", "Connection"} {
		if w.Header().Get(k) != "" {
			t.Errorf("client received hop-by-hop %s", k)
		}
	}
}

// B-17: an h2c upgrade would open an HTTP/2 tunnel past routing; only websocket (HU-05) goes through.
func TestCA_04_5_OnlyWebSocketUpgradeReachesUpstream(t *testing.T) {
	url, got := upstream(t)
	h, _ := newHandler(t, nil, catalog.Route{ID: "a", PathPattern: "/", UpstreamURL: url})
	for upgrade, want := range map[string]string{"h2c": "", "foo": "", "WebSocket": "WebSocket"} {
		*got = seen{}
		w := do(h, "GET", "/x", func(r *http.Request) {
			r.Header.Set("Connection", "Upgrade, HTTP2-Settings")
			r.Header.Set("Upgrade", upgrade)
			r.Header.Set("HTTP2-Settings", "AAMAAABkAAQCAAAAAAIAAAAA")
		})
		if w.Code != http.StatusTeapot {
			t.Errorf("%s: status = %d, want the upstream's 418", upgrade, w.Code)
		}
		if u := got.Header.Get("Upgrade"); u != want {
			t.Errorf("%s: upstream Upgrade = %q, want %q", upgrade, u, want)
		}
		if want == "" && (got.Header.Get("Connection") != "" || got.Header.Get("HTTP2-Settings") != "") {
			t.Errorf("%s: upstream received Connection %q, HTTP2-Settings %q", upgrade, got.Header.Get("Connection"), got.Header.Get("HTTP2-Settings"))
		}
	}
}

// B-48 (H-128): WSGI, PHP and Rack read X_Forwarded_Proto as the same HTTP_X_FORWARDED_PROTO as
// X-Forwarded-Proto, and the "_" spelling often wins: a client's spellings of the forwarding headers never
// reach the upstream, from a trusted proxy either (S-06, CA-04.5, CA-04.6; like B-25 for the identity).
func TestS_06_UnderscoreSpellingsOfForwardingHeadersAreDropped(t *testing.T) {
	url, got := upstream(t)
	trusted := []netip.Prefix{netip.MustParsePrefix("203.0.113.0/24")}
	for _, tr := range [][]netip.Prefix{nil, trusted} {
		*got = seen{}
		h, _ := newHandler(t, tr, catalog.Route{ID: "a", PathPattern: "/", UpstreamURL: url})
		do(h, "GET", "http://public.example.com/x", func(r *http.Request) {
			for _, k := range []string{"X_forwarded_proto", "X_FORWARDED_FOR", "x_forwarded_host", "X-Forwarded_Proto"} {
				r.Header[k] = []string{"https"}
			}
		})
		for k := range got.Header {
			canonical := k == "X-Forwarded-For" || k == "X-Forwarded-Host" || k == "X-Forwarded-Proto"
			for _, name := range []string{"X-Forwarded-For", "X-Forwarded-Host", "X-Forwarded-Proto", "Forwarded"} {
				if equalFoldDash(k, name) && !canonical {
					t.Errorf("trusted=%v: the client's %s reached the upstream: %q", tr != nil, k, got.Header[k])
				}
			}
		}
		if got.Header.Get("X-Forwarded-Proto") != "http" || got.Header.Get("X-Forwarded-For") != "203.0.113.9" ||
			got.Header.Get("X-Forwarded-Host") != "public.example.com" {
			t.Errorf("trusted=%v: forwarded %q", tr != nil, got.Header)
		}
	}
}

func TestCA_04_6_ForwardedProtoOnlyFromTrustedProxy(t *testing.T) {
	url, got := upstream(t)
	route := catalog.Route{ID: "a", PathPattern: "/", UpstreamURL: url}
	trusted := []netip.Prefix{netip.MustParsePrefix("203.0.113.0/24")}
	cases := []struct {
		trusted []netip.Prefix
		peer    string
		in      string
		want    string
	}{
		{trusted, "203.0.113.9:5555", "https", "https"},
		{trusted, "203.0.113.9:5555", "http", "http"},
		{trusted, "203.0.113.9:5555", "gopher", "http"},
		{trusted, "[::ffff:203.0.113.9]:5555", "https", "https"}, // IPv4-mapped peer of a dual-stack listener
		{trusted, "198.51.100.1:5555", "https", "http"},
		{nil, "203.0.113.9:5555", "https", "http"},
	}
	for _, c := range cases {
		*got = seen{}
		h, _ := newHandler(t, c.trusted, route)
		do(h, "GET", "/x", func(r *http.Request) {
			r.RemoteAddr = c.peer
			r.Header.Set("X-Forwarded-Proto", c.in)
		})
		if p := got.Header.Get("X-Forwarded-Proto"); p != c.want {
			t.Errorf("trusted=%v peer=%s in=%s: proto %q, want %q", c.trusted != nil, c.peer, c.in, p, c.want)
		}
	}
}

func TestCA_04_7_ResponseKeptExceptCORS(t *testing.T) {
	url, _ := upstream(t)
	h, _ := newHandler(t, nil, catalog.Route{ID: "a", PathPattern: "/", UpstreamURL: url})
	w := do(h, "GET", "/x")
	if w.Code != http.StatusTeapot || w.Body.String() != "body from upstream" || w.Header().Get("X-Upstream") != "yes" {
		t.Errorf("response changed: %d %q %v", w.Code, w.Body.String(), w.Header())
	}
	if w.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Error("Access-Control-* from upstream reached the client")
	}
}

func TestCA_28_4_RequestIDReachesUpstreamAndErrors(t *testing.T) {
	url, got := upstream(t)
	h, _ := newHandler(t, nil, catalog.Route{ID: "a", PathPattern: "/ok", UpstreamURL: url})
	w := do(h, "GET", "/ok", func(r *http.Request) { r.Header.Set("X-Request-ID", "abc-123") })
	if got.Header.Get("X-Request-ID") != "abc-123" || w.Header().Get("X-Request-ID") != "abc-123" {
		t.Errorf("request id: upstream %q, client %q", got.Header.Get("X-Request-ID"), w.Header().Get("X-Request-ID"))
	}
	w = do(h, "GET", "/missing")
	if w.Code != http.StatusNotFound || len(w.Header().Get("X-Request-ID")) < 16 {
		t.Errorf("404 without request id: %d %v", w.Code, w.Header())
	}
}

func TestRouteMatchErrors(t *testing.T) {
	url, got := upstream(t)
	h, _ := newHandler(t, nil, catalog.Route{ID: "a", PathPattern: "/api/v1/users", UpstreamURL: url, AllowedMethods: []string{"GET"}})
	cases := []struct {
		method, path, body string
		code               int
	}{
		{"GET", "/api/v1/users%2Fadmin", "invalid path\n", 400},       // CA-01.8
		{"GET", "/api/v1/users%2F..%2Fadmin{", "invalid path\n", 400}, // CA-01.8: a raw `{` must not hide %2F (H-25)
		{"GET", "/api/v1/users/%2e%2e/x\"", "invalid path\n", 400},
		{"GET", "/api/v1/users/x/..;/admin", "invalid path\n", 400}, // CA-01.8 (C-03)
		{"GET", "/api/v1/users;x", "invalid path\n", 400},
		{"GET", "/api/v1/users/x%5c..", "invalid path\n", 400},
		{"GET", "/api/v1/users/x%00", "invalid path\n", 400},
		{"GET", "/api/v1/usersettings", "route not found\n", 404}, // CA-01.2
		{"POST", "/api/v1/users", "route not found\n", 404},       // CA-01.3
	}
	for _, c := range cases {
		got.URI = ""
		w := do(h, c.method, c.path)
		if w.Code != c.code || w.Body.String() != c.body || got.URI != "" {
			t.Errorf("%s %s: %d %q (upstream %q)", c.method, c.path, w.Code, w.Body.String(), got.URI)
		}
	}
}

func TestCA_07_4_LongPathIs414(t *testing.T) {
	url, got := upstream(t)
	h, _ := newHandler(t, nil, catalog.Route{ID: "a", PathPattern: "/", UpstreamURL: url})
	fill := func(n int) string { return "/" + strings.Repeat("a", n-1) }
	cases := []struct {
		path string
		code int
	}{
		{fill(config.MaxPathBytes), http.StatusTeapot},
		{fill(config.MaxPathBytes) + "?q=" + strings.Repeat("b", 100), http.StatusTeapot}, // the query does not count
		{fill(config.MaxPathBytes + 1), http.StatusRequestURITooLong},
		{"/" + strings.Repeat("%61", config.MaxPathBytes/3+1), http.StatusRequestURITooLong}, // measured as sent, before decoding
	}
	for _, c := range cases {
		got.URI = ""
		w := do(h, "GET", c.path)
		if w.Code != c.code {
			t.Errorf("path of %d bytes: %d %q", len(c.path), w.Code, w.Body.String())
		}
		if c.code == http.StatusRequestURITooLong && (w.Body.String() != "uri too long\n" || got.URI != "") {
			t.Errorf("414: body %q, upstream %q", w.Body.String(), got.URI)
		}
	}
}

func TestCA_07_6_MethodOverrideIs400(t *testing.T) {
	url, got := upstream(t)
	m := obs.NewMetrics(nil)
	h, _ := newHandlerOpts(t, Options{Metrics: m}, catalog.Route{ID: "a", PathPattern: "/", UpstreamURL: url})
	header := func(k, v string) func(*http.Request) {
		return func(r *http.Request) { r.Header[k] = []string{v} } // as sent: no canonical form
	}
	cases := []struct {
		name, method, target string
		mutate               func(*http.Request)
		code                 int
	}{
		{"X-HTTP-Method-Override", "POST", "/x", header("X-Http-Method-Override", "DELETE"), http.StatusBadRequest},
		{"X-HTTP-Method", "POST", "/x", header("X-Http-Method", "DELETE"), http.StatusBadRequest},
		{"X-Method-Override", "POST", "/x", header("X-Method-Override", "PUT"), http.StatusBadRequest},
		{"on a GET", "GET", "/x", header("X-Http-Method-Override", "DELETE"), http.StatusBadRequest},
		{"with any value", "POST", "/x", header("X-Http-Method-Override", "POST"), http.StatusBadRequest},
		{"empty value", "POST", "/x", header("X-Http-Method-Override", ""), http.StatusBadRequest},
		{"lowercase name", "POST", "/x", header("x-http-method-override", "DELETE"), http.StatusBadRequest},
		{"underscores", "POST", "/x", header("X_HTTP_Method_Override", "DELETE"), http.StatusBadRequest},
		{"before the path is normalized", "POST", "/a%2Fb", header("X-Http-Method-Override", "DELETE"), http.StatusBadRequest},
		{"_method in the query of a POST", "POST", "/x?_method=DELETE", nil, http.StatusBadRequest},
		{"_method among others", "POST", "/x?a=1&_method=DELETE&b=2", nil, http.StatusBadRequest},
		{"_method without value", "POST", "/x?_method", nil, http.StatusBadRequest},
		{"_method with an escaped name", "POST", "/x?%5Fmethod=DELETE", nil, http.StatusBadRequest},
		{"_method in a lowercase post", "post", "/x?_method=DELETE", nil, http.StatusBadRequest}, // B-36: routes take it as POST
		{"_method in a mixed-case post", "Post", "/x?_method=DELETE", nil, http.StatusBadRequest},
		// Not an override: the same names on a GET query, other parameters, other headers.
		{"_method in the query of a GET", "GET", "/x?_method=DELETE", nil, http.StatusTeapot},
		{"_method in the query of a PUT", "PUT", "/x?_method=DELETE", nil, http.StatusTeapot},
		{"another parameter", "POST", "/x?x_method=1&_methods=1&method=1", nil, http.StatusTeapot},
		{"_method in the value", "POST", "/x?a=_method", nil, http.StatusTeapot},
		{"_METHOD is another name", "POST", "/x?_METHOD=DELETE", nil, http.StatusTeapot},
		{"another header", "POST", "/x", header("X-Http-Method-Overrides", "DELETE"), http.StatusTeapot},
	}
	for _, c := range cases {
		got.URI = ""
		var mutate []func(*http.Request)
		if c.mutate != nil {
			mutate = append(mutate, c.mutate)
		}
		w := do(h, c.method, c.target, mutate...)
		if w.Code != c.code {
			t.Errorf("%s: %d %q, want %d", c.name, w.Code, w.Body.String(), c.code)
		}
		if c.code == http.StatusBadRequest && (w.Body.String() != "method override not allowed\n" || got.URI != "") {
			t.Errorf("%s: body %q, upstream %q", c.name, w.Body.String(), got.URI)
		}
	}
	if want := `gateway_requests_total{method="POST",service="unknown",status="400"}`; !strings.Contains(scrape(t, m), want) {
		t.Errorf("missing %q", want)
	}
}

func TestCA_07_7_UrlOverrideIs400(t *testing.T) {
	url, got := upstream(t)
	m := obs.NewMetrics(nil)
	h, _ := newHandlerOpts(t, Options{Metrics: m}, catalog.Route{ID: "a", PathPattern: "/", UpstreamURL: url})
	header := func(k, v string) func(*http.Request) {
		return func(r *http.Request) { r.Header[k] = []string{v} } // as sent: no canonical form
	}
	cases := []struct {
		name, target string
		mutate       func(*http.Request)
		code         int
		body         string
	}{
		{"X-Original-URL", "/x", header("X-Original-Url", "/admin"), http.StatusBadRequest, "url override not allowed\n"},
		{"X-Rewrite-URL", "/x", header("X-Rewrite-Url", "/admin"), http.StatusBadRequest, "url override not allowed\n"},
		{"uppercase name", "/x", header("X-ORIGINAL-URL", "/admin"), http.StatusBadRequest, "url override not allowed\n"},
		{"lowercase name", "/x", header("x-rewrite-url", "/admin"), http.StatusBadRequest, "url override not allowed\n"},
		{"underscores", "/x", header("x_original_url", "/admin"), http.StatusBadRequest, "url override not allowed\n"},
		{"empty value", "/x", header("X-Rewrite-Url", ""), http.StatusBadRequest, "url override not allowed\n"},
		{"before the path is normalized", "/a%2Fb", header("X-Original-Url", "/admin"), http.StatusBadRequest, "url override not allowed\n"},
		{"with a method override too", "/x", func(r *http.Request) {
			r.Header["X-Original-Url"] = []string{"/admin"}
			r.Header["X-Http-Method-Override"] = []string{"DELETE"}
		}, http.StatusBadRequest, "url override not allowed\n"},
		// Not an override: other headers that name the original URL for logs or links.
		{"X-Original-URI", "/x", header("X-Original-Uri", "/admin"), http.StatusTeapot, ""},
		{"X-Forwarded-Prefix", "/x", header("X-Forwarded-Prefix", "/admin"), http.StatusTeapot, ""},
		{"a longer name", "/x", header("X-Original-Urls", "/admin"), http.StatusTeapot, ""},
	}
	for _, c := range cases {
		got.URI = ""
		w := do(h, "GET", c.target, c.mutate)
		if w.Code != c.code {
			t.Errorf("%s: %d %q, want %d", c.name, w.Code, w.Body.String(), c.code)
		}
		if c.code == http.StatusBadRequest && (w.Body.String() != c.body || got.URI != "") {
			t.Errorf("%s: body %q, upstream %q", c.name, w.Body.String(), got.URI)
		}
	}
	if want := `gateway_requests_total{method="GET",service="unknown",status="400"}`; !strings.Contains(scrape(t, m), want) {
		t.Errorf("missing %q", want)
	}
}

func TestCA_07_6_LongPathIs414BeforeTheOverrideCheck(t *testing.T) {
	url, _ := upstream(t)
	h, _ := newHandler(t, nil, catalog.Route{ID: "a", PathPattern: "/", UpstreamURL: url})
	w := do(h, "POST", "/"+strings.Repeat("a", config.MaxPathBytes), func(r *http.Request) { r.Header.Set("X-Http-Method-Override", "DELETE") })
	if w.Code != http.StatusRequestURITooLong {
		t.Errorf("%d %q", w.Code, w.Body.String())
	}
}

func TestUpstreamDownIs502(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	srv.Close()
	h, logs := newHandler(t, nil, catalog.Route{ID: "a", PathPattern: "/", UpstreamURL: srv.URL})
	w := do(h, "GET", "/x")
	if w.Code != http.StatusBadGateway || w.Body.String() != "upstream unavailable\n" {
		t.Errorf("got %d %q", w.Code, w.Body.String())
	}
	if !strings.Contains(logs.String(), `"status":502`) {
		t.Errorf("no request log with the status: %s", logs.String())
	}
}

func TestLoggingLineHasNoQuery(t *testing.T) {
	url, _ := upstream(t)
	h, logs := newHandler(t, nil, catalog.Route{ID: "a", PathPattern: "/", UpstreamURL: url})
	do(h, "GET", "/x?api_key=secret")
	var line map[string]any
	if err := json.Unmarshal(logs.Bytes(), &line); err != nil {
		t.Fatal(err)
	}
	if line["msg"] != "request" || line["path"] != "/x" || line["status"] != float64(418) || line["request_id"] == "" {
		t.Errorf("log line = %v", line)
	}
}

// B-51 (H-155): the dial and the TLS handshake end together at the attempt's limit, which can be past the
// pool's fallback (WebSocket, RN-26); without one, at the fallback. No real time: the deadline is read,
// and a limit already spent fails both dials before they start.
func TestRNF_10_ConnectLimitIsTheAttempts(t *testing.T) {
	const fallback = 45 * time.Second
	for _, c := range []struct {
		name string
		ctx  context.Context
		want time.Duration
	}{
		{"fallback", t.Context(), fallback},
		{"attempt's, past the fallback", withConnectLimit(t.Context(), 2*time.Minute, false), 2 * time.Minute},
		{"attempt's, under the fallback", withConnectLimit(t.Context(), 15*time.Second, false), 15 * time.Second},
	} {
		ctx, cancel := connectContext(c.ctx, fallback)
		dl, ok := ctx.Deadline()
		cancel()
		if left := time.Until(dl); !ok || left > c.want || left < c.want-time.Second {
			t.Errorf("%s: %v left; want %v", c.name, left, c.want)
		}
	}
	up := httptest.NewTLSServer(http.NotFoundHandler())
	defer up.Close()
	addr := strings.TrimPrefix(up.URL, "https://")
	tr := newTransport(fallback)
	spent := withConnectLimit(t.Context(), -time.Second, false)
	for name, dial := range map[string]func(context.Context, string, string) (net.Conn, error){"dial": tr.DialContext, "TLS dial": tr.DialTLSContext} {
		if conn, err := dial(spent, "tcp", addr); !errors.Is(err, context.DeadlineExceeded) {
			if conn != nil {
				_ = conn.Close()
			}
			t.Errorf("%s with a spent limit: %v; want context.DeadlineExceeded", name, err)
		}
	}
}

// B-52 (H-162): the limit attempt() leaves for the pool, seen from the pool's side, with no network: all
// of timeout_ms for WebSocket past the deadline (RN-26), timeout_ms for HTTP, and what is left of the
// deadline for HTTP when timeout_ms is longer. WebSocket asks for HTTP/1.1 and nothing else does.
func TestRNF_10_AttemptLeavesItsConnectLimit(t *testing.T) {
	ws := func(r *http.Request) {
		r.Header.Set("Upgrade", "websocket")
		r.Header.Set("Connection", "Upgrade")
	}
	for _, c := range []struct {
		name      string
		timeoutMS int
		deadline  time.Duration
		ws        bool
		min, max  time.Duration
	}{
		{"websocket past the deadline", 2500, time.Second, true, 2500 * time.Millisecond, 2500 * time.Millisecond},
		{"http under the deadline", 100, 5 * time.Second, false, 100 * time.Millisecond, 100 * time.Millisecond},
		{"http past the deadline", 5000, time.Second, false, 500 * time.Millisecond, time.Second},
	} {
		var got connectLimit
		up := roundTripFunc(func(r *http.Request) (*http.Response, error) {
			got, _ = r.Context().Value(connectLimitKey{}).(connectLimit)
			return nil, errors.New("captured")
		})
		r := wsRoute("http://up")
		r.TimeoutMS = c.timeoutMS
		h, _ := newHandlerOpts(t, Options{Upstream: up, RequestDeadline: c.deadline, Hijacked: NewHijacked()}, r)
		mutate := []func(*http.Request){}
		if c.ws {
			mutate = append(mutate, ws)
		}
		do(h, "GET", "/ws", mutate...)
		if got.d < c.min || got.d > c.max || got.onlyH1 != c.ws {
			t.Errorf("%s: limit %v, HTTP/1.1 only %v; want %v to %v, %v", c.name, got.d, got.onlyH1, c.min, c.max, c.ws)
		}
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// B-51: the pool's own TLS dial skips net/http's, which keeps a WebSocket handshake off HTTP/2: it does
// the same, or an upstream that speaks h2 would get the upgrade over h2 and fail it (CA-05.5).
func TestCA_05_5_WebSocketDialStaysOnHTTP1(t *testing.T) {
	up := httptest.NewUnstartedServer(http.NotFoundHandler())
	up.EnableHTTP2 = true
	up.StartTLS()
	defer up.Close()
	tr := newTransport(time.Minute)
	tr.TLSClientConfig = up.Client().Transport.(*http.Transport).TLSClientConfig.Clone()
	tr.TLSClientConfig.NextProtos = []string{"h2", "http/1.1"}
	for _, ws := range []bool{false, true} {
		conn, err := tr.DialTLSContext(withConnectLimit(t.Context(), time.Minute, ws), "tcp", strings.TrimPrefix(up.URL, "https://"))
		if err != nil {
			t.Fatal(err)
		}
		proto := conn.(*tls.Conn).ConnectionState().NegotiatedProtocol
		_ = conn.Close()
		if (proto == "h2") == ws {
			t.Errorf("websocket %v: negotiated %q", ws, proto)
		}
	}
}

func TestRNF_10_UpstreamPool(t *testing.T) {
	tr := newTransport(7 * time.Second)
	if tr.TLSHandshakeTimeout != 7*time.Second { // B-49: capped at the request deadline, past any timeout_ms
		t.Errorf("TLSHandshakeTimeout = %v; want the request deadline", tr.TLSHandshakeTimeout)
	}
	if tr.MaxIdleConns != config.UpstreamMaxIdleConns || tr.MaxIdleConnsPerHost != config.UpstreamMaxIdleConnsPerHost ||
		tr.IdleConnTimeout != config.UpstreamIdleConnTimeout {
		t.Errorf("pool = %d/%d/%v", tr.MaxIdleConns, tr.MaxIdleConnsPerHost, tr.IdleConnTimeout)
	}
	if tr, ok := newRoundTripper(Options{}).inner.(*http.Transport); !ok || tr.MaxIdleConnsPerHost != config.UpstreamMaxIdleConnsPerHost {
		t.Error("the proxy does not use the RNF-10 pool")
	}
	if config.UpstreamMaxIdleConns != 200 || config.UpstreamMaxIdleConnsPerHost != 20 || config.UpstreamIdleConnTimeout.Seconds() != 90 {
		t.Error("RNF-10 constants changed")
	}
}

type hijackRecorder struct{ *httptest.ResponseRecorder }

func (hijackRecorder) Hijack() (net.Conn, *bufio.ReadWriter, error) { return nil, nil, nil }

func TestStatusWriterKeepsFlushAndHijack(t *testing.T) {
	var sw http.ResponseWriter = &statusWriter{ResponseWriter: hijackRecorder{httptest.NewRecorder()}}
	if _, ok := sw.(http.Flusher); !ok {
		t.Error("not a Flusher")
	}
	if _, ok := sw.(http.Hijacker); !ok {
		t.Error("not a Hijacker")
	}
	if err := http.NewResponseController(sw).Flush(); err != nil {
		t.Errorf("flush through Unwrap: %v", err)
	}
}

// B-10: the route is chosen with the same decoded path the upstream will read, so an
// escaped unreserved character cannot steer a request to a less specific route.
func TestCA_01_1_EscapedCharactersRouteLikeTheirDecodedForm(t *testing.T) {
	url, got := upstream(t)
	h, _ := newHandler(t, nil,
		catalog.Route{ID: "short", PathPattern: "/api/v1/orders", UpstreamURL: url + "/short"},
		catalog.Route{ID: "admin", PathPattern: "/api/v1/orders/admin", UpstreamURL: url + "/admin"})
	do(h, "GET", "/api/v1/orders/%61dmin")
	if got.URI != "/admin/api/v1/orders/admin" {
		t.Errorf("upstream got %q, want the admin route", got.URI)
	}
	do(h, "GET", "/api/v1/orders/a%20b")
	if got.URI != "/short/api/v1/orders/a%20b" {
		t.Errorf("upstream got %q, want the space re-escaped", got.URI)
	}
}

// H-26: reserved escapes are not equivalent to their literal (RFC 3986 §2.2), so the upstream
// gets them as sent; only unreserved escapes are decoded and hex is upper-cased (§6.2.2).
func TestRN_25_UpstreamKeepsReservedEscapes(t *testing.T) {
	url, got := upstream(t)
	h, _ := newHandler(t, nil,
		catalog.Route{ID: "p", PathPattern: "/p", UpstreamURL: url},
		catalog.Route{ID: "o", PublicPrefix: "/api/v1/orders", PathPattern: "/api/v1/orders", UpstreamURL: url, StripPrefix: true})
	for in, want := range map[string]string{
		"/p/a%3Bb":                  "/p/a%3Bb",
		"/p/a%2Bb":                  "/p/a%2Bb",
		"/p/x%40y":                  "/p/x%40y",
		"/p/%25":                    "/p/%25",
		"/p/%3f":                    "/p/%3F",
		"/p/%c3%a9":                 "/p/%C3%A9",
		"/p/%61dmin":                "/p/admin",
		"/p/a%20b":                  "/p/a%20b",
		"/p/a{":                     "/p/a%7B",
		"/p/items:batch":            "/p/items:batch", // raw sub-delims and ':' '@' are path characters (RFC 3986 §3.3)
		"/p/a+b=c":                  "/p/a+b=c",
		"/p/x@y!$&'()*,":            "/p/x@y!$&'()*,",
		"/p/a~b":                    "/p/a~b",
		"/p/x/../a%3Bb/":            "/p/a%3Bb/",
		"/api/v1/orders/a%3Bb/c%2B": "/a%3Bb/c%2B",
		"/api/v1/orders":            "/",
	} {
		if w := do(h, "GET", in); w.Code != http.StatusTeapot || got.URI != want {
			t.Errorf("%s: status %d, upstream got %q, want %q", in, w.Code, got.URI, want)
		}
	}
}

// B-17: an upstream that would switch to h2c never gets the Upgrade, so the client never gets a 101.
func TestCA_04_5_UpstreamH2CSwitchNeverReachesClient(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.EqualFold(r.Header.Get("Upgrade"), "h2c") {
			return
		}
		c, buf, err := http.NewResponseController(w).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		defer func() { _ = c.Close() }()
		_, _ = buf.WriteString("HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: h2c\r\n\r\n")
		_ = buf.Flush()
	}))
	defer up.Close()
	h, _ := newHandler(t, nil, catalog.Route{ID: "a", PathPattern: "/", UpstreamURL: up.URL})
	gw := httptest.NewServer(h)
	defer gw.Close()

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, gw.URL+"/x", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Connection", "Upgrade, HTTP2-Settings")
	req.Header.Set("Upgrade", "h2c")
	req.Header.Set("HTTP2-Settings", "AAMAAABkAAQCAAAAAAIAAAAA")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("status = %d, want the upstream's plain 200", resp.StatusCode)
	}
}

func bytesContain(b []byte, s string) bool { return strings.Contains(string(b), s) }
