package gateway

import (
	"errors"
	"net/http"
	"testing"

	"github.com/deivi/api-gateway/internal/auth"
	"github.com/deivi/api-gateway/internal/catalog"
	"github.com/deivi/api-gateway/internal/routing"
)

type userHeader struct{}

func (userHeader) Authenticate(r *http.Request, _ *routing.Route) (auth.Identity, error) {
	switch u := r.Header.Get("X-Test-User"); u {
	case "":
		return auth.Identity{}, auth.Unauthorized("missing test user")
	case "boom":
		return auth.Identity{}, errors.New("store down")
	default:
		return auth.Identity{UserID: u, Scopes: []string{"read"}}, nil
	}
}

// identityEcho stands in for the later stages: it shows what the context carries.
func identityEcho(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if id, ok := auth.FromContext(r.Context()); ok {
			w.Header().Set("X-Seen-User", id.UserID)
		}
		next.ServeHTTP(w, r)
	})
}

func authHandler(t *testing.T, routes ...catalog.Route) (http.Handler, *seen) {
	t.Helper()
	url, got := upstream(t)
	reg := auth.NewRegistry()
	reg.Register("test", userHeader{})
	for i := range routes {
		routes[i].UpstreamURL = url
	}
	h, _ := newHandlerOpts(t, Options{Auth: reg}, routes...)
	return h, got
}

func TestCA_10_4_PipelineUsesRegisteredProvider(t *testing.T) {
	h, got := authHandler(t,
		catalog.Route{ID: "t", PathPattern: "/t", AuthType: "test", AuthScopes: []string{"read"}},
		catalog.Route{ID: "s", PathPattern: "/s", AuthType: "test", AuthScopes: []string{"admin"}},
		catalog.Route{ID: "u", PathPattern: "/u", AuthType: "oauth2"},
		catalog.Route{ID: "n", PathPattern: "/n", AuthType: "none"})
	user := func(u string) func(*http.Request) { return func(r *http.Request) { r.Header.Set("X-Test-User", u) } }
	cases := []struct {
		path, user string
		code       int
		body       string
	}{
		{"/t", "ana", http.StatusTeapot, "body from upstream"},
		{"/t", "", http.StatusUnauthorized, "unauthorized: missing test user\n"},
		{"/s", "ana", http.StatusForbidden, "unauthorized: insufficient scopes\n"},
		{"/u", "ana", http.StatusUnauthorized, "unauthorized: unsupported auth type\n"},
		{"/t", "boom", http.StatusInternalServerError, "internal error\n"},
		{"/n", "", http.StatusTeapot, "body from upstream"},
	}
	for _, c := range cases {
		got.URI = ""
		w := do(h, "GET", c.path, user(c.user))
		reached := got.URI != ""
		if w.Code != c.code || w.Body.String() != c.body || reached != (c.code == http.StatusTeapot) {
			t.Errorf("%s as %q: %d %q (upstream reached %v)", c.path, c.user, w.Code, w.Body.String(), reached)
		}
	}
}

func TestCA_10_5_IdentityReachesLaterStages(t *testing.T) {
	url, _ := upstream(t)
	reg := auth.NewRegistry()
	reg.Register("test", userHeader{})
	tbl := routing.NewTable(1, []catalog.Route{
		{ID: "t", PathPattern: "/t", AuthType: "test", UpstreamURL: url, ServiceActive: true},
		{ID: "n", PathPattern: "/n", AuthType: "none", UpstreamURL: url, ServiceActive: true},
	})
	h := routeMatch(fixedTables{tbl}, authenticate(reg, nil, identityEcho(http.NotFoundHandler())))
	if w := do(h, "GET", "/t", func(r *http.Request) { r.Header.Set("X-Test-User", "ana") }); w.Header().Get("X-Seen-User") != "ana" {
		t.Errorf("identity not in the context: %v", w.Header())
	}
	if w := do(h, "GET", "/n"); w.Header().Get("X-Seen-User") != "" {
		t.Error("none route carries an identity")
	}
}

