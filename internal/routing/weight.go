package routing

import (
	"cmp"
	"slices"
	"strings"
)

// pick chooses among the routes of one prefix group, from first to end, that accept method
// (CA-02.4): by weight (CA-02.1, CA-02.2), or, if the weights sum 0, the oldest created_at and then
// the lowest id (CA-02.3). first must accept method. It walks the group twice so it never allocates.
func (t *Table) pick(first, end int, method string) *Route {
	total, n := 0, 0
	oldest := &t.routes[first]
	for i := first; i < end; i++ {
		r := &t.routes[i]
		if !r.acceptsMethod(method) {
			continue
		}
		n++
		total += r.Weight
		if c := r.CreatedAt.Compare(oldest.CreatedAt); c < 0 || (c == 0 && cmp.Less(r.ID, oldest.ID)) {
			oldest = r
		}
	}
	if n == 1 || total == 0 {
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

// groupEnds marks, for each route, where the run of routes with its same static prefix ends.
// routes are sorted by prefix length, and equal-length prefixes of one path are the same string,
// so the candidates of a lookup are always contiguous.
func groupEnds(routes []Route) {
	for i := len(routes) - 1; i >= 0; i-- {
		routes[i].groupEnd = i + 1
		if i+1 < len(routes) && routes[i+1].prefix == routes[i].prefix {
			routes[i].groupEnd = routes[i+1].groupEnd
		}
	}
}

func (r *Route) acceptsMethod(method string) bool {
	return len(r.AllowedMethods) == 0 ||
		slices.ContainsFunc(r.AllowedMethods, func(m string) bool { return strings.EqualFold(m, method) })
}
