package gateway

import (
	"bufio"
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/deivi/api-gateway/internal/obs"
	"github.com/deivi/api-gateway/internal/ratelimit"
	"github.com/deivi/api-gateway/internal/resilience"
)

// The table of HU-14 (C-10) as the client sees it, one test per row; internal/resilience/table_test.go
// has the transitions themselves, T13 included. The route's service opens after 5 failures and has a
// 30 s cooldown (cbRoute); open(…) opens it with one failure and an hour of cooldown instead.

// open opens the breaker of s1 as a failure of an earlier request; past moves the clock past its cooldown.
func open(t *testing.T, b *resilience.Breakers, past bool) {
	t.Helper()
	_, done, err := b.Allow("s1", resilience.BreakerParams{MaxFailures: 1, Cooldown: 30 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	done(resilience.Failure)
	if past {
		time.Sleep(30 * time.Second)
	}
}

// countingBody counts its reads; it sends data once release closes (never, if release is nil).
type countingBody struct {
	reads   atomic.Int32
	release chan struct{}
	data    string
}

func (b *countingBody) Read(p []byte) (int, error) {
	b.reads.Add(1)
	if b.release != nil {
		<-b.release
	} else {
		select {} // a client that never sends its body
	}
	if b.data == "" {
		return 0, io.EOF
	}
	n := copy(p, b.data)
	b.data = b.data[n:]
	return n, nil
}

// withBody sets a body of the given length: -1 is chunked.
func withBody(body io.Reader, length int64) func(*http.Request) {
	return func(r *http.Request) { r.Body, r.ContentLength = io.NopCloser(body), length }
}

func TestC10_T01_ClosedLetsTheRequestThroughWithRetries(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		e := breakerHandler(t, &fakeUpstream{answer: func(n int) int { return []int{503, 200}[n] }}, Options{}, cbRoute("a", 2))
		w := do(e.h, "PUT", "/a", withBody(strings.NewReader("0123456789"), 10))
		if w.Code != http.StatusOK || e.f.attempts() != 2 || string(e.f.bodies[len(e.f.bodies)-1]) != "0123456789" {
			t.Fatalf("%d after %d attempts; want 200 on the retry with the whole body", w.Code, e.f.attempts())
		}
	})
}

func TestC10_T02_ClosedSuccessResetsTheCounter(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		e := breakerHandler(t, &fakeUpstream{answer: func(n int) int {
			if n == 4 {
				return 404 // < 500 is a success
			}
			return 500
		}}, Options{}, cbRoute("a", 0))
		for range 9 {
			do(e.h, "GET", "/a")
		}
		if s := e.breakers.State("s1"); s != resilience.Closed {
			t.Fatalf("breaker %v after 4 failures, a 404 and 4 failures", s)
		}
	})
}

func TestC10_T03_ClosedFailureBelowTheLimitStillCalls(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		e := breakerHandler(t, &fakeUpstream{answer: always(500)}, Options{}, cbRoute("a", 0))
		for i := range 4 {
			if w := do(e.h, "GET", "/a"); w.Code != http.StatusInternalServerError {
				t.Fatalf("request %d: %d, want the upstream's 500", i+1, w.Code)
			}
		}
		if s := e.breakers.State("s1"); s != resilience.Closed || e.f.attempts() != 4 {
			t.Fatalf("breaker %v after 4 failures, %d calls", s, e.f.attempts())
		}
	})
}

func TestC10_T04_ClosedFailureAtTheLimitOpens(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		e := breakerHandler(t, &fakeUpstream{answer: always(500)}, Options{}, cbRoute("a", 0))
		for range 5 {
			do(e.h, "GET", "/a")
		}
		if s := e.breakers.State("s1"); s != resilience.Open {
			t.Fatalf("breaker %v after 5 failures", s)
		}
	})
}

