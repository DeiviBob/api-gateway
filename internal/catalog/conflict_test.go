package catalog

import (
	"strings"
	"testing"
)

func TestRN_27_Nested(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"/api/v1/orders", "/api/v1/orders/admin", true},
		{"/api/v1/orders/admin", "/api/v1/orders", true},
		{"/", "/anything", true},
		{"/anything", "/", true},
		{"/api/v1/orders", "/api/v1/orders", false}, // identical: canary
		{"/orders", "/ordersbis", false},
		{"/ordersbis", "/orders", false},
		{"/users/{id}", "/users/me", true},   // static prefix /users/
		{"/users/{id}", "/users/{x}", false}, // same static prefix
		{"/users/{id}", "/userservice", false},
		{"/a", "/b", false},
	}
	for _, c := range cases {
		if got := nested(cutBrace(c.a), cutBrace(c.b)); got != c.want {
			t.Errorf("nested(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}

func set(ps ...string) map[string]bool {
	m := map[string]bool{}
	for _, p := range ps {
		m[p] = true
	}
	return m
}

func TestRN_27_Conflicting(t *testing.T) {
	orders := []servicePrefixes{{"orders", set("/api/v1/orders", "/api/v1/orders/orders")}}
	cases := []struct {
		name string
		own  map[string]bool
		want string
	}{
		{"canary with the same routes", set("/api/v1/orders", "/api/v1/orders/orders"), ""},
		{"canary with fewer routes", set("/api/v1/orders/orders"), ""},
		{"deeper route the other lacks", set("/api/v1/orders/admin"), "orders"},
		{"shallower route over the other's", set("/api"), "orders"},
		{"canary adding a deeper route", set("/api/v1/orders", "/api/v1/orders/orders", "/api/v1/orders/x"), "orders"},
		{"root", set("/"), "orders"},
		{"sibling", set("/api/v1/ordersbis"), ""},
	}
	for _, c := range cases {
		if got := conflicting(c.own, orders); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

// cutBrace mirrors the split_part(path_pattern, '{', 1) of checkPrefixConflicts (RN-01).
func cutBrace(p string) string { s, _, _ := strings.Cut(p, "{"); return s }
