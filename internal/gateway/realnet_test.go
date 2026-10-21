package gateway

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/deivi/api-gateway/internal/auth"
	"github.com/deivi/api-gateway/internal/catalog"
	"github.com/deivi/api-gateway/internal/obs"
	"github.com/deivi/api-gateway/internal/ratelimit"
	"github.com/deivi/api-gateway/internal/resilience"
	"github.com/deivi/api-gateway/internal/routing"
)

// These tests go through the real upstream pool (Options.Upstream nil) to servers on real sockets: what
// they check depends on how net/http dials, writes the body and resends it (B-40 to B-42). They run on
// real time, since synctest does not cover sockets, with short timeouts and wide margins.

// realNet is a gateway over the RNF-10 pool, with its breakers and ejector at hand.
type realNet struct {
	h        http.Handler
	breakers *resilience.Breakers
	ejector  *resilience.Ejector
	metrics  *obs.Metrics
}

func newRealNet(t *testing.T, deadline time.Duration, route catalog.Route) realNet {
	t.Helper()
	e := realNet{breakers: resilience.NewBreakers(time.Now), ejector: resilience.NewEjector(time.Now), metrics: obs.NewMetrics(nil)}
	e.h, _ = newHandlerOpts(t, Options{RequestDeadline: deadline, Breakers: e.breakers, Ejector: e.ejector, Metrics: e.metrics}, route)
	return e
}

// realRoute is cbRoute("a", retries) over the given instances.
func realRoute(retries, timeoutMS int, instances ...string) catalog.Route {
	r := cbRoute("a", retries)
	r.UpstreamURL, r.UpstreamURLs, r.TimeoutMS = instances[0], instances, timeoutMS
	return r
}

// hangingTLS accepts connections and never answers: a TLS handshake to it hangs, as with an instance
// that stopped answering. It counts the connections.
func hangingTLS(t *testing.T) (string, *atomic.Int32) {
	t.Helper()
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var accepted atomic.Int32
	var mu sync.Mutex
	var conns []net.Conn
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			accepted.Add(1)
			mu.Lock()
			conns = append(conns, c)
			mu.Unlock()
		}
	}()
	t.Cleanup(func() {
		_ = ln.Close()
		mu.Lock()
		defer mu.Unlock()
		for _, c := range conns {
			_ = c.Close()
		}
	})
	return "https://" + ln.Addr().String(), &accepted
}

func putBody(body string) func(*http.Request) {
	return withBody(strings.NewReader(body), int64(len(body)))
}

func timed(f func() int) (int, time.Duration) {
	start := time.Now()
	code := f()
	return code, time.Since(start)
}

// B-40: connecting is part of timeout_ms with or without a body, and a connection that times out is the
// upstream's failure: retried, a failure for the breaker and for the passive ejection (CA-13.1, CA-03.2).
func TestCA_13_1_ConnectTimeoutIsRetriedWithABody(t *testing.T) {
	for _, method := range []string{"GET", "PUT"} {
		t.Run(method, func(t *testing.T) {
			inst, accepted := hangingTLS(t)
			e := newRealNet(t, 3*time.Second, realRoute(2, 100, inst))
			req := func() int {
				if method == "GET" {
					return do(e.h, method, "/a").Code
				}
				return do(e.h, method, "/a", putBody("0123456789")).Code
			}
			code, took := timed(req)
			if code != http.StatusBadGateway || took > 2*time.Second || accepted.Load() != 3 {
				t.Fatalf("%d after %v with %d connections; want 502 after 3 attempts of 100 ms", code, took, accepted.Load())
			}
			if out := scrape(t, e.metrics); !strings.Contains(out, `gateway_upstream_errors_total{reason="connection",service="svc"} 3`) ||
				strings.Contains(out, `reason="timeout"`) {
				t.Fatalf("a connect timeout is a connection error (CA-13.7, CA-29.4):\n%s", grep(out, "gateway_upstream_errors_total"))
			}
			if !e.ejector.Ejected(inst) {
				req() // 6 attempts: past the 5 errors of CA-03.2
			}
			if !e.ejector.Ejected(inst) {
				t.Fatal("the instance that does not connect was never ejected")
			}
			for range 3 {
				req()
			}
			if s := e.breakers.State("s1"); s != resilience.Open {
				t.Fatalf("breaker %v after 5 requests that could not connect; want open", s)
			}
		})
	}
}

