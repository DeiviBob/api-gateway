package routing

import (
	"cmp"
	"slices"
	"strings"
)

// pick chooses among the routes of one pattern group, from first to end, that accept method
// (CA-02.4): by weight (CA-02.1, CA-02.2), or, if the weights sum 0, the oldest created_at and then
// the lowest id (CA-02.3). nil if none accepts method. It walks the group twice so it never allocates.
func (t *Table) pick(first, end int, method string) *Route {
	total, n := 0, 0
	var oldest *Route
	for i := first; i < end; i++ {
		r := &t.routes[i]
		if !r.acceptsMethod(method) {
			continue
		}
		n++
		total += r.Weight
		if oldest == nil {
			oldest = r
		} else if c := r.CreatedAt.Compare(oldest.CreatedAt); c < 0 || (c == 0 && cmp.Less(r.ID, oldest.ID)) {
			oldest = r
		}
	}
	if n <= 1 || total == 0 {
		return oldest
	}
	draw := t.intn(total)
	for i := first; i < end; i++ {
		r := &t.routes[i]
		if !r.acceptsMethod(method) {
			continue
		}
		if draw -= r.Weight; draw < 0 {
			return r
		}
	}
	return oldest // unreachable: draw < total
}

// groupEnds marks, for each route, where the run of routes with its same pattern shape ends.
// moreSpecific makes equal shapes contiguous, so the candidates of a lookup are always one run.
func groupEnds(routes []Route) {
	for i := len(routes) - 1; i >= 0; i-- {
		routes[i].groupEnd = i + 1
		if i+1 < len(routes) && routes[i+1].shape == routes[i].shape {
			routes[i].groupEnd = routes[i+1].groupEnd
		}
	}
}

func (r *Route) acceptsMethod(method string) bool {
	return len(r.AllowedMethods) == 0 ||
		slices.ContainsFunc(r.AllowedMethods, func(m string) bool { return strings.EqualFold(m, method) })
}
