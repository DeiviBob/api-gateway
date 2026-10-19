package routing

import (
	"math/rand/v2"
	"slices"

	"github.com/deivi/api-gateway/internal/catalog"
)

// Table is immutable once built, so readers need no lock.
type Table struct {
	Version int64   // global config version it was built from (CA-25.6)
	routes  []Route // longest static prefix first
	intn    func(n int) int
}

// NewTable keeps only routes of active services (CA-01.6) and sorts them from the most to the least specific.
func NewTable(version int64, routes []catalog.Route) *Table {
	t := &Table{Version: version, routes: make([]Route, 0, len(routes)), intn: rand.IntN}
	for _, r := range routes {
		if r.ServiceActive {
			segs, trailing, shape := parsePattern(r.PathPattern)
			t.routes = append(t.routes, Route{
				Route: r, prefix: staticPrefix(r.PathPattern), segs: segs, trailing: trailing, shape: shape, filters: decodeFilters(r.Filters),
			})
		}
	}
	slices.SortStableFunc(t.routes, moreSpecific)
	groupEnds(t.routes)
	return t
}

// Lookup returns the most specific pattern that matches path (RN-01) and, among the routes of that
// pattern that accept method, splits by weight (RN-02). If none accepts the method it is not found:
// a less specific route never answers for it (CA-01.11). path must already be normalized.
// host is accepted for the final signature but only used from HU-35.
// shortcut: linear scan (p99 well under 1 ms with 1 000 routes), switch to a segment trie past ~10k routes.
func (t *Table) Lookup(method, _, path string) (*Route, bool) {
	for i := range t.routes {
		if t.routes[i].matches(path) {
			r := t.pick(i, t.routes[i].groupEnd, method)
			return r, r != nil
		}
	}
	return nil, false
}

// Len is the number of routes in the table (gateway_active_routes).
func (t *Table) Len() int { return len(t.routes) }

// Entries returns the table's routes, longest prefix first, without copying them; callers must not modify them.
func (t *Table) Entries() []Route { return t.routes }

// Routes returns the routes in the table, longest prefix first; never nil (RN-21).
func (t *Table) Routes() []catalog.Route {
	out := make([]catalog.Route, len(t.routes))
	for i := range t.routes {
		out[i] = t.routes[i].Route
	}
	return out
}
