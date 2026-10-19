package routing

import (
	"errors"
	"testing"

	"github.com/deivi/api-gateway/internal/catalog"
)

func route(pattern string, methods ...string) catalog.Route {
	return catalog.Route{ID: pattern, PathPattern: pattern, AllowedMethods: methods, ServiceActive: true}
}

func lookup(tbl *Table, method, path string) (*Route, bool) {
	return tbl.Lookup(method, "", path)
}

func TestCA_01_1_LongestPrefixWins(t *testing.T) {
	tbl := NewTable(1, []catalog.Route{route("/api/v1/users"), route("/api/v1/users/admin")})
	got, ok := lookup(tbl, "GET", "/api/v1/users/admin/settings")
	if !ok || got.PathPattern != "/api/v1/users/admin" {
		t.Fatalf("got %v, %v", got, ok)
	}
}

func TestCA_01_2_PrefixEndsOnSegmentBoundary(t *testing.T) {
	tbl := NewTable(1, []catalog.Route{route("/api/v1/users")})
	if _, ok := lookup(tbl, "GET", "/api/v1/usersettings"); ok {
		t.Fatal("matched mid-segment")
	}
	for _, p := range []string{"/api/v1/users", "/api/v1/users/", "/api/v1/users/7"} {
		if _, ok := lookup(tbl, "GET", p); !ok {
			t.Errorf("%s did not match", p)
		}
	}
}

func TestCA_01_3_MethodFilterIgnoresCase(t *testing.T) {
	tbl := NewTable(1, []catalog.Route{route("/a", "get")})
	if _, ok := lookup(tbl, "GET", "/a"); !ok {
		t.Error("GET should match")
	}
	if _, ok := lookup(tbl, "POST", "/a"); ok {
		t.Error("POST should be discarded")
	}
}

func TestCA_01_3_MethodNeverFallsBackToAShorterPattern(t *testing.T) {
	// C-05: the most specific pattern decides; a method it refuses is a 404, not another route's answer.
	tbl := NewTable(1, []catalog.Route{route("/a/b", "GET"), route("/")})
	if _, ok := lookup(tbl, "POST", "/a/b"); ok {
		t.Error("POST fell back to /")
	}
	if got, ok := lookup(tbl, "POST", "/other"); !ok || got.PathPattern != "/" {
		t.Errorf("POST /other: got %v, %v", got, ok)
	}
	// Routes of the same pattern still answer for each other's methods (CA-02.4).
	tbl = NewTable(1, []catalog.Route{route("/a/{id}", "GET"), route("/a/{x}", "POST")})
	if got, ok := lookup(tbl, "POST", "/a/1"); !ok || got.PathPattern != "/a/{x}" {
		t.Errorf("got %v, %v", got, ok)
	}
}

func TestCA_01_4_EmptyMethodsAcceptAny(t *testing.T) {
	tbl := NewTable(1, []catalog.Route{route("/a")})
	for _, m := range []string{"GET", "DELETE", "PATCH"} {
		if _, ok := lookup(tbl, m, "/a"); !ok {
			t.Errorf("%s should match", m)
		}
	}
}

func TestCA_01_5_StaticPrefix(t *testing.T) {
	for pattern, want := range map[string]string{
		"/api/v1/users/{id}/orders": "/api/v1/users/",
		"/api/v1/users":             "/api/v1/users",
		"/{x}":                      "/",
		"/a/b{id}":                  "/a/b",
		"/api/v1/users/":            "/api/v1/users", // CA-01.13
		"/":                         "/",
	} {
		if got, _ := parsePattern(pattern); got != want {
			t.Errorf("static prefix of %q = %q, want %q", pattern, got, want)
		}
	}
	tbl := NewTable(1, []catalog.Route{route("/api/v1/users/{id}/orders")})
	if _, ok := lookup(tbl, "GET", "/api/v1/users/42/orders"); !ok {
		t.Error("placeholder must not be validated or extracted")
	}
}

func patternRoute(id, pattern, authType string, methods ...string) catalog.Route {
	r := route(pattern, methods...)
	r.ID, r.AuthType, r.Weight = id, catalog.AuthType(authType), 100
	return r
}

func TestCA_01_9_MoreSpecificPatternAlwaysWins(t *testing.T) {
	// H-50: the two routes share the static prefix /x/ but not their auth; the order must not matter.
	pub, priv := patternRoute("pub", "/x/{id}", "none"), patternRoute("priv", "/x/{id}/orders", "jwt")
	for name, routes := range map[string][]catalog.Route{"public first": {pub, priv}, "private first": {priv, pub}} {
		tbl := seeded(NewTable(1, routes))
		for range 1000 {
			if got, ok := lookup(tbl, "GET", "/x/1/orders"); !ok || got.ID != "priv" {
				t.Fatalf("%s: GET /x/1/orders went to %v, %v", name, got, ok)
			}
		}
		for path, want := range map[string]string{"/x/1": "pub", "/x/1/orders/9": "priv", "/x/1/other": "pub"} {
			if got, ok := lookup(tbl, "GET", path); !ok || got.ID != want {
				t.Errorf("%s: %s got %v, %v; want %s", name, path, got, ok, want)
			}
		}
	}
}

