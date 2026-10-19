package health

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/deivi/api-gateway/internal/catalog"
)

// memStates is States in memory, with the lock's expiry on the (fake) clock.
type memStates struct {
	mu        sync.Mutex
	holder    string
	expires   time.Time
	states    map[string]Instance
	saves     int
	down      bool
	notifies  int
	lockCalls int
}

func (m *memStates) Lock(_ context.Context, token string, ttl time.Duration) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.lockCalls++
	if m.down {
		return false, errors.New("redis down")
	}
	if m.holder == token || m.holder == "" || !time.Now().Before(m.expires) {
		m.holder, m.expires = token, time.Now().Add(ttl)
		return true, nil
	}
	return false, nil
}

func (m *memStates) Load(context.Context) (map[string]Instance, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := map[string]Instance{}
	for k, v := range m.states {
		out[k] = v
	}
	return out, nil
}

func (m *memStates) Save(_ context.Context, s map[string]Instance) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.states == nil {
		m.states = map[string]Instance{}
	}
	for k, v := range s {
		m.states[k] = v
	}
	m.saves++
	return nil
}

func (m *memStates) get(url string) Instance { m.mu.Lock(); defer m.mu.Unlock(); return m.states[url] }

// upstreams answers health checks by URL without sockets: a status, 0 = connection refused,
// -1 = hang until the request's context ends.
type upstreams struct {
	mu     sync.Mutex
	status map[string]int
	calls  []string
}

func (u *upstreams) RoundTrip(r *http.Request) (*http.Response, error) {
	u.mu.Lock()
	u.calls = append(u.calls, r.URL.String())
	st := u.status[r.URL.String()]
	u.mu.Unlock()
	switch st {
	case 0:
		return nil, errors.New("connection refused")
	case -1:
		<-r.Context().Done()
		return nil, r.Context().Err()
	}
	return &http.Response{StatusCode: st, Body: io.NopCloser(strings.NewReader("")), Request: r}, nil
}

func (u *upstreams) set(url string, status int) { u.mu.Lock(); u.status[url] = status; u.mu.Unlock() }

func (u *upstreams) callCount() int { u.mu.Lock(); defer u.mu.Unlock(); return len(u.calls) }

func newPoller(st *memStates, up *upstreams, targets ...catalog.HealthTarget) (*Poller, *bytes.Buffer) {
	var logs bytes.Buffer
	p := &Poller{
		Targets: func(context.Context) ([]catalog.HealthTarget, error) { return targets, nil },
		States:  st,
		Notify:  func(context.Context) error { st.mu.Lock(); st.notifies++; st.mu.Unlock(); return nil },
		Client:  &http.Client{Transport: up, Timeout: 5 * time.Second},
		Log:     slog.New(slog.NewJSONHandler(&logs, nil)),
	}
	return p, &logs
}

var orders = catalog.HealthTarget{
	ServiceID: "s1", Name: "orders", HealthPath: "/health", Threshold: 3, Active: true,
	Instances: []string{"http://a:1", "http://b:1"},
}

func TestCA_15_1_ChecksEveryInstanceEvery30s(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := &memStates{}
		up := &upstreams{status: map[string]int{"http://a:1/health": 200, "http://b:1/health": 404}}
		billing := catalog.HealthTarget{Name: "billing", HealthPath: "/hc", Threshold: 3, Instances: []string{"http://a:1"}}
		p, _ := newPoller(st, up, orders, billing)
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() { p.Run(ctx); close(done) }()
		synctest.Wait()
		if n := up.callCount(); n != 3 { // a/health, b/health, a/hc: each URL once
			t.Fatalf("first cycle made %d checks", n)
		}
		time.Sleep(29 * time.Second)
		synctest.Wait()
		if up.callCount() != 3 {
			t.Fatal("checked again before 30 s")
		}
		time.Sleep(time.Second)
		synctest.Wait()
		if up.callCount() != 6 {
			t.Fatalf("%d checks after 30 s", up.callCount())
		}
		if !st.get("http://b:1").Healthy || st.get("http://b:1").Fails != 0 || st.notifies != 2 {
			t.Fatalf("a 404 is healthy (< 500): %+v, notices %d", st.get("http://b:1"), st.notifies)
		}
		cancel()
		<-done
	})
}

func TestCA_15_1_HealthPathCannotChangeHost(t *testing.T) {
	// B-26: a health_path stored before validation must not send the check, nor the instance URL as
	// Basic credentials, to another host.
	up := &upstreams{status: map[string]int{}}
	bad := catalog.HealthTarget{Name: "x", HealthPath: "@127.0.0.1:18090/latest/meta-data/iam", Threshold: 3, Instances: []string{"http://a:1", "http://b:1/base/"}}
	p, _ := newPoller(&memStates{}, up, bad)
	p.checkAll(context.Background(), []catalog.HealthTarget{bad})
	for _, c := range up.calls {
		if u, err := url.Parse(c); err != nil || (u.Host != "a:1" && u.Host != "b:1") || u.User != nil {
			t.Errorf("health check went to %q", c)
		}
	}
	if len(up.calls) != 2 {
		t.Errorf("calls = %v", up.calls)
	}
}

