package gateway

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/deivi/api-gateway/internal/obs"
	"github.com/deivi/api-gateway/internal/resilience"
)

// C-12: only what the upstream is to blame for fails the breaker. timeout_ms runs from the end of the
// body to the response headers (CA-13.7), and a deadline that runs out is a failure only after an
// attempt of the same request already failed (HU-14, RN-11).

// lateBody sends one byte after d, then ends: a client that finishes its body when it chooses.
type lateBody struct {
	d    time.Duration
	sent bool
}

func (b *lateBody) Read(p []byte) (int, error) {
	if b.sent {
		return 0, io.EOF
	}
	time.Sleep(b.d)
	b.sent = true
	p[0] = 'x'
	return 1, nil
}

// readingUpstream reads the whole body, then answers 200 after d (a healthy upstream), or blocks when
// d is negative; it fails when the attempt ends first.
type readingUpstream struct{ d time.Duration }

func (u readingUpstream) RoundTrip(req *http.Request) (*http.Response, error) {
	traceConn(req)
	if req.Body != nil {
		if _, err := io.ReadAll(req.Body); err != nil {
			return nil, err
		}
	}
	var after <-chan time.Time
	if u.d >= 0 {
		after = time.After(u.d)
	}
	select {
	case <-after:
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: http.NoBody, Request: req}, nil
	case <-req.Context().Done():
		return nil, req.Context().Err()
	}
}

func faultHandler(t *testing.T, up http.RoundTripper, deadline time.Duration, retries, timeoutMS int) (http.Handler, *resilience.Breakers) {
	t.Helper()
	route := cbRoute("a", retries)
	route.TimeoutMS = timeoutMS
	opts := Options{
		Upstream: up, RequestDeadline: deadline, Metrics: obs.NewMetrics(nil),
		Breakers: resilience.NewBreakers(time.Now), Ejector: resilience.NewEjector(time.Now),
	}
	h, _ := newHandlerOpts(t, opts, route)
	return h, opts.Breakers
}

func TestC12_BodyEndingJustBeforeTheTimeoutIsNoFailure(t *testing.T) {
	// H-100: a body that ends 5 ms before timeout_ms leaves the upstream its whole timeout_ms.
	synctest.Test(t, func(t *testing.T) {
		h, b := faultHandler(t, readingUpstream{20 * time.Millisecond}, 0, 0, 0)
		for i := range 5 { // cbRoute opens after 5 failures
			if w := do(h, "POST", "/a", withBody(&lateBody{d: 4995 * time.Millisecond}, -1)); w.Code != http.StatusOK {
				t.Fatalf("request %d: %d, want the healthy upstream's 200", i+1, w.Code)
			}
		}
		if s := b.State("s1"); s != resilience.Closed {
			t.Fatalf("breaker %v with a healthy upstream", s)
		}
	})
}

func TestC12_BodyEndingJustBeforeTheDeadlineHasNoResult(t *testing.T) {
	// The deadline runs out while the healthy upstream answers a body that ended 5 ms before it: 504, but
	// no attempt of the request failed, so the breaker counts nothing, closed or half-open.
	for _, half := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			h, b := faultHandler(t, readingUpstream{20 * time.Millisecond}, 0, 0, 0)
			if half {
				open(t, b, true)
			}
			for i := range 5 {
				if w := do(h, "POST", "/a", withBody(&lateBody{d: 14995 * time.Millisecond}, -1)); w.Code != http.StatusGatewayTimeout {
					t.Fatalf("half-open %v, request %d: %d, want 504", half, i+1, w.Code)
				}
			}
			want := resilience.Closed
			if half {
				want = resilience.HalfOpen
			}
			if s := b.State("s1"); s != want {
				t.Fatalf("breaker %v, want %v: the deadline, not the upstream, ended them", s, want)
			}
		})
	}
}