func TestCA_01_10_PatternMatchesBySegments(t *testing.T) {
	for _, c := range []struct {
		pattern, path string
		want          bool
	}{
		{"/x/{id}", "/x/1", true},
		{"/x/{id}", "/x/", false}, // a placeholder needs a non-empty segment
		{"/x/{id}", "/x", false},
		{"/x/{id}", "/x/1/2/3", true}, // the path may have more segments
		{"/x/{id}/orders", "/x/1/orders", true},
		{"/x/{id}/orders", "/x/1/orders/9", true},
		{"/x/{id}/orders", "/x/1/order", false},
		{"/x/{id}/orders", "/x/1/ORDERS", false}, // literals are case sensitive
		{"/x/{id}/orders", "/x/1", false},
		{"/v{n}/items", "/v2/items", true}, // S-36: a mid-segment placeholder
		{"/v{n}/items", "/v/items", false}, // C-07: the placeholder needs a character after "v"
		{"/v{n}/items", "/w2/items", false},
		{"/a/b{id}", "/a/b123", true},
		{"/x/", "/x/", true},
		{"/x/", "/x/1", true},
		{"/x/", "/x", true}, // C-07: the trailing slash of a pattern does not count
		{"/x/{id}/orders/", "/x/1/orders", true},
		{"/r/{id}.pdf", "/r/42.pdf", true}, // C-07: the text after "}" is a literal too
		{"/r/{id}.pdf", "/r/42", false},
		{"/r/{id}.pdf", "/r/12345", false}, // long enough, but without the suffix
		{"/x/{id}/v{n}", "/x/1/w2", false}, // a placeholder segment checks its literal after the static prefix too
		{"/r/{id}.pdf", "/r/.pdf", false},  // a placeholder needs at least one character
		{"/r/a{id}b", "/r/ab", false},
		{"/r/a{id}b", "/r/a1b", true},
		{"/r/{a}-{b}", "/r/1-2", true}, // between the first "{" and the last "}" anything goes
		{"/r/{a}-{b}", "/r/12", true},
		{"/r/{a}-{b}.json", "/r/1-2.xml", false},
		{"/", "/anything/at/all", true},
		{"/api/v1/users", "/api/v1/usersettings", false},
		{"/api/v1/users", "/api/v1/users/7", true},
	} {
		tbl := NewTable(1, []catalog.Route{route(c.pattern)})
		if _, ok := lookup(tbl, "GET", c.path); ok != c.want {
			t.Errorf("%s vs %s: matched %v, want %v", c.pattern, c.path, ok, c.want)
		}
	}
}

func TestCA_01_10_TiesGoToTheMoreSpecificPattern(t *testing.T) {
	for _, c := range []struct {
		name, path, want string
		patterns         []string
	}{
		{"more segments", "/x/1/orders", "/x/{id}/orders", []string{"/x/{id}", "/x/{id}/orders"}},
		{"literal over placeholder", "/x/1/orders/9", "/x/{id}/orders/{o}", []string{"/x/{id}/{y}/{o}", "/x/{id}/orders/{o}"}},
		{"longer literal in a placeholder segment", "/x/1/v2", "/x/{id}/v{n}", []string{"/x/{id}/{y}", "/x/{id}/v{n}"}},
		{"more literal characters", "/r/42.pdf", "/r/{id}.pdf", []string{"/r/{id}", "/r/{id}.pdf"}},
		{"more literal characters in the middle", "/r/1-x", "/r/{a}-{b}x", []string{"/r/{a}-{b}", "/r/{a}-{b}x"}},
		// C-08: the text between placeholders takes anything, so it does not make a pattern more specific;
		// /p/{a}x is inside /p/{a}-{b} and wins (RN-29).
		{"contained over text between placeholders", "/p/1-x", "/p/{a}x", []string{"/p/{a}-{b}", "/p/{a}x"}},
		{"S-37: fixed order between shapes", "/p/1.2x", "/p/{a}-{b}x", []string{"/p/{a}.{b}x", "/p/{a}-{b}x"}},
		{"longer prefix first", "/x/me", "/x/me", []string{"/x/{id}", "/x/me"}},
	} {
		for _, order := range [][]string{c.patterns, {c.patterns[1], c.patterns[0]}} {
			routes := make([]catalog.Route, len(order))
			for i, p := range order {
				routes[i] = patternRoute(p, p, "none")
			}
			if got, ok := lookup(NewTable(1, routes), "GET", c.path); !ok || got.ID != c.want {
				t.Errorf("%s (%v): got %v, %v; want %s", c.name, order, got, ok, c.want)
			}
		}
	}
}

