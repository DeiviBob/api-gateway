package catalog

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

const specBody = `{
  "info": {"version": "2.0.1"},
  "paths": {
    "/": {"get": {}},
    "/orders": {"parameters": [], "summary": "s", "description": "d", "servers": [], "get": {}, "POST": {}, "x-foo": {}},
    "/orders/{id}": {"delete": {}}
  }
}`

func serve(t *testing.T, status int, body string) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/openapi.json" {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func pairs(prefix string, rs []DiscoveredRoute) []string {
	var out []string
	for _, r := range rs {
		out = append(out, r.Method+" "+withPrefix(prefix, r.PathPattern))
	}
	return out
}

func TestCA_17_1_And_17_4_PathPatternAndIgnoredKeys(t *testing.T) {
	url := serve(t, 200, specBody)
	cases := map[string][]string{
		"/api/v1/orders": {"GET /api/v1/orders", "GET /api/v1/orders/orders", "POST /api/v1/orders/orders", "DELETE /api/v1/orders/orders/{id}"},
		"":               {"GET /", "GET /orders", "POST /orders", "DELETE /orders/{id}"},
	}
	got, version, err := discover(context.Background(), http.DefaultClient, url, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if version != "2.0.1" {
		t.Errorf("version = %q", version)
	}
	for prefix, want := range cases {
		if g := pairs(prefix, got); !slices.Equal(g, want) {
			t.Errorf("prefix %q: got %v, want %v", prefix, g, want)
		}
	}
}

func TestCA_17_5_DownloadFailures(t *testing.T) {
	slow := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
		}
	}))
	defer slow.Close()

	cases := map[string]struct {
		url    string
		client *http.Client
		maxLen int64
	}{
		"status": {serve(t, 404, "nope"), http.DefaultClient, 1 << 20},
		"500":    {serve(t, 500, "{}"), http.DefaultClient, 1 << 20},
		"json":   {serve(t, 200, "{not json"), http.DefaultClient, 1 << 20},
		// Port 1 is never listened on; a closed httptest server's port could be reused by the servers below.
		"network":  {"http://127.0.0.1:1", http.DefaultClient, 1 << 20},
		"timeout":  {slow.URL, &http.Client{Timeout: 50 * time.Millisecond}, 1 << 20},
		"too big":  {serve(t, 200, specBody), http.DefaultClient, 10},
		"no paths": {serve(t, 200, `{"info":{}}`), http.DefaultClient, 1 << 20},
		// "x" would become /apix with a prefix, outside its segment (H-01 of the sixth verification)
		"path without slash": {serve(t, 200, `{"paths":{"x":{"get":{}}}}`), http.DefaultClient, 1 << 20},
	}
	for name, c := range cases {
		_, _, err := discover(context.Background(), c.client, c.url, c.maxLen)
		if name == "no paths" { // a valid spec with no operations is not a failure
			if err != nil {
				t.Errorf("%s: %v", name, err)
			}
			continue
		}
		if !errors.Is(err, ErrDiscovery) || !strings.HasPrefix(err.Error(), "registration failed: ") {
			t.Errorf("%s: err = %v", name, err)
		}
		if strings.Contains(err.Error(), c.url) {
			t.Errorf("%s: reason leaks the url: %v", name, err)
		}
	}
}

// B-15: a key without "/" fails; under "/api" it would have become /apix.
func TestCA_17_5_PathWithoutSlash(t *testing.T) {
	url := serve(t, 200, `{"paths":{"x":{"get":{}}}}`)
	_, _, err := discover(context.Background(), http.DefaultClient, url, 1<<20)
	if err == nil || err.Error() != `registration failed: invalid path "x"` {
		t.Errorf("err = %v", err)
	}
}

func TestCA_17_5_PathWithUnbalancedBraces(t *testing.T) {
	for _, path := range []string{"/x/{id", "/x/id}", "/x//y", "/x/./y", "/x/.."} { // C-08: empty, "." and ".." too
		url := serve(t, 200, `{"paths":{"`+path+`":{"get":{}}}}`)
		_, _, err := discover(context.Background(), http.DefaultClient, url, 1<<20)
		if want := fmt.Sprintf("registration failed: invalid path %q", path); err == nil || err.Error() != want {
			t.Errorf("%s: err = %v, want %s", path, err, want)
		}
	}
}

func TestCA_17_1_DownloadTimeoutIs10s(t *testing.T) {
	if got := NewRegistry(nil, 1).HTTP.Timeout; got != 10*time.Second {
		t.Errorf("openapi.json timeout = %v, want 10s", got)
	}
}

