package gateway

import (
	"sync"
	"sync/atomic"

	"github.com/deivi/api-gateway/internal/routing"
)

// balancer spreads the attempts of each route in round-robin over its instances in rotation (HU-03).
type balancer struct {
	inRotation func(instance string) bool // not ejected and healthy for the poller (S-20)
	next       sync.Map                   // route id → *atomic.Uint64
}

// instances are the route's upstream_urls, or its upstream_url when the list is empty (CA-03.5).
func instances(r *routing.Route) []string {
	if len(r.UpstreamURLs) == 0 {
		return []string{r.UpstreamURL}
	}
	return r.UpstreamURLs
}

// pick returns the next instance among those in rotation, or among all when none is (CA-03.3).
// A retry passes the instance that just failed in avoid and goes elsewhere when it can (CA-03.4).
func (b *balancer) pick(r *routing.Route, avoid string) string {
	all := instances(r)
	candidates := filter(all, func(i string) bool { return i != avoid && b.inRotation(i) })
	if len(candidates) == 0 {
		candidates = filter(all, func(i string) bool { return i != avoid })
	}
	if len(candidates) == 0 {
		return avoid // a single instance: retry it
	}
	n, _ := b.next.LoadOrStore(r.ID, new(atomic.Uint64))
	return candidates[(n.(*atomic.Uint64).Add(1)-1)%uint64(len(candidates))]
}

func filter(all []string, keep func(string) bool) []string {
	out := make([]string, 0, len(all))
	for _, i := range all {
		if keep(i) {
			out = append(out, i)
		}
	}
	return out
}