func TestC12_TimeoutRunsFromTheEndOfTheBody(t *testing.T) {
	// A body slower than timeout_ms is no failure; an upstream that then sends no headers within
	// timeout_ms is one, and 5 of them open the circuit.
	synctest.Test(t, func(t *testing.T) {
		h, b := faultHandler(t, readingUpstream{-1}, 60*time.Second, 0, 1000)
		for i := range 5 {
			start := time.Now()
			w := do(h, "POST", "/a", withBody(&lateBody{d: 3 * time.Second}, -1))
			if w.Code != http.StatusBadGateway || time.Since(start) != 4*time.Second {
				t.Fatalf("request %d: %d after %v, want 502 one timeout_ms after the body", i+1, w.Code, time.Since(start))
			}
		}
		if s := b.State("s1"); s != resilience.Open {
			t.Fatalf("breaker %v after 5 header timeouts, want Open", s)
		}
	})
}

func TestC12_HangingUpstreamOpensWithTheDefaults(t *testing.T) {
	// retry_count 2, timeout_ms 5 s and a 15 s deadline: two attempts time out and the deadline cuts the
	// third; after those failures the 504 is one too.
	synctest.Test(t, func(t *testing.T) {
		h, b := faultHandler(t, readingUpstream{-1}, 0, 2, 0)
		for i := range 5 {
			if w := do(h, "GET", "/a"); w.Code != http.StatusGatewayTimeout {
				t.Fatalf("request %d: %d, want 504", i+1, w.Code)
			}
		}
		if s := b.State("s1"); s != resilience.Open {
			t.Fatalf("breaker %v, want Open: a hanging upstream must open the circuit", s)
		}
	})
}

func TestC12_DeadlineOnASingleAttemptHasNoResult(t *testing.T) {
	// timeout_ms longer than the deadline: the deadline cuts the only attempt, which had not failed yet.
	synctest.Test(t, func(t *testing.T) {
		h, b := faultHandler(t, readingUpstream{-1}, time.Second, 0, 60_000)
		for i := range 5 {
			if w := do(h, "GET", "/a"); w.Code != http.StatusGatewayTimeout {
				t.Fatalf("request %d: %d, want 504", i+1, w.Code)
			}
		}
		if s := b.State("s1"); s != resilience.Closed {
			t.Fatalf("breaker %v, want Closed (S-41)", s)
		}
	})
}

// slowBodyUpstream answers 200 at once with a body that takes d to arrive, cut if the attempt ends.
type slowBodyUpstream struct{ d time.Duration }

func (u slowBodyUpstream) RoundTrip(req *http.Request) (*http.Response, error) {
	traceConn(req)
	return &http.Response{
		StatusCode: http.StatusOK, Header: http.Header{}, Request: req,
		Body: io.NopCloser(&ctxBody{req: req, d: u.d}),
	}, nil
}

// ctxBody sends "x" after d unless the attempt's context ends first.
type ctxBody struct {
	req  *http.Request
	d    time.Duration
	sent bool
}

func (b *ctxBody) Read(p []byte) (int, error) {
	if b.sent {
		return 0, io.EOF
	}
	select {
	case <-time.After(b.d):
	case <-b.req.Context().Done():
		return 0, b.req.Context().Err()
	}
	b.sent = true
	p[0] = 'x'
	return 1, nil
}

func TestC12_TimeoutEndsAtTheResponseHeaders(t *testing.T) {
	// timeout_ms no longer covers reading the answer: a body slower than it arrives whole (CA-13.7).
	synctest.Test(t, func(t *testing.T) {
		h, _ := faultHandler(t, slowBodyUpstream{2 * time.Second}, 0, 0, 1000)
		if w := do(h, "GET", "/a"); w.Code != http.StatusOK || !strings.HasPrefix(w.Body.String(), "x") {
			t.Fatalf("%d %q, want 200 with the whole slow body", w.Code, w.Body.String())
		}
	})
}