// B-40, CA-03.4: the retry of a body that could not connect goes to the other instance.
func TestCA_03_4_ConnectTimeoutRetriesOnTheOtherInstance(t *testing.T) {
	hanging, _ := hangingTLS(t)
	var got atomic.Value
	healthy := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got.Store(string(b))
	}))
	t.Cleanup(healthy.Close)
	e := newRealNet(t, 3*time.Second, realRoute(2, 100, hanging, healthy.URL))
	for range 2 { // round-robin: one of the two starts on the hanging instance
		code, took := timed(func() int { return do(e.h, "PUT", "/a", putBody("0123456789")).Code })
		if code != http.StatusOK || took > time.Second || got.Load() != "0123456789" {
			t.Fatalf("%d after %v, body %q; want 200 from the healthy instance with the whole body", code, took, got.Load())
		}
	}
}

// staleThenSlow answers the first request of its first connection and keeps it idle; on the next request
// it waits, then closes it without answering, so the transport resends that one on a new connection with
// GetBody. Every later connection answers 200 after the same wait. It counts the connections.
func staleThenSlow(t *testing.T, wait time.Duration) (string, *atomic.Int32) {
	t.Helper()
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	var n atomic.Int32
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(first bool) {
				defer func() { _ = c.Close() }()
				br := bufio.NewReader(c)
				readReq := func() bool {
					req, err := http.ReadRequest(br)
					if err != nil {
						return false
					}
					_, _ = io.Copy(io.Discard, req.Body)
					return true
				}
				if !readReq() {
					return
				}
				if first {
					_, _ = io.WriteString(c, "HTTP/1.1 200 OK\r\nContent-Length: 2\r\n\r\nok")
					if readReq() {
						time.Sleep(wait) // then close without answering
					}
					return
				}
				time.Sleep(wait)
				_, _ = io.WriteString(c, "HTTP/1.1 200 OK\r\nContent-Length: 2\r\nConnection: close\r\n\r\nok")
			}(n.Add(1) == 1)
		}
	}()
	return "http://" + ln.Addr().String(), &n
}

// B-40, M12 of H-112: a body resent through GetBody on a new connection starts timeout_ms again, so
// the wait on the stale connection is not charged to the new one.
func TestCA_13_7_BodyResentOnANewConnectionHasItsOwnTimeout(t *testing.T) {
	inst, conns := staleThenSlow(t, 250*time.Millisecond)
	e := newRealNet(t, 3*time.Second, realRoute(1, 400, inst))
	if code := do(e.h, "GET", "/a").Code; code != http.StatusOK {
		t.Fatalf("first request %d; want 200 to leave an idle connection", code)
	}
	// net/http resends a body on a stale connection only for GET-like methods or with Idempotency-Key.
	w := do(e.h, "PUT", "/a", putBody("0123456789"), func(r *http.Request) { r.Header.Set("Idempotency-Key", "k1") })
	if w.Code != http.StatusOK || w.Body.String() != "ok" || conns.Load() != 2 {
		t.Fatalf("%d %q over %d connections; want 200 from the resend, without a retry of the gateway", w.Code, w.Body.String(), conns.Load())
	}
}

// B-40, M3 of H-112: a deadline that runs out in the wait between retries, after the upstream failed,
// is a failure for the breaker (RN-11, C-12).
func TestCA_14_5_DeadlineInTheBackoffAfterA503Fails(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	t.Cleanup(up.Close)
	e := newRealNet(t, 120*time.Millisecond, realRoute(5, 1000, up.URL))
	for i := range 5 {
		if code := do(e.h, "GET", "/a").Code; code != http.StatusGatewayTimeout {
			t.Fatalf("request %d: %d; want 504 once the deadline runs out between retries", i, code)
		}
	}
	if s := e.breakers.State("s1"); s != resilience.Open {
		t.Fatalf("breaker %v; want open after 5 deadlines that followed a 503", s)
	}
}

