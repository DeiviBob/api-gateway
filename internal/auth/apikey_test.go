package auth

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/deivi/api-gateway/internal/apikeys"
	"github.com/deivi/api-gateway/internal/catalog"
	"github.com/deivi/api-gateway/internal/routing"
)

type fakeKeys struct {
	records map[string]apikeys.Record // by hash
	err     error
	touched []string
	lookups int
}

// key is a well-formed key of RN-12 (gw_ + 64 hex) named after name.
func key(name string) string { return "gw_" + apikeys.Hash(name) }

func (f *fakeKeys) Lookup(_ context.Context, hash string) (apikeys.Record, error) {
	f.lookups++
	if f.err != nil {
		return apikeys.Record{}, f.err
	}
	return f.records[hash], nil
}

func (f *fakeKeys) Touch(_ context.Context, id string) { f.touched = append(f.touched, id) }

func keysFixture() *fakeKeys {
	past, future := t0.Add(-time.Second), t0.Add(time.Hour)
	rec := func(id string, mut func(*apikeys.Record)) apikeys.Record {
		r := apikeys.Record{Found: true, ID: id, Name: "partner-" + id, Scopes: []string{"read"}, RateLimitRPM: 7, IsActive: true}
		if mut != nil {
			mut(&r)
		}
		return r
	}
	return &fakeKeys{records: map[string]apikeys.Record{
		apikeys.Hash(key("ok")):       rec("ok", nil),
		apikeys.Hash(key("future")):   rec("future", func(r *apikeys.Record) { r.ExpiresAt = &future }),
		apikeys.Hash(key("revoked")):  rec("revoked", func(r *apikeys.Record) { r.IsActive = false; r.ExpiresAt = &past }),
		apikeys.Hash(key("expired")):  rec("expired", func(r *apikeys.Record) { r.ExpiresAt = &past }),
		apikeys.Hash(key("orders")):   rec("orders", func(r *apikeys.Record) { r.ServiceID = "svc-orders" }),
		apikeys.Hash(key("nowscope")): rec("nowscope", func(r *apikeys.Record) { r.Scopes = nil }),
	}}
}

func keyReq(t *testing.T, header, query string) *http.Request {
	t.Helper()
	target := "/x"
	if query != "" {
		target += "?api_key=" + query
	}
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, target, nil)
	if header != "" {
		r.Header.Set("X-API-Key", header)
	}
	return r
}

func keyRoute(serviceID string, scopes ...string) *routing.Route {
	return &routing.Route{Route: catalog.Route{AuthType: catalog.AuthAPIKey, ServiceID: serviceID, AuthScopes: scopes}}
}

func newKeyProvider(keys *fakeKeys) Provider { return NewAPIKey(keys, func() time.Time { return t0 }) }

func TestCA_09_1_HeaderOrQuery(t *testing.T) {
	keys := keysFixture()
	p := newKeyProvider(keys)
	for name, r := range map[string]*http.Request{
		"header":         keyReq(t, key("ok"), ""),
		"query":          keyReq(t, "", key("ok")),
		"header wins":    keyReq(t, key("ok"), key("revoked")),
		"future expiry":  keyReq(t, key("future"), ""),
		"own service":    keyReq(t, key("orders"), ""),
		"scopes allowed": keyReq(t, key("ok"), ""),
	} {
		id, err := p.Authenticate(r, keyRoute("svc-orders"))
		if err != nil || id.UserID[:len("apikey:partner-")] != "apikey:partner-" || id.APIKeyID == "" || id.KeyRPM != 7 {
			t.Errorf("%s: %+v %v", name, id, err)
		}
	}
	id, _ := p.Authenticate(keyReq(t, key("ok"), ""), keyRoute("s", "read"))
	if id.UserID != "apikey:partner-ok" || len(id.Scopes) != 1 || id.Scopes[0] != "read" || id.APIKeyID != "ok" {
		t.Errorf("identity = %+v", id)
	}
}

func TestCA_09_2_RejectionReasons(t *testing.T) {
	p := newKeyProvider(keysFixture())
	for key, want := range map[string]string{
		"":             "unauthorized: missing API key",
		key("nope"):    "unauthorized: invalid API key",
		key("revoked"): "unauthorized: API key is revoked",
		key("expired"): "unauthorized: API key is expired",
	} {
		_, err := p.Authenticate(keyReq(t, key, ""), keyRoute("s"))
		var ae *Error
		if !errors.As(err, &ae) || ae.Status != http.StatusUnauthorized || err.Error() != want {
			t.Errorf("%q: %v, want %q", key, err, want)
		}
	}
}

