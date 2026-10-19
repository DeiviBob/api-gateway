package obs

import (
	"net/http"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Reasons of gateway_upstream_errors_total (CA-29.4).
const (
	ReasonTimeout     = "timeout"
	ReasonConnection  = "connection"
	Reason5xx         = "5xx"
	ReasonCircuitOpen = "circuit_open"
	ReasonDeadline    = "deadline"
)

// unknownService labels requests that matched no route (CA-29.2).
const unknownService = "unknown"

// durationBuckets are the ms buckets of CA-29.3.
var durationBuckets = []float64{5, 10, 25, 50, 100, 250, 500, 1000, 2500, 5000}

// Metrics are the series of fuente §11.2 plus the Go and process collectors, in a registry of
// their own so nothing else leaks into /metrics.
type Metrics struct {
	reg                  *prometheus.Registry
	requests             *prometheus.CounterVec
	duration             *prometheus.HistogramVec
	upstreamErrors       *prometheus.CounterVec
	retries              *prometheus.CounterVec
	rateLimitStoreErrors prometheus.Counter
}

// NewMetrics builds the registry. config reports the loaded table (version and routes) at scrape
// time; nil, or no table yet, reads as 0.
func NewMetrics(config func() (version int64, routes int)) *Metrics {
	if config == nil {
		config = func() (int64, int) { return 0, 0 }
	}
	m := &Metrics{
		reg: prometheus.NewRegistry(),
		requests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "gateway_requests_total", Help: "Requests served.",
		}, []string{"service", "method", "status"}),
		duration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name: "gateway_request_duration_ms", Help: "Request latency in milliseconds.", Buckets: durationBuckets,
		}, []string{"service", "method"}),
		upstreamErrors: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "gateway_upstream_errors_total", Help: "Failures towards the upstream, by cause.",
		}, []string{"service", "reason"}),
		retries: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "gateway_retries_total", Help: "Retries sent to the upstream.",
		}, []string{"service"}),
		rateLimitStoreErrors: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "gateway_ratelimit_store_errors_total", Help: "Rate limit store failures (fail open).",
		}),
	}
	m.reg.MustRegister(
		m.requests, m.duration, m.upstreamErrors, m.retries, m.rateLimitStoreErrors,
		prometheus.NewGaugeFunc(prometheus.GaugeOpts{Name: "gateway_active_routes", Help: "Routes in the in-memory table."},
			func() float64 { _, n := config(); return float64(n) }),
		prometheus.NewGaugeFunc(prometheus.GaugeOpts{Name: "gateway_config_version", Help: "Loaded config version."},
			func() float64 { v, _ := config(); return float64(v) }),
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
	)
	return m
}

// Handler serves the registry in the Prometheus text format.
func (m *Metrics) Handler() http.Handler {
	return promhttp.HandlerFor(m.reg, promhttp.HandlerOpts{})
}

// ObserveRequest counts a finished request; service "" means no route matched.
func (m *Metrics) ObserveRequest(service, method string, status int, d time.Duration) {
	if service == "" {
		service = unknownService
	}
	method = methodLabel(method)
	m.requests.WithLabelValues(service, method, strconv.Itoa(status)).Inc()
	m.duration.WithLabelValues(service, method).Observe(float64(d) / float64(time.Millisecond))
}

// UpstreamError counts one failure towards the service's upstream, with one of the Reason* values.
func (m *Metrics) UpstreamError(service, reason string) {
	m.upstreamErrors.WithLabelValues(service, reason).Inc()
}

// Retry counts one retry sent to the service.
func (m *Metrics) Retry(service string) { m.retries.WithLabelValues(service).Inc() }

// RateLimitStoreError counts one rate limit check that failed open (CA-12.8).
func (m *Metrics) RateLimitStoreError() { m.rateLimitStoreErrors.Inc() }

// methodLabel keeps the standard methods and folds the rest, so a client cannot create series at will.
func methodLabel(method string) string {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch,
		http.MethodDelete, http.MethodOptions, http.MethodConnect, http.MethodTrace:
		return method
	}
	return "other"
}

// PoolStat is what WatchPool exports of the Postgres pool.
type PoolStat struct {
	Acquired, Idle, Max int32
	EmptyAcquires       int64 // acquires that had to wait for a connection
}

// WatchPool exports the Postgres pool at scrape time, so a pool that runs dry shows before the requests
// that wait for it (H-64).
func (m *Metrics) WatchPool(stat func() PoolStat) {
	gauge := func(name, help string, v func(PoolStat) int32) prometheus.Collector {
		return prometheus.NewGaugeFunc(prometheus.GaugeOpts{Name: name, Help: help}, func() float64 { return float64(v(stat())) })
	}
	m.reg.MustRegister(
		gauge("gateway_db_pool_acquired_conns", "Postgres connections in use.", func(s PoolStat) int32 { return s.Acquired }),
		gauge("gateway_db_pool_idle_conns", "Idle Postgres connections.", func(s PoolStat) int32 { return s.Idle }),
		gauge("gateway_db_pool_max_conns", "Size limit of the Postgres pool.", func(s PoolStat) int32 { return s.Max }),
		prometheus.NewCounterFunc(prometheus.CounterOpts{
			Name: "gateway_db_pool_empty_acquires_total", Help: "Postgres acquires that waited for a free connection.",
		}, func() float64 { return float64(stat().EmptyAcquires) }),
	)
}