func TestCA_01_12_TextAfterPlaceholderSplitsThePattern(t *testing.T) {
	// H-57: /r/{id} and /r/{id}.pdf share the static prefix /r/ but not their auth.
	priv, pub := patternRoute("priv", "/r/{id}", "jwt"), patternRoute("pub", "/r/{id}.pdf", "none")
	for name, routes := range map[string][]catalog.Route{"private first": {priv, pub}, "public first": {pub, priv}} {
		tbl := seeded(NewTable(1, routes))
		for range 1000 {
			if got, ok := lookup(tbl, "GET", "/r/42"); !ok || got.ID != "priv" {
				t.Fatalf("%s: GET /r/42 went to %v, %v", name, got, ok)
			}
		}
		if got, ok := lookup(tbl, "GET", "/r/42.pdf"); !ok || got.ID != "pub" {
			t.Errorf("%s: GET /r/42.pdf got %v, %v", name, got, ok)
		}
	}
}

func TestCA_01_13_TrailingSlashOfThePatternDoesNotCount(t *testing.T) {
	// H-61: without the slash, the path used to fall to the less specific public route.
	for _, c := range []struct{ pub, priv, path string }{
		{"/x/{id}", "/x/{id}/orders/", "/x/1/orders"},
		{"/x/{id}", "/x/{id}/orders/", "/x/1/orders/"},
		{"/api/v1", "/api/v1/admin/", "/api/v1/admin"},
	} {
		routes := []catalog.Route{patternRoute("pub", c.pub, "none"), patternRoute("priv", c.priv, "jwt")}
		for _, order := range [][]catalog.Route{routes, {routes[1], routes[0]}} {
			if got, ok := lookup(NewTable(1, order), "GET", c.path); !ok || got.ID != "priv" {
				t.Errorf("%s with %s and %s: got %v, %v", c.path, c.pub, c.priv, got, ok)
			}
		}
	}
}

func TestCA_01_11_MethodRefusedByTheMostSpecificPatternIs404(t *testing.T) {
	pub := patternRoute("pub", "/x/{id}", "none", "GET", "POST")
	priv := patternRoute("priv", "/x/{id}/orders", "jwt", "GET")
	for _, routes := range [][]catalog.Route{{pub, priv}, {priv, pub}} {
		tbl := NewTable(1, routes)
		if got, ok := lookup(tbl, "POST", "/x/1/orders"); ok {
			t.Fatalf("POST /x/1/orders went to %s", got.ID)
		}
		if got, ok := lookup(tbl, "POST", "/x/1"); !ok || got.ID != "pub" {
			t.Errorf("POST /x/1: got %v, %v", got, ok)
		}
	}
}

func TestCA_01_6_InactiveServiceNotInTable(t *testing.T) {
	r := route("/a")
	r.ServiceActive = false
	if _, ok := lookup(NewTable(1, []catalog.Route{r}), "GET", "/a"); ok {
		t.Fatal("inactive service routed")
	}
}

func TestCA_01_7_Normalize(t *testing.T) {
	for in, want := range map[string]string{
		"/api/v1/public/../admin": "/api/v1/admin",
		"/api//v1/./users":        "/api/v1/users",
		"/../x":                   "/x",
		"/../../x":                "/x",
		"":                        "/",
		"/a/b/":                   "/a/b/",
		"/a/..":                   "/",
	} {
		got, _, err := Normalize(in)
		if err != nil || got != want {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
}

func TestCA_01_8_EncodedSlashAndDotRejected(t *testing.T) {
	for _, in := range []string{"/a%2Fb", "/a%2fb", "/a/%2E%2E/b", "/a/%2e/b", "/a/..;/b", "/admin;x", `/a\b`, "/a%5c..", "/a%5C", "/a%00"} {
		if _, _, err := Normalize(in); !errors.Is(err, ErrInvalidPath) {
			t.Errorf("Normalize(%q) err = %v", in, err)
		}
	}
	for in, want := range map[string]string{"/a%20b": "/a b", "/orders/%61dmin": "/orders/admin", "/a%252Fb": "/a%2Fb", "/files/a%3Bb": "/files/a;b"} {
		if got, _, err := Normalize(in); err != nil || got != want {
			t.Errorf("other escapes are decoded: Normalize(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"/a%zz", "/a%4", "/a%"} {
		if _, _, err := Normalize(in); !errors.Is(err, ErrInvalidPath) {
			t.Errorf("bad escape %q: err = %v", in, err)
		}
	}
}