func TestCA_15_1_ChecksRunInParallelWith5sTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := &memStates{}
		up := &upstreams{status: map[string]int{"http://a:1/health": -1, "http://b:1/health": -1}}
		p, logs := newPoller(st, up, orders)
		start := time.Now()
		if err := p.Cycle(context.Background()); err != nil {
			t.Fatal(err)
		}
		if took := time.Since(start); took != 5*time.Second { // both hang: in parallel it takes one timeout
			t.Fatalf("cycle took %v", took)
		}
		if s := st.get("http://a:1"); s.Fails != 1 || !strings.Contains(logs.String(), `"status":"unreachable"`) {
			t.Fatalf("state %+v, logs %s", s, logs)
		}
	})
}

func TestCA_15_2_And_15_6_ThresholdAndRecovery(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := &memStates{}
		up := &upstreams{status: map[string]int{"http://a:1/health": 503, "http://b:1/health": 200}}
		p, logs := newPoller(st, up, orders)
		for i, want := range []bool{true, true, false} {
			if err := p.Cycle(context.Background()); err != nil {
				t.Fatal(err)
			}
			if s := st.get("http://a:1"); s.Healthy != want || s.Fails != i+1 {
				t.Fatalf("cycle %d: %+v", i+1, s)
			}
		}
		if !strings.Contains(logs.String(), `"level":"WARN","msg":"health check failed","service":"orders","instance":"http://a:1","status":503,"fails":3,"threshold":3`) {
			t.Fatalf("WARN line missing: %s", logs)
		}
		up.set("http://a:1/health", 200)
		if err := p.Cycle(context.Background()); err != nil {
			t.Fatal(err)
		}
		if s := st.get("http://a:1"); !s.Healthy || s.Fails != 0 || !strings.Contains(logs.String(), "health check recovered") {
			t.Fatalf("after a healthy check: %+v", s)
		}
	})
}

func TestCA_15_7_StopsWithoutHalfDoneCycle(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := &memStates{}
		up := &upstreams{status: map[string]int{"http://a:1/health": -1, "http://b:1/health": 200}}
		p, _ := newPoller(st, up, orders)
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() { p.Run(ctx); close(done) }()
		time.Sleep(time.Second) // mid-check
		cancel()
		<-done
		if st.saves != 0 || st.notifies != 0 {
			t.Fatalf("a cancelled cycle saved %d times, notified %d", st.saves, st.notifies)
		}
		synctest.Wait() // no goroutine left behind: synctest fails the test otherwise
	})
}

func TestCA_15_8_NoRedisNoPoller(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := &memStates{down: true}
		up := &upstreams{status: map[string]int{}}
		p, _ := newPoller(st, up, orders)
		if err := p.Cycle(context.Background()); err == nil || up.callCount() != 0 {
			t.Fatalf("without the lock: err %v, %d checks", err, up.callCount())
		}
	})
}

func TestCA_15_5_OnlyTheLockHolderChecks(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := &memStates{}
		up := &upstreams{status: map[string]int{"http://a:1/health": 200, "http://b:1/health": 200}}
		a, _ := newPoller(st, up, orders)
		b, _ := newPoller(st, up, orders)
		for range 3 {
			_ = a.Cycle(context.Background())
			_ = b.Cycle(context.Background())
			time.Sleep(30 * time.Second)
		}
		if n := up.callCount(); n != 6 {
			t.Fatalf("%d checks in 3 cycles, want only A's 6", n)
		}
		time.Sleep(45 * time.Second) // A stops renewing; its lock expires
		_ = b.Cycle(context.Background())
		if up.callCount() != 8 {
			t.Fatal("B did not take the expired lock")
		}
	})
}

func TestCA_15_1_A500IsAFailedCheck(t *testing.T) {
	// T-82 (H-40, m5): any 5xx fails the check, 500 included; a 4xx answers, so the instance is up.
	synctest.Test(t, func(t *testing.T) {
		st := &memStates{}
		up := &upstreams{status: map[string]int{"http://a:1/health": 500, "http://b:1/health": 499}}
		p, _ := newPoller(st, up, orders)
		if err := p.Cycle(context.Background()); err != nil {
			t.Fatal(err)
		}
		if a, b := st.get("http://a:1"), st.get("http://b:1"); a.Fails != 1 || b.Fails != 0 {
			t.Errorf("500: %+v, 499: %+v", a, b)
		}
	})
}

func TestCA_15_1_DefaultClientHas5sTimeoutAndNoRedirects(t *testing.T) {
	// T-82 (H-40, m6): the client the poller builds for itself, not the one of the tests.
	p := &Poller{}
	p.defaults()
	if p.Client.Timeout != 5*time.Second || p.Client.CheckRedirect == nil {
		t.Errorf("timeout %v, check redirect set %v", p.Client.Timeout, p.Client.CheckRedirect != nil)
	}
}