func TestC10_T05_ClosedWithoutResultChangesNothing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		e := breakerHandler(t, &fakeUpstream{answer: always(500)}, Options{}, cbRoute("a", 0))
		for range 4 {
			do(e.h, "GET", "/a")
		}
		for range 3 { // the client's body fails: 400, no result
			if w := do(e.h, "POST", "/a", withBody(&cutReader{n: 3}, 8)); w.Code != http.StatusBadRequest {
				t.Fatalf("cut body: %d, want 400", w.Code)
			}
		}
		if s := e.breakers.State("s1"); s != resilience.Closed {
			t.Fatalf("breaker %v: a request without result counted", s)
		}
	})
}

func TestC10_T06_OpenWithinTheCooldownRefusesBeforeTheBody(t *testing.T) {
	// H-96: the 503 does not wait for a body the client never sends, and the body is not read.
	synctest.Test(t, func(t *testing.T) {
		e := breakerHandler(t, &fakeUpstream{answer: always(200)}, Options{}, cbRoute("a", 0))
		open(t, e.breakers, false)
		time.Sleep(29 * time.Second)
		for _, length := range []int64{10, -1} {
			body := &countingBody{}
			w := do(e.h, "POST", "/a", withBody(body, length))
			if w.Code != http.StatusServiceUnavailable || strings.TrimSpace(w.Body.String()) != "service unavailable" || body.reads.Load() != 0 || e.f.attempts() != 0 {
				t.Fatalf("length %d: %d %q, %d reads of the body, %d calls; want 503 without reading it", length, w.Code, w.Body.String(), body.reads.Load(), e.f.attempts())
			}
		}
	})
}

func TestC10_T07_OpenPastTheCooldownAnyRequestProbes(t *testing.T) {
	// H-95: a chunked body or one over 1 MB probes too, and closes the circuit.
	big := strings.Repeat("x", retryBodyMaxBytes+1)
	for _, c := range []struct {
		name   string
		method string
		mutate func(*http.Request)
		body   string
	}{
		{"chunked", "POST", withBody(strings.NewReader("chunked body"), -1), "chunked body"},
		{"1 MB + 1", "POST", withBody(strings.NewReader(big), int64(len(big))), big},
		{"without body", "GET", func(*http.Request) {}, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				e := breakerHandler(t, &fakeUpstream{answer: always(200)}, Options{}, cbRoute("a", 2))
				open(t, e.breakers, true)
				w := do(e.h, c.method, "/a", c.mutate)
				if w.Code != http.StatusOK || e.f.attempts() != 1 {
					t.Fatalf("%d %q after %d calls; want the probe's 200", w.Code, w.Body.String(), e.f.attempts())
				}
				if string(e.f.bodies[0]) != c.body {
					t.Fatalf("upstream body of %d bytes, want the whole %d", len(e.f.bodies[0]), len(c.body))
				}
				if s := e.breakers.State("s1"); s != resilience.Closed {
					t.Fatalf("breaker %v after the probe answered 200", s)
				}
			})
		})
	}
}

func TestC10_T08_HalfOpenWithAFreeSlotProbes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		e := breakerHandler(t, &fakeUpstream{answer: always(200)}, Options{}, cbRoute("a", 0))
		open(t, e.breakers, true)
		ctx, leave := context.WithCancel(context.Background())
		leave() // the first probe's client has gone: no result, its slot is free (T12)
		e.h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(ctx, http.MethodGet, "/a", nil))
		if s := e.breakers.State("s1"); s != resilience.HalfOpen {
			t.Fatalf("breaker %v after a probe without result", s)
		}
		if w := do(e.h, "POST", "/a", withBody(strings.NewReader("body"), -1)); w.Code != http.StatusOK {
			t.Fatalf("next request: %d, want it to probe", w.Code)
		}
	})
}

