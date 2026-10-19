package routing

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/deivi/api-gateway/internal/catalog"
	"github.com/deivi/api-gateway/internal/config"
)

func bigTable() *Table {
	routes := make([]catalog.Route, 1000)
	for i := range routes {
		routes[i] = route(fmt.Sprintf("/svc%d/v1/items/{id}", i))
	}
	return NewTable(1, routes)
}

// sharedPrefixTable is the worst case since C-05 (H-65): every route shares the static prefix /api/, so
// the lookup walks the segments of each one.
func sharedPrefixTable() *Table {
	routes := make([]catalog.Route, 1000)
	for i := range routes {
		routes[i] = route(fmt.Sprintf("/api/{tenant}/r%d/{id}/sub", i))
	}
	return NewTable(1, routes)
}

// The paths that match the last route of each table: the scan goes through all the others first.
const (
	bigTableLast    = "/svc0/v1/items/7" // the shortest prefixes go last
	sharedTableLast = "/api/t/r999/7/sub"
)

func BenchmarkLookup1000(b *testing.B) {
	tbl := bigTable()
	for b.Loop() {
		tbl.Lookup("GET", "", bigTableLast)
	}
}

func BenchmarkLookup1000SharedPrefix(b *testing.B) {
	tbl := sharedPrefixTable()
	for b.Loop() {
		tbl.Lookup("GET", "", sharedTableLast)
	}
}

// longPath is the worst case under the 414 of CA-07.4 (H-71): a path of MaxPathBytes under the shared
// prefix, which matches no route, so every one of them cuts its long segment.
var longPath = "/api/" + strings.Repeat("a", config.MaxPathBytes-len("/api//r999/7/nope")) + "/r999/7/nope"

func BenchmarkLookup1000SharedPrefixLongPath(b *testing.B) {
	tbl := sharedPrefixTable()
	for b.Loop() {
		tbl.Lookup("GET", "", longPath)
	}
}

// RNF-01: p99 of the lookup stays under 1 ms with 1 000 routes, without allocating (×raceSlowdown under -race).
func TestRNF_01_LookupP99(t *testing.T) {
	for name, c := range map[string]struct {
		tbl  *Table
		path string
	}{
		"distinct prefixes": {bigTable(), bigTableLast}, "shared prefix": {sharedPrefixTable(), sharedTableLast},
		"shared prefix, longest path": {sharedPrefixTable(), longPath},
	} {
		if _, ok := c.tbl.Lookup("GET", "", c.path); !ok && c.path != longPath {
			t.Fatalf("%s: %s not found", name, c.path)
		}
		if a := testing.AllocsPerRun(100, func() { c.tbl.Lookup("GET", "", c.path) }); a != 0 {
			t.Errorf("%s: %v allocs per lookup", name, a)
		}
		d := make([]time.Duration, 5000)
		for i := range d {
			start := time.Now()
			c.tbl.Lookup("GET", "", c.path)
			d[i] = time.Since(start)
		}
		slices.Sort(d)
		if p99 := d[len(d)*99/100]; p99 >= raceSlowdown*time.Millisecond {
			t.Errorf("%s: p99 = %v (budget %v)", name, p99, raceSlowdown*time.Millisecond)
		}
	}
}