// B-41: headers that arrive as timeout_ms fires are either a whole answer or a timeout, never an answer
// whose attempt was already canceled (CA-13.7, CA-14.5, CA-28.1).
func TestCA_13_7_HeadersAtTheTimeoutAreNeverCut(t *testing.T) {
	body := strings.Repeat("y", 64<<10)
	var n atomic.Int64
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(time.Duration(15+n.Add(1)%11) * time.Millisecond) // 15 to 25 ms, around timeout_ms
		w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		time.Sleep(2 * time.Millisecond)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(up.Close)
	route := realRoute(0, 20, up.URL)
	route.CBMaxFailures = 1 << 30 // the timeouts must not open it: every request is to reach the upstream
	e := newRealNet(t, 5*time.Second, route)
	var whole, timedOut, cut atomic.Int32
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 150 {
				w := do(e.h, "GET", "/a")
				switch {
				case w.Code == http.StatusOK && w.Body.Len() == len(body):
					whole.Add(1)
				case w.Code == http.StatusBadGateway:
					timedOut.Add(1)
				default:
					cut.Add(1)
				}
			}
		})
	}
	wg.Wait()
	t.Logf("%d whole, %d timed out", whole.Load(), timedOut.Load())
	if cut.Load() != 0 || whole.Load() == 0 || timedOut.Load() == 0 {
		t.Fatalf("%d answers cut (%d whole, %d timed out); want none cut, on both sides of the timeout", cut.Load(), whole.Load(), timedOut.Load())
	}
}

// B-41, M11 of H-112: a body that ends after the response headers starts no timeout, so an upstream that
// answers first and then reads a slow body streams its whole answer.
func TestCA_13_7_BodyEndingAfterTheHeadersStartsNoTimeout(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = http.NewResponseController(w).EnableFullDuplex() // read the body after answering, as gRPC does
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		b, _ := io.ReadAll(r.Body)
		time.Sleep(200 * time.Millisecond) // past timeout_ms, counted from the end of the body
		_, _ = w.Write(b)
	}))
	t.Cleanup(up.Close)
	e := newRealNet(t, 3*time.Second, realRoute(0, 100, up.URL))
	w := do(e.h, "POST", "/a", func(r *http.Request) {
		r.Body, r.ContentLength = io.NopCloser(&lateBody{d: 300 * time.Millisecond}), -1
	})
	if w.Code != http.StatusOK || w.Body.String() != "x" {
		t.Fatalf("%d %q; want 200 with the whole answer", w.Code, w.Body.String())
	}
}

// T-94 over the real transport (H-112): it reads the body to its end even with a Content-Length, which
// starts timeout_ms; an upstream that hangs after reading it fails in timeout_ms, not at the deadline.
func TestCA_13_7_RealTransportTimesTheHeadersFromTheEndOfTheBody(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		_, _ = io.ReadAll(r.Body)
		<-r.Context().Done()
	}))
	t.Cleanup(up.Close)
	for name, length := range map[string]int64{"content-length": 11, "chunked": -1} {
		t.Run(name, func(t *testing.T) {
			e := newRealNet(t, 2*time.Second, realRoute(0, 100, up.URL))
			code, took := timed(func() int {
				return do(e.h, "POST", "/a", withBody(strings.NewReader("hello world"), length)).Code
			})
			if code != http.StatusBadGateway || took > time.Second {
				t.Fatalf("%d after %v; want 502 after timeout_ms", code, took)
			}
			if out := scrape(t, e.metrics); !strings.Contains(out, `gateway_upstream_errors_total{reason="timeout",service="svc"} 1`) ||
				strings.Contains(out, `reason="connection"`) {
				t.Fatalf("headers that do not come are a timeout, not a connection error (CA-29.4):\n%s", grep(out, "gateway_upstream_errors_total"))
			}
		})
	}
}