func TestCA_01_9_AnonymousNeverReachesTheProtectedPattern(t *testing.T) {
	// H-50: /x/{id} is public and /x/{id}/orders is not; both have the static prefix /x/ and weight 100.
	pub := catalog.Route{ID: "pub", PathPattern: "/x/{id}", AuthType: "none", Weight: 100}
	priv := catalog.Route{ID: "priv", PathPattern: "/x/{id}/orders", AuthType: "test", Weight: 100}
	for name, routes := range map[string][]catalog.Route{"public first": {pub, priv}, "private first": {priv, pub}} {
		h, got := authHandler(t, routes...)
		for range 1000 {
			*got = seen{}
			if w := do(h, "GET", "/x/1/orders"); w.Code != http.StatusUnauthorized || got.URI != "" {
				t.Fatalf("%s: anonymous GET /x/1/orders answered %d and reached the upstream with %q", name, w.Code, got.URI)
			}
		}
		if w := do(h, "GET", "/x/1/orders", func(r *http.Request) { r.Header.Set("X-Test-User", "ana") }); w.Code != http.StatusTeapot {
			t.Errorf("%s: authenticated GET /x/1/orders answered %d", name, w.Code)
		}
		if w := do(h, "GET", "/x/1"); w.Code != http.StatusTeapot {
			t.Errorf("%s: anonymous GET /x/1 answered %d", name, w.Code)
		}
	}
}

func TestCA_01_12_AnonymousNeverReachesThePatternWithoutSuffix(t *testing.T) {
	// H-57: /r/{id} is protected and /r/{id}.pdf is not; same static prefix /r/ and weight 100.
	priv := catalog.Route{ID: "priv", PathPattern: "/r/{id}", AuthType: "test", Weight: 100}
	pub := catalog.Route{ID: "pub", PathPattern: "/r/{id}.pdf", AuthType: "none", Weight: 100}
	for name, routes := range map[string][]catalog.Route{"private first": {priv, pub}, "public first": {pub, priv}} {
		h, got := authHandler(t, routes...)
		for range 1000 {
			*got = seen{}
			if w := do(h, "GET", "/r/42"); w.Code != http.StatusUnauthorized || got.URI != "" {
				t.Fatalf("%s: anonymous GET /r/42 answered %d and reached the upstream with %q", name, w.Code, got.URI)
			}
		}
		if w := do(h, "GET", "/r/42.pdf"); w.Code != http.StatusTeapot {
			t.Errorf("%s: anonymous GET /r/42.pdf answered %d", name, w.Code)
		}
	}
}

func TestCA_01_13_TrailingSlashOfTheProtectedPatternDoesNotCount(t *testing.T) {
	// H-61: without the slash the path used to fall to the public /x/{id}.
	pub := catalog.Route{ID: "pub", PathPattern: "/x/{id}", AuthType: "none", Weight: 100}
	priv := catalog.Route{ID: "priv", PathPattern: "/x/{id}/orders/", AuthType: "test", Weight: 100}
	h, got := authHandler(t, pub, priv)
	for _, path := range []string{"/x/1/orders", "/x/1/orders/"} {
		*got = seen{}
		if w := do(h, "GET", path); w.Code != http.StatusUnauthorized || got.URI != "" {
			t.Errorf("anonymous GET %s answered %d and reached the upstream with %q", path, w.Code, got.URI)
		}
	}
	*got = seen{}
	if w := do(h, "GET", "/x/1/orders", func(r *http.Request) { r.Header.Set("X-Test-User", "ana") }); w.Code != http.StatusTeapot || got.URI != "/x/1/orders" {
		t.Errorf("authenticated GET /x/1/orders answered %d, upstream got %q (the path must not change)", w.Code, got.URI)
	}
}
