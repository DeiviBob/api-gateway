package gateway

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/deivi/api-gateway/internal/catalog"
	"github.com/deivi/api-gateway/internal/obs"
	"github.com/deivi/api-gateway/internal/resilience"
)

// fakeUpstream is a RoundTripper without sockets, so the waits can run under synctest.
// answer gets the attempt number (from 0) and returns a status, or 0 for a network error.
type fakeUpstream struct {
	mu     sync.Mutex
	at     []time.Time
	bodies [][]byte
	sent   bool // whether the request was written before failing (WroteHeaders)
	answer func(n int) int
	block  bool  // wait for the attempt's context to end
	noConn bool  // never gets a connection: the trace sees GetConn but no GotConn
	err    error // with noConn, what the transport fails with instead of a status
}

var errNetwork = &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("connection refused")}

// askConn tells the attempt's trace, as net/http does before anything can fail on the network, that a
// connection was asked for (B-42).
func askConn(req *http.Request) {
	if tr := httptrace.ContextClientTrace(req.Context()); tr != nil && tr.GetConn != nil {
		tr.GetConn(req.URL.Host)
	}
}

// traceConn is askConn and the connection got: an in-memory upstream is connected at once, so what
// fails from there is of the headers, not of connecting (B-43, B-47).
func traceConn(req *http.Request) {
	askConn(req)
	if tr := httptrace.ContextClientTrace(req.Context()); tr != nil && tr.GotConn != nil {
		tr.GotConn(httptrace.GotConnInfo{})
	}
}

func (f *fakeUpstream) RoundTrip(req *http.Request) (*http.Response, error) {
	if f.noConn {
		askConn(req)
		if f.err != nil {
			return nil, f.err
		}
	} else {
		traceConn(req)
	}
	f.mu.Lock()
	n := len(f.at)
	f.at = append(f.at, time.Now())
	var body []byte
	if req.Body != nil {
		body, _ = io.ReadAll(req.Body)
	}
	f.bodies = append(f.bodies, body)
	f.mu.Unlock()
	if f.block {
		<-req.Context().Done()
		return nil, req.Context().Err()
	}
	status := f.answer(n)
	if f.sent || status != 0 {
		if tr := httptrace.ContextClientTrace(req.Context()); tr != nil && tr.WroteHeaders != nil {
			tr.WroteHeaders()
		}
	}
	if status == 0 {
		return nil, errNetwork
	}
	return &http.Response{
		StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("from upstream")), Request: req,
	}, nil
}

func (f *fakeUpstream) attempts() int { f.mu.Lock(); defer f.mu.Unlock(); return len(f.at) }

func always(status int) func(int) int { return func(int) int { return status } }

func retryRoute(retries int) catalog.Route {
	return catalog.Route{ID: "r", ServiceID: "s1", ServiceName: "svc", PathPattern: "/r", UpstreamURL: "http://up", RetryCount: retries}
}

func retryHandler(t *testing.T, f *fakeUpstream, opts Options, routes ...catalog.Route) http.Handler {
	t.Helper()
	opts.Upstream = f
	h, _ := newHandlerOpts(t, opts, routes...)
	return h
}

func TestCA_13_1_ThreeAttemptsWithBackoff(t *testing.T) {
	for _, status := range []int{0, 502, 503, 504} {
		synctest.Test(t, func(t *testing.T) {
			f := &fakeUpstream{answer: always(status)}
			w := do(retryHandler(t, f, Options{}, retryRoute(2)), "GET", "/r")
			if w.Code != http.StatusBadGateway || f.attempts() != 3 {
				t.Fatalf("status %d: %d after %d attempts", status, w.Code, f.attempts())
			}
			if d1, d2 := f.at[1].Sub(f.at[0]), f.at[2].Sub(f.at[1]); d1 != 50*time.Millisecond || d2 != 100*time.Millisecond {
				t.Fatalf("waits %v, %v", d1, d2)
			}
		})
	}
}

