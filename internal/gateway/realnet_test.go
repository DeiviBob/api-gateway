package gateway

import (
	"bufio"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/deivi/api-gateway/internal/catalog"
	"github.com/deivi/api-gateway/internal/obs"
	"github.com/deivi/api-gateway/internal/resilience"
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
		})
	}
}
