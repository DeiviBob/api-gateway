package gateway

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/deivi/api-gateway/internal/obs"
)

func scrape(t *testing.T, m *obs.Metrics) string {
	t.Helper()
	w := httptest.NewRecorder()
	m.Handler().ServeHTTP(w, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/metrics", nil))
	b, _ := io.ReadAll(w.Body)
	return string(b)
}

func TestCA_29_1_And_29_2_RequestsCountedOnce(t *testing.T) {
	url, _ := upstream(t)
	m := obs.NewMetrics(nil)
	h, _ := newHandlerOpts(t, Options{Metrics: m}, ordersRoute(url, true))
	do(h, "GET", "/api/v1/orders/orders/1")
	if w := do(h, "GET", "/metrics"); w.Code != http.StatusNotFound { // only the admin port serves it
		t.Errorf("/metrics on the public port: %d", w.Code)
	}
	out := scrape(t, m)
	for _, want := range []string{
		`gateway_requests_total{method="GET",service="orders",status="418"} 1`,
		`gateway_requests_total{method="GET",service="unknown",status="404"} 1`,
		`gateway_request_duration_ms_count{method="GET",service="orders"} 1`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
}
