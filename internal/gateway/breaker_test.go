package gateway

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/deivi/api-gateway/internal/catalog"
	"github.com/deivi/api-gateway/internal/obs"
	"github.com/deivi/api-gateway/internal/resilience"
	"github.com/deivi/api-gateway/internal/routing"
)

type breakerEnv struct {
	h        http.Handler
	f        *fakeUpstream
	metrics  *obs.Metrics
	breakers *resilience.Breakers
}

func breakerHandler(t *testing.T, f *fakeUpstream, opts Options, routes ...catalog.Route) breakerEnv {
	t.Helper()
	opts.Metrics = obs.NewMetrics(nil)
	opts.Breakers = resilience.NewBreakers(time.Now)
	opts.Ejector = resilience.NewEjector(time.Now)
	h := retryHandler(t, f, opts, routes...)
	return breakerEnv{h, f, opts.Metrics, opts.Breakers}
}

func cbRoute(id string, retries int) catalog.Route {
	r := retryRoute(retries)
	r.ID, r.PathPattern, r.CBMaxFailures, r.CBCooldownSeconds = id, "/"+id, 5, 30
	return r
}

func TestCA_14_1_OpenCircuitAnswers503WithoutCallingUpstream(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		e := breakerHandler(t, &fakeUpstream{answer: always(500)}, Options{}, cbRoute("a", 0))
		for range 5 {
			do(e.h, "GET", "/a")
		}
		w := do(e.h, "GET", "/a")
		if w.Code != http.StatusServiceUnavailable || strings.TrimSpace(w.Body.String()) != "service unavailable" || e.f.attempts() != 5 {
			t.Fatalf("%d %q, upstream called %d times", w.Code, w.Body.String(), e.f.attempts())
		}
	})
}

func TestCA_14_5_WhatCountsAsFailure(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Each request exhausts 3 attempts: one failure per request, not per attempt.
		e := breakerHandler(t, &fakeUpstream{answer: always(503)}, Options{}, cbRoute("a", 2))
		for range 4 {
			do(e.h, "GET", "/a")
		}
		if e.breakers.State("s1") != resilience.Closed {
			t.Fatal("open after 4 requests")
		}
		do(e.h, "GET", "/a")
		if e.breakers.State("s1") != resilience.Open {
			t.Fatal("5 exhausted requests did not open it")
		}
	})
	synctest.Test(t, func(t *testing.T) {
		e := breakerHandler(t, &fakeUpstream{answer: func(n int) int { return []int{500, 500, 500, 500, 404, 500}[n] }}, Options{}, cbRoute("a", 0))
		for range 6 {
			do(e.h, "GET", "/a")
		}
		if e.breakers.State("s1") != resilience.Closed {
			t.Fatal("a 404 is a success and resets the count")
		}
	})
}

func TestCA_14_7_BreakerSharedByTheServiceRoutes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		e := breakerHandler(t, &fakeUpstream{answer: always(0)}, Options{}, cbRoute("a", 0), cbRoute("b", 0))
		for _, p := range []string{"/a", "/a", "/a", "/b", "/b"} {
			do(e.h, "GET", p)
		}
		if w := do(e.h, "GET", "/a"); w.Code != http.StatusServiceUnavailable {
			t.Fatalf("after 3 + 2 failures: %d", w.Code)
		}
	})
}

// tlsTimeout is the error net/http gives when its TLSHandshakeTimeout runs out: a net.Error timeout.
type tlsTimeout struct{}

func (tlsTimeout) Error() string   { return "net/http: TLS handshake timeout" }
func (tlsTimeout) Timeout() bool   { return true }
func (tlsTimeout) Temporary() bool { return true }

