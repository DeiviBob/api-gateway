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
	// A discarded route lets a shorter one answer.
	tbl = NewTable(1, []catalog.Route{route("/a/b", "GET"), route("/")})
	if got, ok := lookup(tbl, "POST", "/a/b"); !ok || got.PathPattern != "/" {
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
	} {
		if got := staticPrefix(pattern); got != want {
			t.Errorf("staticPrefix(%q) = %q, want %q", pattern, got, want)
		}
	}
	tbl := NewTable(1, []catalog.Route{route("/api/v1/users/{id}/orders")})
	if _, ok := lookup(tbl, "GET", "/api/v1/users/42/anything"); !ok {
		t.Error("placeholder must not be validated or extracted")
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
