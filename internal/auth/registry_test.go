package auth

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/deivi/api-gateway/internal/catalog"
	"github.com/deivi/api-gateway/internal/routing"
)

// headerProvider is the test provider of CA-10.4: it trusts an X-Test-User header.
type headerProvider struct{}

func (headerProvider) Authenticate(r *http.Request, _ *routing.Route) (Identity, error) {
	u := r.Header.Get("X-Test-User")
	if u == "" {
		return Identity{}, Unauthorized("missing test user")
	}
	return Identity{UserID: u, Scopes: []string{"read", "write"}}, nil
}

func route(authType string, scopes ...string) *routing.Route {
	return &routing.Route{Route: catalog.Route{AuthType: catalog.AuthType(authType), AuthScopes: scopes}}
}

func req(t *testing.T, user string) *http.Request {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
	if user != "" {
		r.Header.Set("X-Test-User", user)
	}
	return r
}

func TestCA_10_1_NoneDoesNothing(t *testing.T) {
	reg := NewRegistry()
	// Even with scopes declared, none means no auth stage at all.
	id, ok, err := reg.Authenticate(req(t, ""), route("none", "admin"))
	if err != nil || ok || id.UserID != "" {
		t.Errorf("got %+v %v %v", id, ok, err)
	}
}

func TestCA_10_2_UnknownTypeFailsClosed(t *testing.T) {
	reg := NewRegistry()
	for _, typ := range []string{"oauth2", "", "JWT"} {
		_, ok, err := reg.Authenticate(req(t, "u"), route(typ))
		var ae *Error
		if ok || !errors.As(err, &ae) || ae.Status != http.StatusUnauthorized || err.Error() != "unauthorized: unsupported auth type" {
			t.Errorf("%q: ok=%v err=%v", typ, ok, err)
		}
	}
}

func TestCA_10_3_AllScopesRequired(t *testing.T) {
	reg := NewRegistry()
	reg.Register("test", headerProvider{})
	cases := []struct {
		scopes []string
		ok     bool
	}{
		{nil, true},
		{[]string{"read"}, true},
		{[]string{"read", "write"}, true},
		{[]string{"read", "admin"}, false},
		{[]string{"admin"}, false},
	}
	for _, c := range cases {
		_, ok, err := reg.Authenticate(req(t, "ana"), route("test", c.scopes...))
		var ae *Error
		switch {
		case c.ok && (err != nil || !ok):
			t.Errorf("%v: ok=%v err=%v", c.scopes, ok, err)
		case !c.ok && (!errors.As(err, &ae) || ae.Status != http.StatusForbidden || err.Error() != "unauthorized: insufficient scopes"):
			t.Errorf("%v: err=%v", c.scopes, err)
		}
	}
}

func TestCA_10_4_NewProviderTypePlugsIn(t *testing.T) {
	reg := NewRegistry()
	reg.Register("test", headerProvider{})
	id, ok, err := reg.Authenticate(req(t, "ana"), route("test"))
	if err != nil || !ok || id.UserID != "ana" {
		t.Errorf("got %+v %v %v", id, ok, err)
	}
	_, _, err = reg.Authenticate(req(t, ""), route("test"))
	if err == nil || err.Error() != "unauthorized: missing test user" {
		t.Errorf("provider error = %v", err)
	}
	if !reg.Has("test") || !reg.Has("none") || reg.Has("jwt") {
		t.Error("Has does not reflect the registered types")
	}
}

func TestCA_10_5_IdentityInContext(t *testing.T) {
	if _, ok := FromContext(context.Background()); ok {
		t.Fatal("identity in an empty context")
	}
	want := Identity{UserID: "ana", Scopes: []string{"read"}}
	got, ok := FromContext(WithIdentity(context.Background(), want))
	if !ok || got.UserID != "ana" || len(got.Scopes) != 1 {
		t.Errorf("got %+v %v", got, ok)
	}
}

func TestHasScopes(t *testing.T) {
	if !HasScopes([]string{"a", "b"}, nil) || !HasScopes([]string{"a", "b"}, []string{"b", "a"}) ||
		HasScopes(nil, []string{"a"}) || HasScopes([]string{"a"}, []string{"a", "b"}) {
		t.Error("HasScopes does not require all")
	}
}
