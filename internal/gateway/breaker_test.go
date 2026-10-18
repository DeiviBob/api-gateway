package gateway

import (
	"net/http"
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