func TestC10_T09_HalfOpenWithTheSlotTakenRefusesBeforeTheBody(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var calls atomic.Int32
		opts := Options{
			Upstream: hungUpstream{&calls}, RequestDeadline: time.Minute, Metrics: obs.NewMetrics(nil),
			Breakers: resilience.NewBreakers(time.Now), Ejector: resilience.NewEjector(time.Now),
		}
		h, _ := newHandlerOpts(t, opts, cbRoute("a", 0))
		open(t, opts.Breakers, true)
		ctx, endProbe := context.WithCancel(context.Background())
		defer func() { endProbe(); synctest.Wait() }()
		go h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(ctx, http.MethodGet, "/a", nil))
		synctest.Wait() // the probe waits at the upstream
		for _, length := range []int64{10, -1, retryBodyMaxBytes + 1} {
			body := &countingBody{}
			if w := do(h, "POST", "/a", withBody(body, length)); w.Code != http.StatusServiceUnavailable || body.reads.Load() != 0 {
				t.Fatalf("length %d: %d with %d reads of the body; want 503 without reading it", length, w.Code, body.reads.Load())
			}
		}
		if n := calls.Load(); n != 1 {
			t.Fatalf("%d requests at the upstream, want only the probe", n)
		}
	})
}

func TestC10_T10_ProbeBelow500Closes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		e := breakerHandler(t, &fakeUpstream{answer: always(404)}, Options{}, cbRoute("a", 0))
		open(t, e.breakers, true)
		if w := do(e.h, "GET", "/a"); w.Code != http.StatusNotFound {
			t.Fatalf("probe: %d, want the upstream's 404", w.Code)
		}
		if s := e.breakers.State("s1"); s != resilience.Closed {
			t.Fatalf("breaker %v after the probe answered 404", s)
		}
	})
}

func TestC10_T11_ProbeFailureReopens(t *testing.T) {
	cases := []struct {
		name    string
		up      http.RoundTripper
		timeout int // timeout_ms
		want    int
	}{
		{"503, one attempt despite retry_count 2", &fakeUpstream{answer: always(503)}, 60_000, http.StatusBadGateway},
		{"network error", &fakeUpstream{answer: always(0)}, 60_000, http.StatusBadGateway},
		// A deadline that runs out first has no result (C-12): see T12.
		{"no headers within timeout_ms after the body", bodyUpstream{read: true, answer: false}, 100, http.StatusBadGateway},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				route := cbRoute("a", 2)
				route.TimeoutMS = c.timeout
				opts := Options{
					Upstream: c.up, RequestDeadline: time.Second, Metrics: obs.NewMetrics(nil),
					Breakers: resilience.NewBreakers(time.Now), Ejector: resilience.NewEjector(time.Now),
				}
				h, _ := newHandlerOpts(t, opts, route)
				open(t, opts.Breakers, true)
				w := do(h, "POST", "/a", withBody(strings.NewReader("0123456789"), 10))
				if w.Code != c.want {
					t.Fatalf("probe: %d %q, want %d", w.Code, w.Body.String(), c.want)
				}
				if f, ok := c.up.(*fakeUpstream); ok && f.attempts() != 1 {
					t.Fatalf("%d attempts, want 1: a probe is not retried", f.attempts())
				}
				if out := scrape(t, opts.Metrics); strings.Contains(out, "gateway_retries_total") {
					t.Fatalf("gateway_retries_total moved:\n%s", grep(out, "gateway_retries_total"))
				}
				if s := opts.Breakers.State("s1"); s != resilience.Open {
					t.Fatalf("breaker %v after the probe failed", s)
				}
				time.Sleep(29 * time.Second) // the cooldown starts again from the probe's failure
				if w := do(h, "GET", "/a"); w.Code != http.StatusServiceUnavailable {
					t.Fatalf("29 s after the failed probe: %d, want 503", w.Code)
				}
			})
		})
	}
}

