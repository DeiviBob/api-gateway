package gateway

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/deivi/api-gateway/internal/apikeys"
	"github.com/deivi/api-gateway/internal/auth"
	"github.com/deivi/api-gateway/internal/catalog"
)

type oneKey struct{}

// k1 is the only key oneKey knows; gw_ + 64 hex, as RN-12 generates them.
var k1 = "gw_" + apikeys.Hash("k1")

func (oneKey) Lookup(_ context.Context, hash string) (apikeys.Record, error) {
	if hash != apikeys.Hash(k1) {
		return apikeys.Record{}, nil
	}
	return apikeys.Record{Found: true, ID: "k1", Name: "partner", IsActive: true}, nil
}

func (oneKey) Touch(context.Context, string) {}

func TestCA_09_6_APIKeyQueryParamNotForwarded(t *testing.T) {
	url, got := upstream(t)
	reg := auth.NewRegistry()
	reg.Register("apikey", auth.NewAPIKey(oneKey{}, time.Now))
	h, logs := newHandlerOpts(t, Options{Auth: reg},
		catalog.Route{ID: "k", PathPattern: "/k", AuthType: catalog.AuthAPIKey, UpstreamURL: url},
		catalog.Route{ID: "n", PathPattern: "/n", AuthType: catalog.AuthNone, UpstreamURL: url})
	for in, want := range map[string]string{
		"/k/x?api_key=" + k1:                      "/k/x",
		"/k/x?a=1&api_key=" + k1 + "&b=%2F2":      "/k/x?a=1&b=%2F2",
		"/k/x?api%5Fkey=" + k1 + "&api_key=" + k1: "/k/x",
		"/n/x?api_key=other&a=1":                  "/n/x?api_key=other&a=1", // only apikey routes consume it
	} {
		w := do(h, "GET", in)
		if w.Code != http.StatusTeapot || got.URI != want {
			t.Errorf("%s: %d, upstream got %q, want %q", in, w.Code, got.URI, want)
		}
	}
	if w := do(h, "GET", "/k/x", func(r *http.Request) { r.Header.Set("X-API-Key", k1) }); w.Code != http.StatusTeapot {
		t.Errorf("header key: %d", w.Code)
	}
	if w := do(h, "GET", "/k/x?api_key=gw_wrong"); w.Code != http.StatusUnauthorized || w.Body.String() != "unauthorized: invalid API key\n" {
		t.Errorf("wrong key: %d %q", w.Code, w.Body.String())
	}
	if bytesContain(logs.Bytes(), k1) {
		t.Error("the key reached the logs")
	}
}
