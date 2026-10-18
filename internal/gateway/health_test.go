package gateway

import (
	"strings"
	"testing"
	"time"

	"github.com/deivi/api-gateway/internal/catalog"
	"github.com/deivi/api-gateway/internal/obs"
	"github.com/deivi/api-gateway/internal/resilience"
	"github.com/deivi/api-gateway/internal/routing"
)

// pollerView marks instances the poller took out.
type pollerView map[string]bool

func (v pollerView) Healthy(i string) bool { return !v[i] }

func TestCA_03_6_PollerVerdictExcludesInstance(t *testing.T) {
	insts := instances3(t)
	h, _ := newHandlerOpts(t, Options{Health: pollerView{insts[1].url: true}}, lbRoute(insts))
	for range 6 {
		do(h, "GET", "/lb")
	}
	if got := hits(insts); got[0] != 3 || got[1] != 0 || got[2] != 3 {
		t.Fatalf("hits %v", got)
	}
}

func TestCA_03_7_AndCA_29_5_HealthyGaugePerInstance(t *testing.T) {
	route := catalog.Route{
		ID: "r", ServiceID: "s1", ServiceName: "svc", PathPattern: "/r", ServiceActive: true,
		UpstreamURLs: []string{"http://a", "http://b", "http://c"},
	}
	ej := resilience.NewEjector(time.Now)
	for range 5 {
		ej.Report("http://c", false)
	}
	ej.Report("http://a", false) // one error is not enough to leave (CA-03.7 for the ejection side)
	m := obs.NewMetrics(nil)
	m.Watch(Sources(fixedTables{routing.NewTable(1, []catalog.Route{route})}, Options{
		Breakers: resilience.NewBreakers(time.Now), Ejector: ej, Health: pollerView{"http://b": true},
	}))
	out := scrape(t, m)
	for _, want := range []string{
		`gateway_upstream_healthy{instance="http://a",service="svc"} 1`,
		`gateway_upstream_healthy{instance="http://b",service="svc"} 0`, // past the poller's threshold
		`gateway_upstream_healthy{instance="http://c",service="svc"} 0`, // ejected
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %s", want)
		}
	}
}