func TestC10_T12_ProbeWithoutResultFreesItsSlot(t *testing.T) {
	t.Run("the client goes away", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			var calls atomic.Int32
			opts := Options{
				Upstream: hungUpstream{&calls}, RequestDeadline: time.Minute, Metrics: obs.NewMetrics(nil),
				Breakers: resilience.NewBreakers(time.Now), Ejector: resilience.NewEjector(time.Now),
			}
			h, _ := newHandlerOpts(t, opts, cbRoute("a", 0))
			open(t, opts.Breakers, true)
			ctx, leave := context.WithCancel(context.Background())
			go h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(ctx, http.MethodGet, "/a", nil))
			synctest.Wait()
			leave()
			synctest.Wait()
			ctx2, endProbe := context.WithCancel(context.Background())
			defer func() { endProbe(); synctest.Wait() }()
			go h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(ctx2, http.MethodGet, "/a", nil))
			synctest.Wait()
			if n, s := calls.Load(), opts.Breakers.State("s1"); n != 2 || s != resilience.HalfOpen {
				t.Fatalf("%d calls, breaker %v; want the next request to probe", n, s)
			}
		})
	})
	t.Run("the deadline runs out waiting for the headers, before any failure", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			route := cbRoute("a", 2)
			route.TimeoutMS = 60_000
			opts := Options{
				Upstream: bodyUpstream{read: true, answer: false}, RequestDeadline: time.Second, Metrics: obs.NewMetrics(nil),
				Breakers: resilience.NewBreakers(time.Now), Ejector: resilience.NewEjector(time.Now),
			}
			h, _ := newHandlerOpts(t, opts, route)
			open(t, opts.Breakers, true)
			if w := do(h, "POST", "/a", withBody(strings.NewReader("0123456789"), 10)); w.Code != http.StatusGatewayTimeout {
				t.Fatalf("probe: %d, want 504", w.Code)
			}
			if s := opts.Breakers.State("s1"); s != resilience.HalfOpen {
				t.Fatalf("breaker %v: the deadline, not the upstream, ended the probe (C-12)", s)
			}
		})
	})
	t.Run("the deadline runs out waiting for the body", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			opts := Options{
				Upstream: bodyUpstream{read: true, answer: true}, RequestDeadline: 100 * time.Millisecond, Metrics: obs.NewMetrics(nil),
				Breakers: resilience.NewBreakers(time.Now), Ejector: resilience.NewEjector(time.Now),
			}
			h, _ := newHandlerOpts(t, opts, cbRoute("a", 0))
			open(t, opts.Breakers, true)
			start := time.Now()
			if w := do(h, "POST", "/a", withBody(&trickleReader{n: 50}, 50)); w.Code != http.StatusRequestTimeout || time.Since(start) > 150*time.Millisecond {
				t.Fatalf("trickling probe: %d after %v, want 408 at the deadline", w.Code, time.Since(start))
			}
			if s := opts.Breakers.State("s1"); s != resilience.HalfOpen {
				t.Fatalf("breaker %v: a probe without result counted", s)
			}
			if w := do(h, "GET", "/a"); w.Code != http.StatusOK || opts.Breakers.State("s1") != resilience.Closed {
				t.Fatalf("next request: %d, breaker %v; want it to probe and close", w.Code, opts.Breakers.State("s1"))
			}
		})
	})
}

// slowLimiter takes d to answer and always allows: a stage of the pipeline before the proxy.
type slowLimiter struct{ d time.Duration }

func (l slowLimiter) Allow(context.Context, time.Time, string, ...ratelimit.Limit) (ratelimit.Decision, error) {
	time.Sleep(l.d)
	return ratelimit.Decision{Allowed: true}, nil
}

// slowUpstream answers 200 after d, or fails when the attempt ends first.
type slowUpstream struct{ d time.Duration }

func (u slowUpstream) RoundTrip(req *http.Request) (*http.Response, error) {
	traceConn(req)
	select {
	case <-time.After(u.d):
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: http.NoBody, Request: req}, nil
	case <-req.Context().Done():
		return nil, req.Context().Err()
	}
}

func TestCA_13_6_DeadlineRunsFromTheArrival(t *testing.T) {
	// C-10: a pipeline that takes 600 ms leaves the upstream 400 ms of a 1 s deadline.
	for _, c := range []struct {
		upstream time.Duration
		want     int
	}{{300 * time.Millisecond, http.StatusOK}, {500 * time.Millisecond, http.StatusGatewayTimeout}} {
		synctest.Test(t, func(t *testing.T) {
			route := cbRoute("a", 0)
			route.RateLimitRPM, route.TimeoutMS = 1000, 60_000
			opts := Options{
				Upstream: slowUpstream{c.upstream}, RequestDeadline: time.Second, RateLimiter: slowLimiter{600 * time.Millisecond},
				Metrics: obs.NewMetrics(nil), Breakers: resilience.NewBreakers(time.Now), Ejector: resilience.NewEjector(time.Now),
			}
			h, _ := newHandlerOpts(t, opts, route)
			start := time.Now()
			if w := do(h, "GET", "/a"); w.Code != c.want || time.Since(start) > time.Second {
				t.Fatalf("upstream taking %v: %d after %v, want %d within the deadline", c.upstream, w.Code, time.Since(start), c.want)
			}
		})
	}
}