func TestCA_29_4_UpstreamErrorReasons(t *testing.T) {
	cases := []struct {
		reason string
		f      *fakeUpstream
		route  func(*catalog.Route)
		opts   Options
		code   int
	}{
		{"timeout", &fakeUpstream{block: true}, func(r *catalog.Route) { r.TimeoutMS = 50 }, Options{}, http.StatusBadGateway},
		{"connection", &fakeUpstream{answer: always(0)}, nil, Options{}, http.StatusBadGateway},
		// B-47 (H-131): timeout_ms or the transport's own timeout before a connection is a connection error.
		{"connection", &fakeUpstream{block: true, noConn: true}, func(r *catalog.Route) { r.TimeoutMS = 50 }, Options{}, http.StatusBadGateway},
		{"connection", &fakeUpstream{noConn: true, err: tlsTimeout{}}, nil, Options{}, http.StatusBadGateway},
		{"5xx", &fakeUpstream{answer: always(500)}, nil, Options{}, http.StatusInternalServerError},
		{"deadline", &fakeUpstream{block: true}, nil, Options{RequestDeadline: 100 * time.Millisecond}, http.StatusGatewayTimeout},
		{"circuit_open", &fakeUpstream{answer: always(200)}, func(r *catalog.Route) { r.CBMaxFailures = 1 }, Options{}, http.StatusServiceUnavailable},
	}
	for _, c := range cases {
		t.Run(c.reason, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				route := cbRoute("a", 0)
				if c.route != nil {
					c.route(&route)
				}
				e := breakerHandler(t, c.f, c.opts, route)
				if c.reason == "circuit_open" {
					_, done, _ := e.breakers.Allow("s1", resilience.BreakerParams{MaxFailures: 1, Cooldown: time.Hour})
					done(resilience.Failure)
				}
				if w := do(e.h, "GET", "/a"); w.Code != c.code {
					t.Fatalf("status %d, want %d", w.Code, c.code)
				}
				out := scrape(t, e.metrics)
				want := `gateway_upstream_errors_total{reason="` + c.reason + `",service="svc"} 1`
				if !strings.Contains(out, want) || strings.Count(out, "gateway_upstream_errors_total{") != 1 {
					t.Fatalf("want only %s in\n%s", want, grep(out, "gateway_upstream_errors_total{"))
				}
			})
		})
	}
}

func grep(out, s string) string {
	var lines []string
	for l := range strings.SplitSeq(out, "\n") {
		if strings.Contains(l, s) {
			lines = append(lines, l)
		}
	}
	return strings.Join(lines, "\n")
}

func TestCA_29_5_BreakerGauge(t *testing.T) {
	route := cbRoute("a", 0)
	route.ServiceActive = true
	other := cbRoute("b", 0)
	other.ServiceID, other.ServiceName, other.ServiceActive = "s2", "other", true
	tables := fixedTables{routing.NewTable(1, []catalog.Route{route, other})}
	b := resilience.NewBreakers(time.Now)
	m := obs.NewMetrics(nil)
	m.Watch(Sources(tables, Options{Breakers: b, Ejector: resilience.NewEjector(time.Now)}))
	_, done, _ := b.Allow("s1", resilience.BreakerParams{MaxFailures: 1, Cooldown: time.Hour})
	done(resilience.Failure)
	out := scrape(t, m)
	for _, want := range []string{
		`gateway_circuit_breaker_state{service="svc"} 1`,
		`gateway_circuit_breaker_state{service="other"} 0`,
		`gateway_upstream_healthy{instance="http://up",service="svc"} 1`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %s in\n%s", want, grep(out, "gateway_"))
		}
	}
	// T-82 (H-40, m8): half-open reads 2.
	instant := resilience.BreakerParams{MaxFailures: 1}
	_, done, _ = b.Allow("s2", instant)
	done(resilience.Failure)
	if _, _, err := b.Allow("s2", instant); err != nil { // no cooldown: this one probes
		t.Fatal(err)
	}
	if out := scrape(t, m); !strings.Contains(out, `gateway_circuit_breaker_state{service="other"} 2`) {
		t.Errorf("half-open gauge:\n%s", grep(out, "gateway_circuit_breaker_state"))
	}
}

func TestCA_13_1_NoRetryOnceTheCircuitOpens(t *testing.T) {
	// T-82 (H-40, m9): another request opens the circuit during the first attempt; the retry is not sent.
	synctest.Test(t, func(t *testing.T) {
		var e breakerEnv
		e = breakerHandler(t, &fakeUpstream{answer: func(n int) int {
			if n == 0 {
				_, done, _ := e.breakers.Allow("s1", resilience.BreakerParams{MaxFailures: 1, Cooldown: time.Hour})
				done(resilience.Failure)
			}
			return 503
		}}, Options{}, cbRoute("a", 2))
		if w := do(e.h, "GET", "/a"); w.Code != http.StatusServiceUnavailable || strings.TrimSpace(w.Body.String()) != "service unavailable" || e.f.attempts() != 1 {
			t.Fatalf("%d %q after %d attempts", w.Code, w.Body.String(), e.f.attempts())
		}
	})
}

