package obs

import "github.com/prometheus/client_golang/prometheus"

// BreakerState is one service's circuit: 0 closed, 1 open, 2 half-open (fuente §7.3).
type BreakerState struct {
	Service string
	State   int
}

// InstanceState is one upstream instance of a service: in the balancing or not (CA-29.5).
type InstanceState struct {
	Service, Instance string
	InRotation        bool
}

// Sources are read on every scrape, so a service or instance that left the table leaves no stale series.
type Sources struct {
	Breakers  func() []BreakerState
	Instances func() []InstanceState
}

var (
	breakerDesc = prometheus.NewDesc("gateway_circuit_breaker_state",
		"Circuit breaker state: 0 closed, 1 open, 2 half-open.", []string{"service"}, nil)
	healthyDesc = prometheus.NewDesc("gateway_upstream_healthy",
		"1 if the instance is in the balancing, 0 if it is out.", []string{"service", "instance"}, nil)
)

// Watch adds the gauges computed at scrape time from s; nil funcs export nothing.
func (m *Metrics) Watch(s Sources) { m.reg.MustRegister(stateCollector(s)) }

type stateCollector Sources

func (c stateCollector) Describe(ch chan<- *prometheus.Desc) {
	ch <- breakerDesc
	ch <- healthyDesc
}

func (c stateCollector) Collect(ch chan<- prometheus.Metric) {
	if c.Breakers != nil {
		for _, b := range c.Breakers() {
			ch <- prometheus.MustNewConstMetric(breakerDesc, prometheus.GaugeValue, float64(b.State), b.Service)
		}
	}
	if c.Instances != nil {
		for _, i := range c.Instances() {
			v := 0.0
			if i.InRotation {
				v = 1
			}
			ch <- prometheus.MustNewConstMetric(healthyDesc, prometheus.GaugeValue, v, i.Service, i.Instance)
		}
	}
}