func TestC10_T06_RealServerAnswersWithoutWaitingForTheBody(t *testing.T) {
	// net/http reads an unread body before answering, to reuse the connection: the 503 closes it instead.
	for _, header := range []string{"Content-Length: 10", "Transfer-Encoding: chunked"} {
		t.Run(header, func(t *testing.T) {
			e := breakerHandler(t, &fakeUpstream{answer: always(200)}, Options{}, cbRoute("a", 0))
			_, done, _ := e.breakers.Allow("s1", resilience.BreakerParams{MaxFailures: 1, Cooldown: time.Hour})
			done(resilience.Failure)
			returned := make(chan struct{})
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				e.h.ServeHTTP(w, r)
				close(returned)
			}))
			defer srv.Close()
			c, err := (&net.Dialer{}).DialContext(context.Background(), "tcp", srv.Listener.Addr().String())
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = c.Close() }()
			if _, err := c.Write([]byte("POST /a HTTP/1.1\r\nHost: x\r\n" + header + "\r\n\r\n01234")); err != nil {
				t.Fatal(err)
			}
			_ = c.SetReadDeadline(time.Now().Add(2 * time.Second))
			resp, err := http.ReadResponse(bufio.NewReader(c), nil)
			if err != nil {
				t.Fatalf("no answer while the body is missing: %v", err)
			}
			defer func() { _ = resp.Body.Close() }()
			if resp.StatusCode != http.StatusServiceUnavailable || !resp.Close {
				t.Fatalf("%d, close %v; want 503 closing the connection", resp.StatusCode, resp.Close)
			}
			if _, err := io.ReadAll(resp.Body); err != nil {
				t.Fatalf("reading the 503: %v", err)
			}
			select { // B-39: the handler, its log line and its metrics do not wait for the body either
			case <-returned:
			case <-time.After(time.Second):
				t.Fatal("the handler still reads the client's body after the 503")
			}
		})
	}
}

func TestCA_13_6_NoAttemptWhenNothingIsLeft(t *testing.T) {
	// B-38: a pipeline slower than the deadline leaves nothing for the upstream: 504 without an attempt,
	// and no result for the breaker (C-12), so a closed circuit stays closed and a probe frees its slot.
	for _, half := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			route := cbRoute("a", 0)
			route.RateLimitRPM = 1000
			opts := Options{RequestDeadline: time.Second, RateLimiter: slowLimiter{1100 * time.Millisecond}, Metrics: obs.NewMetrics(nil)}
			e := breakerHandler(t, &fakeUpstream{answer: always(200)}, opts, route)
			if half {
				open(t, e.breakers, true)
			}
			for i := range 5 { // cbRoute opens after 5 failures
				if w := do(e.h, "GET", "/a"); w.Code != http.StatusGatewayTimeout {
					t.Fatalf("half-open %v, request %d: %d, want 504", half, i+1, w.Code)
				}
			}
			if n := e.f.attempts(); n != 0 {
				t.Fatalf("half-open %v: %d attempts with no time left, want 0", half, n)
			}
			want := resilience.Closed
			if half {
				want = resilience.HalfOpen
			}
			if s := e.breakers.State("s1"); s != want {
				t.Fatalf("breaker %v, want %v: the deadline spent before the upstream has no result", s, want)
			}
		})
	}
}

// calledUpstream notes each call before the fake reads the body.
type calledUpstream struct {
	calls atomic.Int32
	*fakeUpstream
}