// cutReader sends n bytes and then fails like a client connection that drops.
type cutReader struct{ n int }

func (c *cutReader) Read(p []byte) (int, error) {
	if c.n <= 0 {
		return 0, io.ErrUnexpectedEOF
	}
	k := min(len(p), c.n)
	c.n -= k
	return k, nil
}

func TestCA_14_5_ClientBodyErrorIsNotAFailure(t *testing.T) {
	// B-23: a body over MAX_BODY_BYTES or cut by the client says nothing about the upstream.
	up := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { _, _ = io.Copy(io.Discard, r.Body) }))
	t.Cleanup(up.Close)
	cases := []struct {
		name          string
		body          func() io.Reader
		contentLength int64
		retries       int
		code          int
	}{
		{"over the limit", func() io.Reader { return strings.NewReader(strings.Repeat("x", 4096)) }, -1, 0, http.StatusRequestEntityTooLarge},
		{"cut", func() io.Reader { return &cutReader{n: 5} }, -1, 0, http.StatusBadRequest},
		{"cut while buffering for a retry", func() io.Reader { return &cutReader{n: 5} }, 8, 1, http.StatusBadRequest},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			route := cbRoute("a", c.retries)
			route.UpstreamURL = up.URL
			opts := Options{MaxBodyBytes: 10, Metrics: obs.NewMetrics(nil), Breakers: resilience.NewBreakers(time.Now), Ejector: resilience.NewEjector(time.Now)}
			h, _ := newHandlerOpts(t, opts, route)
			for range 2 * route.CBMaxFailures { // T-82 (H-53): well past the threshold, not just at it
				w := do(h, "POST", "/a", func(r *http.Request) { r.Body, r.ContentLength = io.NopCloser(c.body()), c.contentLength })
				if w.Code != c.code {
					t.Fatalf("status %d, want %d", w.Code, c.code)
				}
			}
			if s := opts.Breakers.State("s1"); s != resilience.Closed {
				t.Errorf("breaker %v after %d client body errors", s, 2*route.CBMaxFailures)
			}
			if opts.Ejector.Ejected(up.URL) {
				t.Error("instance ejected")
			}
			if out := scrape(t, opts.Metrics); strings.Contains(out, "gateway_upstream_errors_total{") {
				t.Errorf("counted as upstream error:\n%s", grep(out, "gateway_upstream_errors_total{"))
			}
		})
	}
}

// trickleReader is a client that sends one byte every 20 ms.
type trickleReader struct{ n int }

func (r *trickleReader) Read(p []byte) (int, error) {
	if r.n <= 0 {
		return 0, io.EOF
	}
	time.Sleep(20 * time.Millisecond)
	r.n--
	p[0] = 'x'
	return 1, nil
}

// bodyUpstream reads the body the way http.Transport's write loop does: in its own goroutine and, when
// the attempt ends, it waits for that read to return before failing. read=false never reads it;
// answer=false reads it all and then never answers.
// stallingUpstream reads the first bytes of the body and then stops reading, without answering: the
// transport stays blocked on the body until the attempt ends (S-41).
type stallingUpstream struct{}

func (stallingUpstream) RoundTrip(req *http.Request) (*http.Response, error) {
	traceConn(req)
	if req.Body != nil {
		_, _ = req.Body.Read(make([]byte, 1))
	}
	<-req.Context().Done()
	return nil, req.Context().Err()
}

type bodyUpstream struct{ read, answer bool }

