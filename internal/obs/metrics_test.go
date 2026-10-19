package obs

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func scrape(t *testing.T, m *Metrics) string {
	t.Helper()
	w := httptest.NewRecorder()
	m.Handler().ServeHTTP(w, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/metrics", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("scrape: %d", w.Code)
	}
	b, _ := io.ReadAll(w.Body)
	return string(b)
}

func TestCA_29_1_MetricsNamesAndLabels(t *testing.T) {
	m := NewMetrics(func() (int64, int) { return 7, 3 })
	m.ObserveRequest("orders", "GET", 200, 12*time.Millisecond)
	m.UpstreamError("orders", ReasonTimeout)
	m.Retry("orders")
	m.RateLimitStoreError()
	out := scrape(t, m)
	for _, want := range []string{
		`gateway_requests_total{method="GET",service="orders",status="200"} 1`,
		`gateway_request_duration_ms_bucket{method="GET",service="orders",le="25"} 1`,
		`gateway_upstream_errors_total{reason="timeout",service="orders"} 1`,
		`gateway_retries_total{service="orders"} 1`,
		`gateway_ratelimit_store_errors_total 1`,
		`gateway_active_routes 3`,
		`gateway_config_version 7`,
		"go_goroutines ",
		"process_cpu_seconds_total ",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q", want)
		}
	}
}

func TestCA_29_2_NoRouteIsUnknownService(t *testing.T) {
	m := NewMetrics(nil)
	m.ObserveRequest("", "GET", 404, time.Millisecond)
	m.ObserveRequest("", "BREW", 404, time.Millisecond) // arbitrary methods must not grow the series
	out := scrape(t, m)
	if !strings.Contains(out, `gateway_requests_total{method="GET",service="unknown",status="404"} 1`) {
		t.Error("no unknown service series")
	}
	if !strings.Contains(out, `gateway_requests_total{method="other",service="unknown",status="404"} 1`) {
		t.Error("unknown method not folded into other")
	}
	if !strings.Contains(out, "gateway_config_version 0") {
		t.Error("config version without a table should be 0")
	}
}

func TestCA_29_3_HistogramBuckets(t *testing.T) {
	m := NewMetrics(nil)
	m.ObserveRequest("orders", "GET", 200, time.Millisecond)
	out := scrape(t, m)
	var got []string
	for line := range strings.SplitSeq(out, "\n") {
		if _, rest, ok := strings.Cut(line, `gateway_request_duration_ms_bucket{method="GET",service="orders",le="`); ok {
			le, _, _ := strings.Cut(rest, `"`)
			got = append(got, le)
		}
	}
	want := "5 10 25 50 100 250 500 1000 2500 5000 +Inf"
	if strings.Join(got, " ") != want {
		t.Fatalf("buckets %v, want %s", got, want)
	}
}

func TestDBPoolMetrics(t *testing.T) {
	// T-87 (H-64): the pool's state at scrape time.
	m := NewMetrics(nil)
	m.WatchPool(func() PoolStat { return PoolStat{Acquired: 3, Idle: 7, Max: 12, EmptyAcquires: 5} })
	out := scrape(t, m)
	for _, want := range []string{
		"gateway_db_pool_acquired_conns 3", "gateway_db_pool_idle_conns 7", "gateway_db_pool_max_conns 12",
		"gateway_db_pool_empty_acquires_total 5",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q", want)
		}
	}
}
