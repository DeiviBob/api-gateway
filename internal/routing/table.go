package routing

import (
	"cmp"
	"math/rand/v2"
	"slices"
	"strings"

	"github.com/deivi/api-gateway/internal/catalog"
)

// Table is immutable once built, so readers need no lock.
type Table struct {
	Version int64   // global config version it was built from (CA-25.6)
	routes  []Route // longest static prefix first
	intn    func(n int) int
}

// NewTable keeps only routes of active services (CA-01.6) and sorts them by prefix length, then by prefix.
func NewTable(version int64, routes []catalog.Route) *Table {
	t := &Table{Version: version, routes: make([]Route, 0, len(routes)), intn: rand.IntN}
	for _, r := range routes {
		if r.ServiceActive {
			t.routes = append(t.routes, Route{Route: r, prefix: staticPrefix(r.PathPattern), filters: decodeFilters(r.Filters)})
		}
	}
	// Ties broken by prefix so each prefix group stays contiguous for groupEnds (B-24).
	slices.SortStableFunc(t.routes, func(a, b Route) int {
		return cmp.Or(cmp.Compare(len(b.prefix), len(a.prefix)), strings.Compare(a.prefix, b.prefix))
	})
	groupEnds(t.routes)
	return t
}

// Lookup returns the candidate with the longest prefix, split by weight among the routes that share
// it (RN-02); path must already be normalized.
// host is accepted for the final signature but only used from HU-35.
// shortcut: linear scan (p99 well under 1 ms with 1 000 routes), switch to a segment trie past ~10k routes.
func (t *Table) Lookup(method, _, path string) (*Route, bool) {
	for i := range t.routes {
		if t.routes[i].matches(method, path) {
			return t.pick(i, t.routes[i].groupEnd, method), true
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