// noContinue is an upstream that ignores Expect: 100-continue, as RFC 9110 §10.1.1 allows: it waits for
// the body and answers 200 at once. It counts the requests.
func noContinue(t *testing.T) (string, *atomic.Int32) {
	t.Helper()
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	var n atomic.Int32
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer func() { _ = c.Close() }()
				br := bufio.NewReader(c)
				for {
					req, err := http.ReadRequest(br)
					if err != nil {
						return
					}
					_, _ = io.Copy(io.Discard, req.Body)
					n.Add(1)
					_, _ = io.WriteString(c, "HTTP/1.1 200 OK\r\nContent-Length: 2\r\n\r\nok")
				}
			}()
		}
	}()
	return "http://" + ln.Addr().String(), &n
}

// B-43, H-118: a client's Expect: 100-continue is no failure of a healthy upstream. Waiting for a 100
// the upstream never sends is not connecting, and the body is not sent yet (CA-13.7, CA-14.5, S-41).
// The client goes through the gateway's public server, which answers it the 100.
func TestCA_13_7_ExpectContinueWaitIsNotTheUpstreamsFailure(t *testing.T) {
	silent, silentHits := noContinue(t)
	var goHits atomic.Int32
	goUp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(50 * time.Millisecond) // the 100 goes out when the handler reads the body
		_, _ = io.Copy(io.Discard, r.Body)
		goHits.Add(1)
		_, _ = io.WriteString(w, "ok")
	}))
	t.Cleanup(goUp.Close)
	for _, c := range []struct {
		name string
		inst string
		hits *atomic.Int32
	}{{"no 100", silent, silentHits}, {"100 on reading", goUp.URL, &goHits}} {
		t.Run(c.name, func(t *testing.T) {
			e := newRealNet(t, 5*time.Second, realRoute(2, 300, c.inst))
			pub := httptest.NewServer(e.h)
			t.Cleanup(pub.Close)
			client := &http.Client{Transport: &http.Transport{ExpectContinueTimeout: 2 * time.Second}}
			t.Cleanup(client.CloseIdleConnections)
			for i := range 6 { // past cb_max_failures (5)
				req, err := http.NewRequestWithContext(t.Context(), "PUT", pub.URL+"/a", strings.NewReader("0123456789"))
				if err != nil {
					t.Fatal(err)
				}
				req.Header.Set("Expect", "100-continue")
				start := time.Now()
				resp, err := client.Do(req)
				if err != nil {
					t.Fatal(err)
				}
				b, _ := io.ReadAll(resp.Body)
				_ = resp.Body.Close()
				if resp.StatusCode != http.StatusOK || string(b) != "ok" || time.Since(start) > time.Second {
					t.Fatalf("request %d: %d %q after %v; want 200 from the healthy upstream", i, resp.StatusCode, b, time.Since(start))
				}
			}
			if c.hits.Load() != 6 || e.breakers.State("s1") != resilience.Closed || e.ejector.Ejected(c.inst) {
				t.Fatalf("%d requests at the upstream, breaker %v, ejected %v; want 6 (one per PUT), closed, in rotation",
					c.hits.Load(), e.breakers.State("s1"), e.ejector.Ejected(c.inst))
			}
			if out := scrape(t, e.metrics); strings.Contains(out, "gateway_upstream_errors_total{") {
				t.Fatalf("upstream errors counted:\n%s", grep(out, "gateway_upstream_errors_total"))
			}
		})
	}
}

