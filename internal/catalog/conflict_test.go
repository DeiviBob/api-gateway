package catalog

import (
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
		// C-07: a prefix that ends inside a placeholder segment covers every path that starts with it.
		{"/api/v{n}/orders", "/api/v1/orders", true},
		{"/api/v1/orders/x", "/api/v{n}/orders", true},
		{"/api/v{n}", "/api/va{m}", true},
		{"/api/v{n}", "/api/users", false},
		{"/api/v{n}", "/api/v", false}, // the literal v is not v plus at least one character
		{"/api/v{n}", "/api/v/{id}", false},
		{"/api/v{n}", "/api/v{m}/x", false}, // same static prefix
		{"/x/", "/x", false},                // the trailing slash does not count: identical
		{"/x/", "/x/y", true},
	}
	for _, c := range cases {
		if got := nested(prefixKey(c.a), prefixKey(c.b)); got != c.want {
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

func TestRN_27_ConflictingUnderAMidSegmentPlaceholder(t *testing.T) {
	// C-07 (H-58): /api/v{n}/orders takes /api/v1/orders/..., so it nests like a shorter prefix.
	versions := []servicePrefixes{{"versions", set(prefixKey("/api/v{n}/orders"))}}
	for _, c := range []struct {
		name string
		own  map[string]bool
		want string
	}{
		{"under it", set(prefixKey("/api/v1/orders/x")), "versions"},
		{"canary with the same pattern", set(prefixKey("/api/v{n}/orders")), ""},
		{"deeper route the other lacks", set(prefixKey("/api/v{n}/orders"), prefixKey("/api/v1/orders")), "versions"},
		{"beside it", set(prefixKey("/api/users")), ""},
	} {
		if got := conflicting(c.own, versions); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestRN_29_HeadCountsAsGet(t *testing.T) {
	cases := []struct {
		a, b []string
		want bool
	}{
		{[]string{"GET"}, []string{"HEAD"}, true}, // C-09: a HEAD runs the GET handler upstream
		{[]string{"HEAD"}, []string{"GET"}, true},
		{[]string{"head"}, []string{"get"}, true},
		{[]string{"HEAD"}, []string{"GET", "PUT"}, true},
		{[]string{"HEAD"}, []string{"HEAD"}, true},
		{[]string{"HEAD"}, nil, true}, // an empty list takes every method
		{[]string{"HEAD"}, []string{"POST"}, false},
		{[]string{"GET"}, []string{"POST"}, false},
		{[]string{"PUT"}, []string{"DELETE"}, false},
	}
	for _, c := range cases {
		if got := shareMethod(c.a, c.b, true); got != c.want {
			t.Errorf("shareMethod(%v, %v) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
	if shareMethod([]string{"GET"}, []string{"HEAD"}, false) { // B-37: only the auth folds HEAD (CA-17.9)
		t.Error("HEAD and GET share a method outside RN-29")
	}
}