func TestCA_13_2_OtherAnswersReturnedAsIs(t *testing.T) {
	for _, status := range []int{200, 302, 404, 500, 501, 505} {
		synctest.Test(t, func(t *testing.T) {
			f := &fakeUpstream{answer: always(status)}
			w := do(retryHandler(t, f, Options{}, retryRoute(2)), "GET", "/r")
			if w.Code != status || f.attempts() != 1 || w.Body.String() != "from upstream" {
				t.Fatalf("%d: got %d after %d attempts", status, w.Code, f.attempts())
			}
		})
	}
}

func TestCA_13_3_IdempotencyRules(t *testing.T) {
	cases := []struct {
		method string
		sent   bool
		status int
		want   int
	}{
		{"POST", true, 503, 1},   // failed after being sent
		{"POST", false, 0, 3},    // failed before sending
		{"PATCH", true, 0, 1},    // network error after sending
		{"GET", true, 503, 3},    // idempotent
		{"PUT", true, 0, 3},      // idempotent
		{"DELETE", true, 504, 3}, // idempotent
	}
	for _, c := range cases {
		synctest.Test(t, func(t *testing.T) {
			f := &fakeUpstream{answer: always(c.status), sent: c.sent}
			do(retryHandler(t, f, Options{}, retryRoute(2)), c.method, "/r")
			if f.attempts() != c.want {
				t.Fatalf("%s sent=%v status %d: %d attempts, want %d", c.method, c.sent, c.status, f.attempts(), c.want)
			}
		})
	}
}

func TestCA_13_3_And_13_10_UnknownLengthBodyHasOneAttempt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &fakeUpstream{answer: always(0)}
		h := retryHandler(t, f, Options{}, retryRoute(2))
		w := do(h, "PUT", "/r", func(r *http.Request) {
			r.Body, r.ContentLength = io.NopCloser(strings.NewReader("chunked")), -1
		})
		if w.Code != http.StatusBadGateway || f.attempts() != 1 || strings.TrimSpace(w.Body.String()) != "upstream unavailable" {
			t.Fatalf("%d %q after %d attempts", w.Code, w.Body.String(), f.attempts())
		}
	})
}

func TestCA_13_4_SameBodyOnEveryAttempt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		body := bytes.Repeat([]byte("y"), retryBodyMaxBytes) // exactly 1 MB: kept and resent
		f := &fakeUpstream{answer: func(n int) int { return []int{503, 0, 200}[n] }}
		w := do(retryHandler(t, f, Options{}, retryRoute(2)), "PUT", "/r", func(r *http.Request) {
			r.Body, r.ContentLength = io.NopCloser(bytes.NewReader(body)), int64(len(body))
		})
		if w.Code != http.StatusOK || f.attempts() != 3 {
			t.Fatalf("PUT: %d after %d attempts", w.Code, f.attempts())
		}
		want := sha256.Sum256(body)
		for i, b := range f.bodies {
			if sha256.Sum256(b) != want {
				t.Fatalf("attempt %d got %d bytes, not the same body", i+1, len(b))
			}
		}
	})
}

func TestCA_13_5_Exhausted(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &fakeUpstream{answer: always(503)}
		w := do(retryHandler(t, f, Options{}, retryRoute(0)), "GET", "/r")
		if w.Code != http.StatusBadGateway || strings.TrimSpace(w.Body.String()) != "upstream unavailable" || f.attempts() != 1 {
			t.Fatalf("%d %q after %d attempts", w.Code, w.Body.String(), f.attempts())
		}
	})
}

func TestCA_13_6_DeadlineCancelsAttempt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &fakeUpstream{block: true}
		start := time.Now()
		w := do(retryHandler(t, f, Options{RequestDeadline: time.Second}, retryRoute(2)), "GET", "/r")
		if w.Code != http.StatusGatewayTimeout || strings.TrimSpace(w.Body.String()) != "gateway timeout" {
			t.Fatalf("%d %q", w.Code, w.Body.String())
		}
		if took := time.Since(start); took != time.Second || f.attempts() != 1 {
			t.Fatalf("answered after %v, %d attempts", took, f.attempts())
		}
	})
}

