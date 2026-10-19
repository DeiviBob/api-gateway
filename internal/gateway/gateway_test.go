package gateway

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"

	"github.com/deivi/api-gateway/internal/auth"
	"github.com/deivi/api-gateway/internal/catalog"
	"github.com/deivi/api-gateway/internal/config"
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
	})
	h1 := got.Header
	if xff := h1.Values("X-Forwarded-For"); len(xff) != 1 || xff[0] != "198.51.100.1, 198.51.100.2, 198.51.100.3, 203.0.113.9" {
		t.Errorf("X-Forwarded-For = %q", xff)
	}
	if f := h1.Get("Forwarded"); f != "" {
		t.Errorf("incoming Forwarded reached the upstream: %q", f)
	}
	if h1.Get("X-Forwarded-Host") != "public.example.com" || h1.Get("X-Forwarded-Proto") != "http" {
		t.Errorf("X-Forwarded-Host/Proto = %q/%q", h1.Get("X-Forwarded-Host"), h1.Get("X-Forwarded-Proto"))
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

func TestRNF_10_UpstreamPool(t *testing.T) {
	tr := newTransport()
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
