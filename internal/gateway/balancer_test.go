package gateway

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/deivi/api-gateway/internal/catalog"
	"github.com/deivi/api-gateway/internal/resilience"
	"github.com/deivi/api-gateway/internal/routing"
)

// instance is a fake upstream that counts its requests and answers with status.
type instance struct {
	url    string
	hits   atomic.Int64
	status atomic.Int64
}

func instances3(t *testing.T) []*instance {
	t.Helper()
	out := make([]*instance, 3)
	for i := range out {
		in := &instance{}
		in.status.Store(http.StatusOK)
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			in.hits.Add(1)
			w.WriteHeader(int(in.status.Load()))
		}))
		t.Cleanup(srv.Close)
		in.url = srv.URL
		out[i] = in
	}
	return out
}

func lbRoute(insts []*instance) catalog.Route {
	r := catalog.Route{ID: "lb", ServiceName: "svc", PathPattern: "/lb"}
	for _, in := range insts {
		r.UpstreamURLs = append(r.UpstreamURLs, in.url)
	}
	r.UpstreamURL = r.UpstreamURLs[0]
	return r
}

func hits(insts []*instance) []int64 {
	out := make([]int64, len(insts))
	for i, in := range insts {
		out[i] = in.hits.Load()
	}
	return out
}

func TestCA_03_1_RoundRobinOverHealthyInstances(t *testing.T) {
	insts := instances3(t)
	h, _ := newHandler(t, nil, lbRoute(insts))
	for range 6 {
		do(h, "GET", "/lb")
	}
	if got := hits(insts); got[0] != 2 || got[1] != 2 || got[2] != 2 {
		t.Fatalf("hits %v, want 2 each", got)
	}
}

func TestCA_03_2_InstanceEjectedAfter5ErrorsAndBackAt30s(t *testing.T) {
	insts := instances3(t)
	insts[0].status.Store(http.StatusInternalServerError)
	clock := &testClock{t: time.Date(2026, 10, 18, 12, 0, 0, 0, time.UTC)}
	h, _ := newHandlerOpts(t, Options{Ejector: resilience.NewEjector(clock.now)}, lbRoute(insts))
	for insts[0].hits.Load() < 5 {
		do(h, "GET", "/lb")
	}
	insts[0].status.Store(http.StatusOK)
	before := insts[0].hits.Load()
	for range 10 {
		do(h, "GET", "/lb")
	}
	if insts[0].hits.Load() != before {
		t.Fatal("ejected instance still got traffic")
	}
	clock.advance(30 * time.Second)
	for range 3 {
		do(h, "GET", "/lb")
	}
	if insts[0].hits.Load() == before {
		t.Fatal("instance not back after 30 s")
	}
}

func TestCA_03_3_AllOutStillRoundRobin(t *testing.T) {
	insts := instances3(t)
	ej := resilience.NewEjector(time.Now)
	for _, in := range insts {
		for range 5 {
			ej.Report(in.url, false)
		}
	}
	h, _ := newHandlerOpts(t, Options{Ejector: ej}, lbRoute(insts))
	for range 6 {
		do(h, "GET", "/lb")
	}
	if got := hits(insts); got[0] != 2 || got[1] != 2 || got[2] != 2 {
		t.Fatalf("hits %v, want 2 each", got)
	}
}

func TestCA_03_4_RetryAvoidsTheFailedInstance(t *testing.T) {
	r := &routing.Route{}
	r.ID, r.UpstreamURLs = "r", []string{"http://a", "http://b", "http://c"}
	out := map[string]bool{"http://b": true}
	b := &balancer{inRotation: func(i string) bool { return !out[i] }}
	for range 20 {
		if got := b.pick(r, "http://a"); got != "http://c" {
			t.Fatalf("retry went to %s, want the other instance in rotation", got)
		}
	}
	out["http://c"] = true // only the failed one is in rotation: go to one out of it
	if got := b.pick(r, "http://a"); got == "http://a" {
		t.Fatal("retry repeated the failed instance with others available")
	}
	r.UpstreamURLs = []string{"http://a"}
	if got := b.pick(r, "http://a"); got != "http://a" {
		t.Fatalf("single instance: %s", got)
	}
}

func TestCA_03_5_EmptyListUsesUpstreamURL(t *testing.T) {
	url, got := upstream(t)
	h, _ := newHandler(t, nil, catalog.Route{ID: "r", PathPattern: "/x", UpstreamURL: url})
	if w := do(h, "GET", "/x/1"); w.Code != http.StatusTeapot || got.URI != "/x/1" {
		t.Fatalf("%d %q", w.Code, got.URI)
	}
}

func TestCA_13_7_AttemptTimeout(t *testing.T) {
	r := &routing.Route{}
	for ms, want := range map[int]time.Duration{0: 5 * time.Second, -1: 5 * time.Second, 250: 250 * time.Millisecond} {
		r.TimeoutMS = ms
		if got := attemptTimeout(r); got != want {
			t.Errorf("timeout_ms %d: %v, want %v", ms, got, want)
		}
	}
	slow := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
		}
	}))
	t.Cleanup(slow.Close)
	h, _ := newHandler(t, nil, catalog.Route{ID: "r", PathPattern: "/slow", UpstreamURL: slow.URL, TimeoutMS: 50})
	start := time.Now()
	if w := do(h, "GET", "/slow"); w.Code != http.StatusBadGateway || time.Since(start) > time.Second {
		t.Fatalf("%d after %v", w.Code, time.Since(start))
	}
}