func (u bodyUpstream) RoundTrip(req *http.Request) (*http.Response, error) {
	if u.read {
		traceConn(req)
	} else {
		askConn(req) // a body never read is a connection that never came (B-40)
	}
	done := make(chan error, 1)
	switch {
	case u.read && req.Body == nil: // ReverseProxy drops an empty body
		done <- io.EOF
	case u.read:
		go func() {
			buf := make([]byte, 512)
			for req.Context().Err() == nil {
				if _, err := req.Body.Read(buf); err != nil {
					done <- err
					return
				}
			}
			done <- req.Context().Err()
		}()
	}
	select {
	case err := <-done:
		if !errors.Is(err, io.EOF) {
			return nil, err
		}
		if u.answer {
			return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: http.NoBody, Request: req}, nil
		}
		<-req.Context().Done()
	case <-req.Context().Done():
		if u.read {
			return nil, <-done // the read's own end: an error, or the context's
		}
	}
	return nil, req.Context().Err()
}

func TestCA_14_5_SlowClientBodyIsNotAFailure(t *testing.T) {
	// B-27: the request's time running out while the upstream waits for the client's body says nothing
	// about the upstream; since C-12 timeout_ms starts once the body is sent, so a body slower than it
	// passes. A slow upstream with the whole body still fails (RN-11), and so does a transport that never
	// starts the body, since it never connected (B-40); one that stops reading it midway has no headers
	// timer, and the deadline that cuts it has no result (S-41).
	ws := func(r *http.Request) { r.Header.Set("Upgrade", "websocket"); r.Header.Set("Connection", "Upgrade") }
	trickle := func() io.Reader { return &trickleReader{n: 100} } // 2 s, past every timeout below
	full := func() io.Reader { return strings.NewReader("whole body") }
	cases := []struct {
		name     string
		up       http.RoundTripper
		body     func() io.Reader
		timeout  int           // timeout_ms
		deadline time.Duration // REQUEST_DEADLINE_MS
		upgrade  bool
		code     int
		state    resilience.State
	}{
		{"trickle past the attempt timeout", bodyUpstream{true, true}, trickle, 100, time.Minute, false, http.StatusOK, resilience.Closed},
		{"trickle past the request deadline", bodyUpstream{true, true}, trickle, 10_000, 100 * time.Millisecond, false, http.StatusRequestTimeout, resilience.Closed},
		{"websocket handshake with a trickling body", bodyUpstream{true, true}, trickle, 100, time.Minute, true, http.StatusOK, resilience.Closed},
		{"websocket handshake with a cut body", bodyUpstream{true, true}, func() io.Reader { return &cutReader{n: 3} }, 100, time.Minute, true, http.StatusBadRequest, resilience.Closed},
		{"upstream that never answers", bodyUpstream{true, false}, full, 100, time.Minute, false, http.StatusBadGateway, resilience.Open},
		{"transport that never starts the body", bodyUpstream{false, false}, full, 100, time.Minute, false, http.StatusBadGateway, resilience.Open},
		{"upstream that stops reading the body", stallingUpstream{}, full, 100, time.Second, false, http.StatusGatewayTimeout, resilience.Closed},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				route := cbRoute("a", 0)
				route.TimeoutMS = c.timeout
				opts := Options{
					Upstream: c.up, RequestDeadline: c.deadline, Metrics: obs.NewMetrics(nil),
					Breakers: resilience.NewBreakers(time.Now), Ejector: resilience.NewEjector(time.Now),
				}
				h, logs := newHandlerOpts(t, opts, route)
				for i := range 2 * route.CBMaxFailures {
					w := do(h, "POST", "/a", func(r *http.Request) {
						r.Body, r.ContentLength = io.NopCloser(c.body()), -1
						if c.upgrade {
							r.Method = http.MethodGet
							ws(r)
						}
					})
					if want := c.code; w.Code != want && (c.state == resilience.Closed || i < route.CBMaxFailures) {
						t.Fatalf("request %d: status %d %q, want %d", i, w.Code, w.Body.String(), want)
					}
				}
				if s := opts.Breakers.State("s1"); s != c.state {
					t.Errorf("breaker %v, want %v", s, c.state)
				}
				if c.state == resilience.Closed && c.code < http.StatusInternalServerError { // the client's, or a success
					if opts.Ejector.Ejected("http://up") {
						t.Error("instance ejected")
					}
					if out := scrape(t, opts.Metrics); strings.Contains(out, "gateway_upstream_errors_total{") {
						t.Errorf("counted as upstream error:\n%s", grep(out, "gateway_upstream_errors_total{"))
					}
					if strings.Contains(logs.String(), `"level":"ERROR"`) {
						t.Errorf("logged as an error:\n%s", logs)
					}
				}
			})
		})
	}
}