// B-42: an identity that cannot travel in a header is answered 401 before the upstream, so a token whose
// claims carry control characters can neither reach the upstream nor count against it (CA-11.1, RN-11).
func TestCA_11_1_IdentityThatCannotBeAHeaderIs401(t *testing.T) {
	secret := []byte("0123456789abcdef0123456789abcdef")
	var hits atomic.Int32
	up := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits.Add(1) }))
	t.Cleanup(up.Close)
	reg := auth.NewRegistry()
	reg.Register(auth.JWT, auth.NewJWT(auth.JWTConfig{Secret: secret}))
	route := realRoute(0, 1000, up.URL)
	route.AuthType, route.Filters = auth.JWT, json.RawMessage(`[{"name":"InjectUserHeaders"}]`)
	breakers, ejector := resilience.NewBreakers(time.Now), resilience.NewEjector(time.Now)
	h, _ := newHandlerOpts(t, Options{Auth: reg, Breakers: breakers, Ejector: ejector}, route)
	token := func(c jwt.MapClaims) func(*http.Request) {
		c["exp"] = time.Now().Add(time.Hour).Unix()
		s, err := jwt.NewWithClaims(jwt.SigningMethodHS256, c).SignedString(secret)
		if err != nil {
			t.Fatal(err)
		}
		return func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+s) }
	}
	for name, c := range map[string]jwt.MapClaims{
		"sub":    {"sub": "ana\nX-Admin: 1"},
		"scopes": {"sub": "ana", "scopes": []string{"read\r"}},
		"scope":  {"sub": "ana", "scope": "read \x00write"},
	} {
		for range 2 * route.CBMaxFailures {
			if w := do(h, "GET", "/a", token(c)); w.Code != http.StatusUnauthorized {
				t.Fatalf("%s: %d %q; want 401", name, w.Code, w.Body.String())
			}
		}
	}
	if hits.Load() != 0 || breakers.State("s1") != resilience.Closed || ejector.Ejected(up.URL) {
		t.Fatalf("%d requests reached the upstream, breaker %v, ejected %v; want none, closed, in rotation",
			hits.Load(), breakers.State("s1"), ejector.Ejected(up.URL))
	}
	if w := do(h, "GET", "/a", token(jwt.MapClaims{"sub": "ana", "scope": "read\twrite"})); w.Code != http.StatusOK || hits.Load() != 1 {
		t.Fatalf("valid identity: %d; want 200 from the upstream", w.Code)
	}
}

// B-42: what the breaker and the passive ejection make of the real transport's errors. Refused or timed
// out connections are the upstream's; a request the transport rejects before connecting is not (RN-11,
// CA-03.2).
func TestRN_11_TransportErrorsBeforeConnectingHaveNoResult(t *testing.T) {
	hanging, _ := hangingTLS(t)
	cases := []struct {
		name    string
		inst    string
		header  string // an outgoing header value net/http refuses to send
		state   resilience.State
		ejected bool
	}{
		{"refused", "http://127.0.0.1:1", "", resilience.Open, true},
		{"connect timeout", hanging, "", resilience.Open, true},
		{"invalid header", "http://127.0.0.1:1", "a\nb", resilience.Closed, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			breakers, ejector := resilience.NewBreakers(time.Now), resilience.NewEjector(time.Now)
			tr := newRoundTripper(Options{RequestDeadline: 2 * time.Second, Breakers: breakers, Ejector: ejector})
			r := realRoute(0, 100, c.inst)
			r.ServiceActive = true
			route := routing.NewTable(1, []catalog.Route{r}).Entries()[0]
			for range 5 {
				req := httptest.NewRequestWithContext(context.WithValue(t.Context(), matchKey{}, match{route: &route}), "GET", "/a", nil)
				if c.header != "" {
					req.Header.Set("X-Bad", c.header)
				}
				if resp, err := tr.RoundTrip(req); err == nil {
					_ = resp.Body.Close()
					t.Fatal("no error")
				}
			}
			if s := breakers.State("s1"); s != c.state || ejector.Ejected(c.inst) != c.ejected {
				t.Fatalf("breaker %v, ejected %v; want %v, %v", s, ejector.Ejected(c.inst), c.state, c.ejected)
			}
		})
	}
}

// clock is a time the pipeline moves: the rate limit stage spends exactly the deadline.
type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }

type spendingLimiter struct {
	c *clock
	d time.Duration
}

func (l spendingLimiter) Allow(context.Context, time.Time, string, ...ratelimit.Limit) (ratelimit.Decision, error) {
	l.c.mu.Lock()
	l.c.t = l.c.t.Add(l.d)
	l.c.mu.Unlock()
	return ratelimit.Decision{Allowed: true}, nil
}

