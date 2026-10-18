package routing

import (
	"encoding/json"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/deivi/api-gateway/internal/catalog"
)

func TestRequestFiltersDecodedOnceAtBuild(t *testing.T) {
	raw := `[{"name":"AddRequestHeader","args":{"name":"X-A","value":"1"}},{"name":"RemoveRequestHeader","args":{"name":"X-B","n":3}},
		{"name":"InjectUserHeaders"},{"name":"Odd","args":"not an object"}]`
	tbl := NewTable(1, []catalog.Route{
		{ID: "a", PathPattern: "/a", Filters: json.RawMessage(raw), ServiceActive: true},
		{ID: "b", PathPattern: "/b", Filters: json.RawMessage(`{"broken"`), ServiceActive: true},
	})
	a, _ := tbl.Lookup("GET", "", "/a")
	want := []Filter{
		{Name: "AddRequestHeader", Args: map[string]string{"name": "X-A", "value": "1"}},
		{Name: "RemoveRequestHeader", Args: map[string]string{"name": "X-B"}}, // non-string args are dropped
		{Name: "InjectUserHeaders", Args: map[string]string{}},
		{Name: "Odd", Args: map[string]string{}},
	}
	if diff := cmp.Diff(want, a.RequestFilters()); diff != "" {
		t.Errorf("filters (-want +got):\n%s", diff)
	}
	if b, _ := tbl.Lookup("GET", "", "/b"); b.RequestFilters() != nil {
		t.Errorf("unreadable filters = %v, want none", b.RequestFilters())
	}
}
