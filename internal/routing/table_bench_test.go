package routing

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/deivi/api-gateway/internal/catalog"
)

func bigTable() *Table {
	routes := make([]catalog.Route, 1000)
	for i := range routes {
		routes[i] = route(fmt.Sprintf("/svc%d/v1/items/{id}", i))
	}
	return NewTable(1, routes)
}

func BenchmarkLookup1000(b *testing.B) {
	tbl := bigTable()
	for b.Loop() {
		tbl.Lookup("GET", "", "/svc999/v1/items/7") // worst case: shortest prefixes last
	}
}

// RNF-01: p99 of the lookup stays under 1 ms with 1 000 routes.
func TestRNF_01_LookupP99(t *testing.T) {
	tbl := bigTable()
	d := make([]time.Duration, 5000)
	for i := range d {
		start := time.Now()
		tbl.Lookup("GET", "", "/svc0/v1/items/7")
		d[i] = time.Since(start)
	}
	slices.Sort(d)
	if p99 := d[len(d)*99/100]; p99 >= time.Millisecond {
		t.Fatalf("p99 = %v", p99)
	}
}