// B-42, M7 and M23 of H-112: with exactly nothing left of the deadline, no attempt (CA-13.6): not even
// a connection is opened. Counted as a deadline (CA-29.4).
func TestCA_13_6_NoAttemptWithExactlyNothingLeft(t *testing.T) {
	up := httptest.NewUnstartedServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	var conns atomic.Int32
	up.Config.ConnState = func(_ net.Conn, s http.ConnState) {
		if s == http.StateNew {
			conns.Add(1)
		}
	}
	up.Start()
	t.Cleanup(up.Close)
	c := &clock{t: time.Unix(1_000_000, 0)}
	route := realRoute(0, 1000, up.URL)
	route.RateLimitRPM = 1000
	m := obs.NewMetrics(nil)
	h, _ := newHandlerOpts(t, Options{Now: c.now, RequestDeadline: time.Second, RateLimiter: spendingLimiter{c, time.Second}, Metrics: m}, route)
	for range 50 {
		if w := do(h, "GET", "/a"); w.Code != http.StatusGatewayTimeout {
			t.Fatalf("%d; want 504", w.Code)
		}
	}
	time.Sleep(50 * time.Millisecond) // a dial that started would be accepted by now
	if conns.Load() != 0 {
		t.Fatalf("%d connections to the upstream; want none", conns.Load())
	}
	if out := scrape(t, m); !strings.Contains(out, `gateway_upstream_errors_total{reason="deadline",service="svc"} 50`) {
		t.Fatalf("deadline not counted:\n%s", grep(out, "gateway_upstream_errors_total"))
	}
}

// B-43, A3 of H-125: only a route with InjectUserHeaders sends the identity in a header, so any other
// route takes a valid token whatever its claims carry (CA-11.2).
func TestCA_11_2_NoInjectUserHeadersAcceptsAnyIdentity(t *testing.T) {
	secret := []byte("0123456789abcdef0123456789abcdef")
	var hits atomic.Int32
	up := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits.Add(1) }))
	t.Cleanup(up.Close)
	reg := auth.NewRegistry()
	reg.Register(auth.JWT, auth.NewJWT(auth.JWTConfig{Secret: secret}))
	route := realRoute(0, 1000, up.URL)
	route.AuthType, route.Filters = auth.JWT, json.RawMessage(`[]`)
	h, _ := newHandlerOpts(t, Options{Auth: reg}, route)
	s, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"sub": "ana\nx", "scopes": []string{"read\r"}, "exp": time.Now().Add(time.Hour).Unix(),
	}).SignedString(secret)
	if err != nil {
		t.Fatal(err)
	}
	if w := do(h, "GET", "/a", func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+s) }); w.Code != http.StatusOK || hits.Load() != 1 {
		t.Fatalf("%d with %d requests at the upstream; want 200 from it: the identity goes in no header", w.Code, hits.Load())
	}
}

// B-43, M1 of H-125: a request the transport refuses before connecting is refused the same way on every
// attempt, so it is not retried and counts in no upstream metric (RN-11, CA-29.4).
func TestRN_11_LocalErrorWithRetriesIsNotRetried(t *testing.T) {
	var hits atomic.Int32
	up := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits.Add(1) }))
	t.Cleanup(up.Close)
	m := obs.NewMetrics(nil)
	breakers, ejector := resilience.NewBreakers(time.Now), resilience.NewEjector(time.Now)
	tr := newRoundTripper(Options{RequestDeadline: 2 * time.Second, Breakers: breakers, Ejector: ejector, Metrics: m})
	r := realRoute(2, 100, up.URL)
	r.ServiceActive = true
	route := routing.NewTable(1, []catalog.Route{r}).Entries()[0]
	for range 5 {
		req := httptest.NewRequestWithContext(context.WithValue(t.Context(), matchKey{}, match{route: &route}), "GET", "/a", nil)
		req.Header.Set("X-Bad", "a\nb")
		start := time.Now()
		resp, err := tr.RoundTrip(req)
		if err == nil {
			_ = resp.Body.Close()
			t.Fatal("no error")
		}
		if time.Since(start) > 50*time.Millisecond { // a retry waits its backoff first
			t.Fatalf("took %v: the local error was retried", time.Since(start))
		}
	}
	out := scrape(t, m)
	if hits.Load() != 0 || strings.Contains(out, "gateway_upstream_errors_total{") || strings.Contains(out, "gateway_retries_total{") {
		t.Fatalf("%d requests at the upstream; local error counted:\n%s\n%s", hits.Load(),
			grep(out, "gateway_upstream_errors_total"), grep(out, "gateway_retries_total"))
	}
	if breakers.State("s1") != resilience.Closed || ejector.Ejected(up.URL) {
		t.Fatalf("breaker %v, ejected %v; want closed, in rotation", breakers.State("s1"), ejector.Ejected(up.URL))
	}
}