// upstreamCalls counts the requests that reach it by method; it reads a POST's body as it comes and
// answers 200, and holds any other request until its context ends.
type upstreamCalls struct{ posts, others *atomic.Int32 }

func (u upstreamCalls) RoundTrip(req *http.Request) (*http.Response, error) {
	traceConn(req)
	if req.Method != http.MethodPost {
		u.others.Add(1)
		<-req.Context().Done()
		return nil, req.Context().Err()
	}
	u.posts.Add(1)
	_, _ = io.Copy(io.Discard, req.Body)
	return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody, Header: http.Header{}, Request: req}, nil
}

// postsUpstream answers 200 to every request; it counts the POSTs and keeps the last one's body.
type postsUpstream struct {
	posts *atomic.Int32
	body  *string
}

func (u postsUpstream) RoundTrip(req *http.Request) (*http.Response, error) {
	traceConn(req)
	if req.Method == http.MethodPost {
		u.posts.Add(1)
		b, _ := io.ReadAll(req.Body)
		*u.body = string(b)
	}
	return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody, Header: http.Header{}, Request: req}, nil
}

// blockedBody is a client body that sends nothing until release closes, and then data.
type blockedBody struct {
	release chan struct{}
	data    string
}

func (b *blockedBody) Read(p []byte) (int, error) {
	<-b.release
	if b.data == "" {
		return 0, io.EOF
	}
	n := copy(p, b.data)
	b.data = b.data[n:]
	return n, nil
}

func TestCA_14_2_AbandonedRequestDoesNotFreeAProbeStillInFlight(t *testing.T) {
	// B-33 (H-79): a request that took over the probe and whose client went away freed the slot although
	// the probe was still at the upstream, so the next one probed too. Now no other request takes the probe
	// over, its client going away frees nothing, and only the probe's own end frees the slot.
	synctest.Test(t, func(t *testing.T) {
		var posts, others atomic.Int32
		opts := Options{
			Upstream: upstreamCalls{&posts, &others}, RequestDeadline: time.Minute, Metrics: obs.NewMetrics(nil),
			Breakers: resilience.NewBreakers(time.Now), Ejector: resilience.NewEjector(time.Now),
		}
		route := cbRoute("a", 0)
		route.TimeoutMS = 50_000
		h, _ := newHandlerOpts(t, opts, route)
		_, done, _ := opts.Breakers.Allow("s1", resilience.BreakerParams{MaxFailures: 1, Cooldown: time.Hour})
		done(resilience.Failure)
		time.Sleep(31 * time.Second) // past cb_cooldown_seconds
		probeCtx, endProbe := context.WithCancel(context.Background())
		go h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(probeCtx, http.MethodGet, "/a", nil))
		synctest.Wait() // the GET probes and the upstream holds it
		codes := make(chan int, 40)
		for range 20 {
			go func() {
				codes <- do(h, "POST", "/a", func(r *http.Request) { r.Body, r.ContentLength = io.NopCloser(strings.NewReader("whole body")), 10 }).Code
			}()
			synctest.Wait()
			ctx, cancel := context.WithCancel(context.Background())
			go func() {
				w := httptest.NewRecorder()
				h.ServeHTTP(w, httptest.NewRequestWithContext(ctx, http.MethodGet, "/a", nil))
				codes <- w.Code
			}()
			synctest.Wait()
			cancel() // the GET's client goes away
			synctest.Wait()
		}
		got := map[int]int{}
		for range 40 {
			got[<-codes]++
		}
		if p, o := posts.Load(), others.Load(); p != 0 || o != 1 || got[http.StatusServiceUnavailable] != 40 {
			t.Errorf("half-open: %d POST and %d GET at the upstream, statuses %v; want only the probe and 40 × 503", p, o, got)
		}
		endProbe() // the probe's client goes away: its slot is free
		synctest.Wait()
		if w := do(h, "POST", "/a", func(r *http.Request) { r.Body, r.ContentLength = io.NopCloser(strings.NewReader("whole body")), 10 }); w.Code != http.StatusOK {
			t.Errorf("POST after the probe ended: %d %q", w.Code, w.Body.String())
		}
	})
}