func (u *calledUpstream) RoundTrip(req *http.Request) (*http.Response, error) {
	u.calls.Add(1)
	return u.fakeUpstream.RoundTrip(req)
}

func TestC10_T07_ProbeStreamsAKnownBodyEvenWithRetries(t *testing.T) {
	// D-23: a probe never keeps its body, even one ≤ 1 MB on a route with retries; it calls the upstream
	// before the body is whole.
	synctest.Test(t, func(t *testing.T) {
		up := &calledUpstream{fakeUpstream: &fakeUpstream{answer: always(200)}}
		opts := Options{
			Upstream: up, Metrics: obs.NewMetrics(nil), Breakers: resilience.NewBreakers(time.Now), Ejector: resilience.NewEjector(time.Now),
		}
		h, _ := newHandlerOpts(t, opts, cbRoute("a", 2))
		open(t, opts.Breakers, true)
		body := &countingBody{release: make(chan struct{}), data: "0123456789"}
		done := make(chan int)
		go func() { done <- do(h, "POST", "/a", withBody(body, 10)).Code }()
		synctest.Wait()
		if up.calls.Load() != 1 {
			t.Fatalf("%d calls with the body still missing; want the probe to stream it", up.calls.Load())
		}
		close(body.release)
		if code := <-done; code != http.StatusOK {
			t.Fatalf("probe: %d, want 200", code)
		}
	})
}

func TestC10_T06_NoBodyKeepsTheConnection(t *testing.T) {
	// Only a request with a body unread closes the connection with its 503.
	e := breakerHandler(t, &fakeUpstream{answer: always(200)}, Options{}, cbRoute("a", 0))
	_, done, _ := e.breakers.Allow("s1", resilience.BreakerParams{MaxFailures: 1, Cooldown: time.Hour})
	done(resilience.Failure)
	srv := httptest.NewServer(e.h)
	defer srv.Close()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL+"/a", http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusServiceUnavailable || resp.Close {
		t.Fatalf("%d, close %v; want 503 keeping the connection", resp.StatusCode, resp.Close)
	}
}

func TestC10_T11_RefusedConnectionFailsTheProbeWithoutWaitingForTheBody(t *testing.T) {
	// B-39: net/http's transport closes the body when the dial fails, and the server's Close read the
	// client's body up to the ReadTimeout: the 502 came that late, and the probe ended without a result.
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	refused := "http://" + ln.Addr().String()
	_ = ln.Close()
	var now atomic.Int64
	now.Store(time.Now().UnixNano())
	opts := Options{
		Metrics: obs.NewMetrics(nil), Ejector: resilience.NewEjector(time.Now),
		Breakers: resilience.NewBreakers(func() time.Time { return time.Unix(0, now.Load()) }),
	}
	route := cbRoute("a", 0)
	route.UpstreamURL = refused
	h, _ := newHandlerOpts(t, opts, route)
	open := func() {
		_, done, err := opts.Breakers.Allow("s1", resilience.BreakerParams{MaxFailures: 1, Cooldown: 30 * time.Second})
		if err != nil {
			t.Fatal(err)
		}
		done(resilience.Failure)
		now.Add(int64(31 * time.Second))
	}
	open()
	srv := httptest.NewServer(h)
	defer srv.Close()
	c, err := (&net.Dialer{}).DialContext(context.Background(), "tcp", srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	if _, err := c.Write([]byte("POST /a HTTP/1.1\r\nHost: x\r\nTransfer-Encoding: chunked\r\n\r\n5\r\nhello\r\n")); err != nil {
		t.Fatal(err)
	}
	_ = c.SetReadDeadline(time.Now().Add(2 * time.Second))
	resp, err := http.ReadResponse(bufio.NewReader(c), nil)
	if err != nil {
		t.Fatalf("no answer while the body is missing: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusBadGateway {
		t.Fatalf("probe: %d, want 502", resp.StatusCode)
	}
	if s := opts.Breakers.State("s1"); s != resilience.Open {
		t.Fatalf("breaker %v after the probe failed to connect, want Open (T11)", s)
	}
}