// B-47 (H-131): the pool inherited DefaultTransport's 10 s TLSHandshakeTimeout, so with a timeout_ms past
// it a hanging handshake was cut at 10 s by net/http, as a timeout. timeout_ms is the one limit, and its
// end before a connection is a connection error (CA-13.7, CA-29.4). Real time: it takes timeout_ms.
func TestCA_29_4_HandshakePastTenSecondsIsAConnectionError(t *testing.T) {
	t.Parallel()
	inst, _ := hangingTLS(t)
	e := newRealNet(t, 15*time.Second, realRoute(0, 10500, inst))
	code, took := timed(func() int { return do(e.h, "GET", "/a").Code })
	if code != http.StatusBadGateway || took < 10400*time.Millisecond || took > 12*time.Second {
		t.Fatalf("%d after %v; want 502 at timeout_ms (10.5 s)", code, took)
	}
	if out := scrape(t, e.metrics); !strings.Contains(out, `gateway_upstream_errors_total{reason="connection",service="svc"} 1`) {
		t.Fatalf("a hanging handshake is a connection error:\n%s", grep(out, "gateway_upstream_errors_total"))
	}
}

// muteTLS is hangingTLS that notices when the gateway closes its side: it counts the connections still
// open on the upstream, and all it accepted.
func muteTLS(t *testing.T) (inst string, open, accepted *atomic.Int32) {
	t.Helper()
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	open, accepted = new(atomic.Int32), new(atomic.Int32)
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			open.Add(1)
			accepted.Add(1)
			go func() {
				_, _ = io.Copy(io.Discard, c) // the ClientHello, then EOF when the gateway lets go
				_ = c.Close()
				open.Add(-1)
			}()
		}
	}()
	return "https://" + ln.Addr().String(), open, accepted
}

func openFDs(t *testing.T) int {
	t.Helper()
	fds, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		t.Skipf("no /proc/self/fd: %v", err)
	}
	return len(fds)
}

// B-49 (H-141): net/http dials with context.WithoutCancel, so an attempt cut by timeout_ms left its dial
// and TLS handshake alive with no limit of their own: a socket and goroutines for each one, forever. The
// pool caps both at the request deadline (RNF-10), and since B-51 at the attempt's limit, so they end
// with the attempt. Real time and process-wide counts: not parallel.
func TestRNF_10_AbandonedHandshakesAreReleased(t *testing.T) {
	const n = 30
	inst, open, accepted := muteTLS(t)
	r := realRoute(0, 100, inst)
	r.CBMaxFailures = 1000
	e := newRealNet(t, time.Second, r)
	baseG, baseFD := runtime.NumGoroutine(), openFDs(t)
	var wg sync.WaitGroup
	for range n {
		wg.Go(func() {
			if code := do(e.h, "GET", "/a").Code; code != http.StatusBadGateway {
				t.Errorf("%d; want 502 at timeout_ms", code)
			}
		})
	}
	wg.Wait()
	if accepted.Load() < n/2 {
		t.Fatalf("%d upstream connections: the hanging handshakes never started", accepted.Load())
	}
	var g, fd int
	for start := time.Now(); time.Since(start) < 4*time.Second; time.Sleep(100 * time.Millisecond) {
		if g, fd = runtime.NumGoroutine(), openFDs(t); open.Load() == 0 && g <= baseG+3 && fd <= baseFD+3 {
			return
		}
	}
	t.Fatalf("past the deadline: %d upstream connections, goroutines %d → %d, descriptors %d → %d; want back to the base",
		open.Load(), baseG, g, baseFD, fd)
}