func TestCA_13_6_NoAttemptWithoutTimeLeft(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &fakeUpstream{answer: always(503)}
		// Attempts at 0 and 50 ms; the 100 ms wait ends past the 120 ms deadline.
		w := do(retryHandler(t, f, Options{RequestDeadline: 120 * time.Millisecond}, retryRoute(5)), "GET", "/r")
		if w.Code != http.StatusGatewayTimeout || f.attempts() != 2 {
			t.Fatalf("%d after %d attempts", w.Code, f.attempts())
		}
	})
}

func TestCA_13_8_NoBudgetReturnsFirstResult(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		bu := resilience.NewBudgets(time.Now)
		for range 100 {
			bu.Request("s1")
		}
		for range 20 {
			bu.TryRetry("s1")
		}
		f := &fakeUpstream{answer: always(503)}
		w := do(retryHandler(t, f, Options{Budgets: bu}, retryRoute(2)), "GET", "/r")
		if w.Code != http.StatusServiceUnavailable || f.attempts() != 1 || w.Body.String() != "from upstream" {
			t.Fatalf("%d %q after %d attempts", w.Code, w.Body.String(), f.attempts())
		}
	})
}

// Real sockets from here: no synctest.

func TestCA_13_9_BodyOverOneMBHasOneAttempt(t *testing.T) {
	var mu sync.Mutex
	var got []int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		got = append(got, len(b))
		mu.Unlock()
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	t.Cleanup(srv.Close)
	m := obs.NewMetrics(nil)
	route := retryRoute(2)
	route.UpstreamURL = srv.URL
	h, _ := newHandlerOpts(t, Options{Metrics: m}, route)
	body := bytes.Repeat([]byte("z"), retryBodyMaxBytes+1)
	w := do(h, "PUT", "/r", func(r *http.Request) {
		r.Body, r.ContentLength = io.NopCloser(bytes.NewReader(body)), int64(len(body))
	})
	if w.Code != http.StatusBadGateway || strings.TrimSpace(w.Body.String()) != "upstream unavailable" {
		t.Fatalf("%d %q", w.Code, w.Body.String())
	}
	if len(got) != 1 || got[0] != len(body) {
		t.Fatalf("upstream got %v, want one full body", got)
	}
	if strings.Contains(scrape(t, m), "gateway_retries_total") {
		t.Fatal("gateway_retries_total moved")
	}
}

func TestCA_13_10_ChunkedBodyStreamsInOneAttempt(t *testing.T) {
	firstChunk := make(chan struct{})
	var attempts int
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		attempts++
		mu.Unlock()
		buf := make([]byte, 5)
		if _, err := io.ReadFull(r.Body, buf); err == nil {
			close(firstChunk) // the gateway forwarded the start before the client sent the rest
		}
		conn, _, _ := http.NewResponseController(w).Hijack()
		_ = conn.Close() // network error
	}))
	t.Cleanup(srv.Close)
	route := retryRoute(2)
	route.UpstreamURL = srv.URL
	h, _ := newHandlerOpts(t, Options{}, route)
	pr, pw := io.Pipe()
	go func() {
		_, _ = pw.Write([]byte("first"))
		select {
		case <-firstChunk:
		case <-time.After(5 * time.Second):
		}
		_, _ = pw.Write([]byte("rest"))
		_ = pw.Close()
	}()
	r := httptest.NewRequestWithContext(context.Background(), "PUT", "/r", pr)
	r.ContentLength = -1
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	select {
	case <-firstChunk:
	default:
		t.Fatal("the body was not streamed")
	}
	if w.Code != http.StatusBadGateway || attempts != 1 {
		t.Fatalf("%d after %d attempts", w.Code, attempts)
	}
}