func TestCA_17_3_ExtensionsFillTheRouteOrDefault(t *testing.T) {
	body, err := os.ReadFile("testdata/orders_openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	got, _, err := discover(context.Background(), http.DefaultClient, serve(t, 200, string(body)), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	byPath := map[string]DiscoveredRoute{}
	for _, d := range got {
		byPath[d.Method+" "+d.PathPattern] = d
	}
	if len(got) != 3 {
		t.Fatalf("routes = %v", pairs("", got))
	}
	orders, reports, health := byPath["GET /orders"], byPath["GET /reports"], byPath["GET /health"]
	if orders.AuthType != AuthJWT || !slices.Equal(orders.AuthScopes, []string{"read:orders"}) || orders.RateLimitRPM != 60 ||
		orders.TimeoutMS != 3000 || len(orders.Filters) != 1 || orders.Filters[0].Name != "InjectUserHeaders" || orders.RetryCount != 2 {
		t.Errorf("orders = %+v", orders)
	}
	if reports.AuthType != AuthAPIKey || !slices.Equal(reports.AuthScopes, []string{"read:reports"}) || reports.RateLimitRPM != 0 ||
		reports.TimeoutMS != 5000 || len(reports.Filters) != 0 || reports.RetryCount != 2 {
		t.Errorf("reports = %+v", reports)
	}
	if health.AuthType != AuthNone || len(health.AuthScopes) != 0 || health.TimeoutMS != 5000 {
		t.Errorf("health = %+v", health)
	}
	// Without extensions, every default of RN-24: jwt, no scopes, no limit, 5000 ms, no filters.
	got, _, err = discover(context.Background(), http.DefaultClient, serve(t, 200, `{"paths":{"/a":{"get":{"summary":"s"}}}}`), 1<<20)
	if err != nil || len(got) != 1 {
		t.Fatalf("%v, %v", got, err)
	}
	if d := got[0]; d.AuthType != AuthJWT || d.AuthScopes == nil || len(d.AuthScopes) != 0 || d.RateLimitRPM != 0 || d.TimeoutMS != 5000 ||
		d.Filters == nil || len(d.Filters) != 0 || d.RetryCount != 2 || !d.StripPrefix {
		t.Errorf("defaults = %+v", d)
	}
}

func TestCA_17_6_InvalidExtension(t *testing.T) {
	for op, ext := range map[string]string{
		`{"x-gateway-auth":"basic"}`:                  "x-gateway-auth",
		`{"x-gateway-auth":7}`:                        "x-gateway-auth",
		`{"x-gateway-scopes":"read"}`:                 "x-gateway-scopes",
		`{"x-gateway-scopes":[1]}`:                    "x-gateway-scopes",
		`{"x-gateway-rate-limit":-1}`:                 "x-gateway-rate-limit",
		`{"x-gateway-rate-limit":1.5}`:                "x-gateway-rate-limit",
		`{"x-gateway-rate-limit":"60"}`:               "x-gateway-rate-limit",
		`{"x-gateway-timeout":-1}`:                    "x-gateway-timeout",
		`{"x-gateway-filters":[{"name":""}]}`:         "x-gateway-filters",
		`{"x-gateway-filters":{"name":"X"}}`:          "x-gateway-filters",
		`{"x-gateway-timeout":10,"x-gateway-auth":1}`: "x-gateway-auth",
	} {
		url := serve(t, 200, `{"paths":{"/orders/{id}":{"parameters":[],"delete":`+op+`}}}`)
		_, _, err := discover(context.Background(), http.DefaultClient, url, 1<<20)
		if want := "registration failed: invalid " + ext + " in DELETE /orders/{id}"; !errors.Is(err, ErrDiscovery) || err.Error() != want {
			t.Errorf("%s: err = %v, want %q", op, err, want)
		}
	}
	// Two keys of one method would be two sets of extensions for one route.
	url := serve(t, 200, `{"paths":{"/a":{"get":{},"GET":{}}}}`)
	if _, _, err := discover(context.Background(), http.DefaultClient, url, 1<<20); err == nil || err.Error() != "registration failed: duplicate operation GET /a" {
		t.Errorf("err = %v", err)
	}
	// An operation that is not an object cannot carry extensions either.
	url = serve(t, 200, `{"paths":{"/a":{"get":"x"}}}`)
	if _, _, err := discover(context.Background(), http.DefaultClient, url, 1<<20); err == nil || err.Error() != "registration failed: invalid operation GET /a" {
		t.Errorf("err = %v", err)
	}
}

func TestCA_17_5_TooManyOperations(t *testing.T) {
	// T-78 (H-30): a huge spec would hold the register transaction and the config_state lock.
	spec := func(n int) string {
		paths := make([]string, n)
		for i := range paths {
			paths[i] = fmt.Sprintf(`"/p%d":{"get":{}}`, i)
		}
		return `{"paths":{` + strings.Join(paths, ",") + `}}`
	}
	if _, _, err := discover(context.Background(), http.DefaultClient, serve(t, 200, spec(maxOperations)), 1<<30); err != nil {
		t.Fatalf("%d operations: %v", maxOperations, err)
	}
	_, _, err := discover(context.Background(), http.DefaultClient, serve(t, 200, spec(maxOperations+1)), 1<<30)
	if err == nil || err.Error() != "registration failed: too many operations" {
		t.Errorf("%d operations: err = %v", maxOperations+1, err)
	}
}

func TestCA_17_5_TwoOperationsWithTheSamePattern(t *testing.T) {
	// C-08 (H-70): /x/{id} and /x/{oid}/ are one pattern (CA-02.1); with a method in common the spec has two
	// routes for the same paths, and the weight would split their auth.
	url := serve(t, 200, `{"paths":{"/x/{id}":{"get":{}},"/x/{oid}/":{"get":{"x-gateway-auth":"none"},"post":{}}}}`)
	_, _, err := discover(context.Background(), http.DefaultClient, url, 1<<20)
	if err == nil || err.Error() != "registration failed: duplicate operation GET /x/{oid}/" {
		t.Errorf("err = %v", err)
	}
	url = serve(t, 200, `{"paths":{"/x/{id}":{"get":{}},"/x/{oid}/":{"post":{}}}}`) // no method in common
	if _, _, err := discover(context.Background(), http.DefaultClient, url, 1<<20); err != nil {
		t.Errorf("err = %v", err)
	}
}