// B-51 (H-153): WebSocket is exempt from REQUEST_DEADLINE_MS (RN-26), so connecting gets all of timeout_ms
// (CA-13.7) even past the deadline: a hanging handshake is a 502 at timeout_ms, a connection error.
func TestCA_13_7_WebSocketConnectGetsTimeoutMSPastDeadline(t *testing.T) {
	t.Parallel()
	inst, _ := hangingTLS(t)
	r := wsRoute(inst)
	r.TimeoutMS = 2500
	e := newRealNet(t, time.Second, r)
	code, took := timed(func() int {
		return do(e.h, "GET", "/ws", func(r *http.Request) {
			r.Header.Set("Upgrade", "websocket")
			r.Header.Set("Connection", "Upgrade")
			r.Header.Set("Sec-WebSocket-Key", "dGhlIHNhbXBsZSBub25jZQ==")
			r.Header.Set("Sec-WebSocket-Version", "13")
		}).Code
	})
	if code != http.StatusBadGateway || took < 2400*time.Millisecond || took > 4*time.Second {
		t.Fatalf("%d after %v; want 502 at timeout_ms (2.5 s), past the 1 s deadline", code, took)
	}
	if out := scrape(t, e.metrics); !strings.Contains(out, `gateway_upstream_errors_total{reason="connection",service="chat"} 1`) {
		t.Fatalf("a hanging handshake is a connection error:\n%s", grep(out, "gateway_upstream_errors_total"))
	}
}

// B-52 (H-161): with timeout_ms past what is left of the deadline, the connect limit is the deadline
// itself, and its timer used to win part of the time: a 502 connection error, a failure for the breaker
// and the instance, where CA-13.6 wants a 504 and no result (C-12). Once the deadline is due, the attempt's
// error is the deadline's, whatever it is. Many requests at once, since the two timers race.
func TestCA_13_6_DeadlineWinsOverConnectLimit(t *testing.T) {
	const n = 200
	inst, _, _ := muteTLS(t)
	r := realRoute(0, 6000, inst)
	r.CBMaxFailures = 1 // a single failure would open it
	e := newRealNet(t, 300*time.Millisecond, r)
	codes := concurrentCodes(e.h, n)
	if codes[http.StatusGatewayTimeout] != n {
		t.Fatalf("%v; want %d × 504", codes, n)
	}
	if s := e.breakers.State("s1"); s != resilience.Closed || e.ejector.Ejected(inst) {
		t.Fatalf("breaker %v, ejected %v; a deadline with no failure before is no result", s, e.ejector.Ejected(inst))
	}
	out := grep(scrape(t, e.metrics), "gateway_upstream_errors_total")
	if !strings.Contains(out, `reason="deadline",service="svc"} 200`) || strings.Contains(out, `reason="connection"`) {
		t.Fatalf("want 200 deadlines and no connection error:\n%s", out)
	}
}

// B-52: the last attempt after a failed one gets what is left of the deadline as its connect limit, the
// same race: still a 504 (CA-13.6), a failure for the breaker since an attempt failed before (C-12). Rounds
// of budgetMinRetries requests, each on a fresh gateway, so that the retry budget lets all of them retry.
func TestCA_13_6_DeadlineWinsOverConnectLimitAfterARetry(t *testing.T) {
	const rounds, n = 10, 10
	inst, _, _ := muteTLS(t)
	r := realRoute(1, 200, inst) // the first attempt ends at 200 ms, the second has the ~50 ms left
	r.CBMaxFailures = 1 << 30
	for range rounds {
		e := newRealNet(t, 300*time.Millisecond, r)
		if codes := concurrentCodes(e.h, n); codes[http.StatusGatewayTimeout] != n {
			t.Fatalf("%v; want %d × 504", codes, n)
		}
	}
}

func concurrentCodes(h http.Handler, n int) map[int]int {
	var mu sync.Mutex
	codes := map[int]int{}
	var wg sync.WaitGroup
	for range n {
		wg.Go(func() {
			c := do(h, "GET", "/a").Code
			mu.Lock()
			codes[c]++
			mu.Unlock()
		})
	}
	wg.Wait()
	return codes
}
