package gateway

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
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
					done, _ := e.breakers.Allow("s1", resilience.BreakerParams{MaxFailures: 1, Cooldown: time.Hour})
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
	done, _ := b.Allow("s1", resilience.BreakerParams{MaxFailures: 1, Cooldown: time.Hour})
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
		{"cut", func() io.Reader { return &cutReader{n: 5} }, -1, 0, 0},
		{"cut while buffering for a retry", func() io.Reader { return &cutReader{n: 5} }, 8, 1, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			route := cbRoute("a", c.retries)
			route.UpstreamURL = up.URL
			opts := Options{MaxBodyBytes: 10, Metrics: obs.NewMetrics(nil), Breakers: resilience.NewBreakers(time.Now), Ejector: resilience.NewEjector(time.Now)}
			h, _ := newHandlerOpts(t, opts, route)
			for range 5 {
				w := do(h, "POST", "/a", func(r *http.Request) { r.Body, r.ContentLength = io.NopCloser(c.body()), c.contentLength })
				if c.code != 0 && w.Code != c.code {
					t.Fatalf("status %d, want %d", w.Code, c.code)
				}
			}
			if s := opts.Breakers.State("s1"); s != resilience.Closed {
				t.Errorf("breaker %v after 5 client body errors", s)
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