func TestCA_09_2_ExpiresExactlyNow(t *testing.T) {
	keys := keysFixture()
	exp := t0
	keys.records[apikeys.Hash(key("edge"))] = apikeys.Record{Found: true, ID: "edge", Name: "edge", IsActive: true, ExpiresAt: &exp}
	if _, err := newKeyProvider(keys).Authenticate(keyReq(t, key("edge"), ""), keyRoute("s")); err == nil || err.Error() != "unauthorized: API key is expired" {
		t.Errorf("err = %v", err)
	}
}

func TestCA_09_5_TouchOnlyOnSuccess(t *testing.T) {
	keys := keysFixture()
	p := newKeyProvider(keys)
	_, _ = p.Authenticate(keyReq(t, key("ok"), ""), keyRoute("s"))
	for _, k := range []string{key("revoked"), key("expired"), key("nope"), key("orders")} {
		_, _ = p.Authenticate(keyReq(t, k, ""), keyRoute("other"))
	}
	_, _ = p.Authenticate(keyReq(t, key("ok"), ""), keyRoute("s", "admin")) // insufficient scopes is no success
	if len(keys.touched) != 1 || keys.touched[0] != "ok" {
		t.Errorf("touched = %v", keys.touched)
	}
}

func TestCA_09_8_ServiceBoundKeyBeforeScopes(t *testing.T) {
	p := newKeyProvider(keysFixture())
	reg := NewRegistry()
	reg.Register("apikey", p)
	// Another service, even with the scopes missing too: 403 for the service, checked first.
	for _, scopes := range [][]string{nil, {"read"}, {"admin"}} {
		_, _, err := reg.Authenticate(keyReq(t, key("orders"), ""), keyRoute("svc-billing", scopes...))
		var ae *Error
		if !errors.As(err, &ae) || ae.Status != http.StatusForbidden || err.Error() != "unauthorized: API key not allowed for this service" {
			t.Errorf("scopes %v: %v", scopes, err)
		}
	}
	if _, ok, err := reg.Authenticate(keyReq(t, key("orders"), ""), keyRoute("svc-orders", "read")); !ok || err != nil {
		t.Errorf("own service: %v %v", ok, err)
	}
}

func TestCA_09_9_UnboundKeyOnlyByScopes(t *testing.T) {
	reg := NewRegistry()
	reg.Register("apikey", newKeyProvider(keysFixture()))
	for _, svc := range []string{"svc-orders", "svc-billing"} {
		if _, ok, err := reg.Authenticate(keyReq(t, key("ok"), ""), keyRoute(svc, "read")); !ok || err != nil {
			t.Errorf("%s: %v %v", svc, ok, err)
		}
	}
	_, _, err := reg.Authenticate(keyReq(t, key("nowscope"), ""), keyRoute("svc-orders", "read"))
	if err == nil || err.Error() != "unauthorized: insufficient scopes" {
		t.Errorf("without scopes: %v", err)
	}
}

func TestAPIKeyStoreFailureIsInternal(t *testing.T) {
	keys := keysFixture()
	keys.err = errors.New("db down")
	_, err := newKeyProvider(keys).Authenticate(keyReq(t, key("ok"), ""), keyRoute("s"))
	var ae *Error
	if err == nil || errors.As(err, &ae) {
		t.Errorf("err = %v, want an internal error", err)
	}
}

func TestCA_09_1_MalformedKeyNeverReachesTheStore(t *testing.T) {
	// H-41: a key that cannot exist (RN-12) is refused without Redis or the database.
	hex := apikeys.Hash("x")
	keys := keysFixture()
	p := newKeyProvider(keys)
	for _, k := range []string{"gw_ok", "gw_" + hex[:63], "gw_" + hex + "0", "GW_" + hex, "gw_" + strings.ToUpper(hex), "xx_" + hex, hex, "gw_" + hex[:63] + "g"} {
		_, err := p.Authenticate(keyReq(t, k, ""), keyRoute("s"))
		var ae *Error
		if !errors.As(err, &ae) || ae.Status != http.StatusUnauthorized || err.Error() != "unauthorized: invalid API key" {
			t.Errorf("%q: %v", k, err)
		}
	}
	if keys.lookups != 0 {
		t.Errorf("%d malformed keys reached the store", keys.lookups)
	}
	if _, err := p.Authenticate(keyReq(t, key("ok"), ""), keyRoute("s")); err != nil || keys.lookups != 1 {
		t.Errorf("well-formed key: %v, %d lookups", err, keys.lookups)
	}
}