// hungUpstream never reads the body nor answers until the attempt ends, like a host that does not accept
// the connection; calls counts the requests that reached it.
type hungUpstream struct{ calls *atomic.Int32 }

func (u hungUpstream) RoundTrip(req *http.Request) (*http.Response, error) {
	askConn(req)
	u.calls.Add(1)
	<-req.Context().Done()
	return nil, req.Context().Err()
}

func TestCA_14_2_HalfOpenLetsOneRequestWithBodyThrough(t *testing.T) {
	// B-32 (H-69): a probe whose body the transport has not read yet (dial, upstream that does not read)
	// counted as waiting for its client, so every concurrent POST took over and reached the upstream.
	synctest.Test(t, func(t *testing.T) {
		var calls atomic.Int32
		opts := Options{
			Upstream: hungUpstream{&calls}, RequestDeadline: time.Minute, Metrics: obs.NewMetrics(nil),
			Breakers: resilience.NewBreakers(time.Now), Ejector: resilience.NewEjector(time.Now),
		}
		h, _ := newHandlerOpts(t, opts, cbRoute("a", 0))
		_, done, _ := opts.Breakers.Allow("s1", resilience.BreakerParams{MaxFailures: 1, Cooldown: time.Hour})
		done(resilience.Failure)
		time.Sleep(31 * time.Second) // past cb_cooldown_seconds
		codes := make(chan int, 50)
		for i := range 50 {
			method := "POST"
			if i == 49 {
				method = "GET" // nor does a request without body take the probe over (B-33)
			}
			go func() {
				codes <- do(h, method, "/a", func(r *http.Request) {
					if method == "POST" {
						r.Body, r.ContentLength = io.NopCloser(strings.NewReader("whole body")), 10
					}
				}).Code
			}()
			synctest.Wait()
		}
		if n := calls.Load(); n != 1 {
			t.Errorf("%d requests reached the upstream while half-open, want 1", n)
		}
		got := map[int]int{}
		for range 50 {
			got[<-codes]++
		}
		if got[http.StatusServiceUnavailable] != 49 {
			t.Errorf("statuses %v, want 49 × 503", got)
		}
	})
}

func TestCA_14_5_UpstreamFailingWithoutReadingTheBodyStillCounts(t *testing.T) {
	// T-82 (H-53): B-23 must not blame the client for a body the upstream never read: a 503 is a failure.
	synctest.Test(t, func(t *testing.T) {
		e := breakerHandler(t, &fakeUpstream{answer: always(503)}, Options{}, cbRoute("a", 0))
		for range 5 {
			do(e.h, "POST", "/a", func(r *http.Request) { r.Body, r.ContentLength = io.NopCloser(strings.NewReader("unread")), 6 })
		}
		if s := e.breakers.State("s1"); s != resilience.Open {
			t.Fatalf("breaker %v after 5 answers 503", s)
		}
	})
}

// timeoutReader fails like the server's ReadTimeout on the client's connection: a net.Error with Timeout().
type timeoutReader struct{}

func (timeoutReader) Read([]byte) (int, error) { return 0, timeoutErr{} }

type timeoutErr struct{}

func (timeoutErr) Error() string   { return "i/o timeout" }
func (timeoutErr) Timeout() bool   { return true }
func (timeoutErr) Temporary() bool { return true }

func TestCA_14_5_ClientReadTimeoutIs408(t *testing.T) {
	// T-82 (H-63): the ReadTimeout of the public server on the client's body is a 408, not a failure.
	synctest.Test(t, func(t *testing.T) {
		route := cbRoute("a", 0)
		opts := Options{
			Upstream: bodyUpstream{true, true}, RequestDeadline: time.Minute, Metrics: obs.NewMetrics(nil),
			Breakers: resilience.NewBreakers(time.Now), Ejector: resilience.NewEjector(time.Now),
		}
		h, _ := newHandlerOpts(t, opts, route)
		for range 2 * route.CBMaxFailures {
			w := do(h, "POST", "/a", func(r *http.Request) { r.Body, r.ContentLength = io.NopCloser(timeoutReader{}), -1 })
			if w.Code != http.StatusRequestTimeout {
				t.Fatalf("status %d %q, want 408", w.Code, w.Body.String())
			}
		}
		if s := opts.Breakers.State("s1"); s != resilience.Closed {
			t.Errorf("breaker %v", s)
		}
	})
}

func TestCA_14_5_TrickleWhileBufferingForARetryIs408(t *testing.T) {
	// T-87 (H-66): a known body ≤ 1 MB is read whole before the first attempt; if it trickles past the
	// request deadline the client is blamed too: 408, not 504, and nothing counts against the upstream.
	synctest.Test(t, func(t *testing.T) {
		route := cbRoute("a", 2)
		opts := Options{
			Upstream: bodyUpstream{true, true}, RequestDeadline: 100 * time.Millisecond, Metrics: obs.NewMetrics(nil),
			Breakers: resilience.NewBreakers(time.Now), Ejector: resilience.NewEjector(time.Now),
		}
		h, _ := newHandlerOpts(t, opts, route)
		for range 2 * route.CBMaxFailures {
			w := do(h, "POST", "/a", func(r *http.Request) { r.Body, r.ContentLength = io.NopCloser(&trickleReader{n: 100}), 100 })
			if w.Code != http.StatusRequestTimeout {
				t.Fatalf("status %d %q, want 408", w.Code, w.Body.String())
			}
		}
		if s := opts.Breakers.State("s1"); s != resilience.Closed {
			t.Errorf("breaker %v", s)
		}
		if out := scrape(t, opts.Metrics); strings.Contains(out, "gateway_upstream_errors_total{") {
			t.Errorf("counted as upstream error:\n%s", grep(out, "gateway_upstream_errors_total{"))
		}
	})
}

func TestCA_14_5_UpstreamHungAfterATrickleFails(t *testing.T) {
	// T-87 (H-66) fixed that a trickling upload blamed the client even if the upstream would never have
	// answered. Since C-12 timeout_ms starts once the body is sent: an upstream that then sends no
	// headers within it fails.
	synctest.Test(t, func(t *testing.T) {
		route := cbRoute("a", 0)
		route.TimeoutMS = 100
		opts := Options{
			Upstream: bodyUpstream{true, false}, RequestDeadline: time.Minute, Metrics: obs.NewMetrics(nil),
			Breakers: resilience.NewBreakers(time.Now), Ejector: resilience.NewEjector(time.Now),
		}
		h, _ := newHandlerOpts(t, opts, route)
		for i := range route.CBMaxFailures {
			start := time.Now()
			w := do(h, "POST", "/a", func(r *http.Request) { r.Body, r.ContentLength = io.NopCloser(&trickleReader{n: 100}), -1 })
			if w.Code != http.StatusBadGateway || time.Since(start) != 2100*time.Millisecond {
				t.Fatalf("request %d: %d after %v, want 502 one timeout_ms after the 2 s body", i+1, w.Code, time.Since(start))
			}
		}
		if s := opts.Breakers.State("s1"); s != resilience.Open {
			t.Errorf("breaker %v, want Open", s)
		}
	})
}

func TestCA_14_5_StallBetweenTwoReadsBlamesTheClient(t *testing.T) {
	// The deadline can fire right between two reads of a trickling body, when no read is in progress:
	// it ran 504 or 502 in CI about once in 30 runs. Only a read long past, or an ended body, is not waiting.
	synctest.Test(t, func(t *testing.T) {
		b := &clientBody{ReadCloser: io.NopCloser(&trickleReader{n: 2})}
		buf := make([]byte, 1)
		if _, err := b.Read(buf); err != nil {
			t.Fatal(err)
		}
		if !b.waiting() {
			t.Fatal("right after a read the body is still being read")
		}
		time.Sleep(readGap)
		if b.waiting() {
			t.Fatal("a read long past says nothing: the upstream may have stopped reading")
		}
		for {
			if _, err := b.Read(buf); err != nil {
				break
			}
		}
		if b.waiting() {
			t.Fatal("an ended body is not waited for")
		}
	})
}
