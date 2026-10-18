package catalog

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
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

func pairs(rs []DiscoveredRoute) []string {
	var out []string
	for _, r := range rs {
		out = append(out, r.Method+" "+r.PathPattern)
	}
	return out
}

func TestCA_17_1_And_17_4_PathPatternAndIgnoredKeys(t *testing.T) {
	url := serve(t, 200, specBody)
	cases := map[string][]string{
		"/api/v1/orders": {"GET /api/v1/orders", "GET /api/v1/orders/orders", "POST /api/v1/orders/orders", "DELETE /api/v1/orders/orders/{id}"},
		"":               {"GET /", "GET /orders", "POST /orders", "DELETE /orders/{id}"},
	}
	for prefix, want := range cases {
		got, version, err := discover(context.Background(), http.DefaultClient, url, prefix, 1<<20)
		if err != nil {
			t.Fatalf("prefix %q: %v", prefix, err)
		}
		if g := pairs(got); !slices.Equal(g, want) {
			t.Errorf("prefix %q: got %v, want %v", prefix, g, want)
		}
		if version != "2.0.1" {
			t.Errorf("version = %q", version)
		}
	}
}

func TestCA_17_5_DownloadFailures(t *testing.T) {
	closed := httptest.NewServer(http.NotFoundHandler())
	closed.Close()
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
		"status":   {serve(t, 404, "nope"), http.DefaultClient, 1 << 20},
		"500":      {serve(t, 500, "{}"), http.DefaultClient, 1 << 20},
		"json":     {serve(t, 200, "{not json"), http.DefaultClient, 1 << 20},
		"network":  {closed.URL, http.DefaultClient, 1 << 20},
		"timeout":  {slow.URL, &http.Client{Timeout: 50 * time.Millisecond}, 1 << 20},
		"too big":  {serve(t, 200, specBody), http.DefaultClient, 10},
		"no paths": {serve(t, 200, `{"info":{}}`), http.DefaultClient, 1 << 20},
		// "x" would become /apix with a prefix, outside its segment (H-01 of the sixth verification)
		"path without slash": {serve(t, 200, `{"paths":{"x":{"get":{}}}}`), http.DefaultClient, 1 << 20},
	}
	for name, c := range cases {
		_, _, err := discover(context.Background(), c.client, c.url, "", c.maxLen)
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

// B-15: a key without "/" fails with or without a prefix; with "/api" it would have become /apix.
func TestCA_17_5_PathWithoutSlash(t *testing.T) {
	url := serve(t, 200, `{"paths":{"x":{"get":{}}}}`)
	for _, prefix := range []string{"", "/api"} {
		_, _, err := discover(context.Background(), http.DefaultClient, url, prefix, 1<<20)
		if err == nil || err.Error() != `registration failed: invalid path "x"` {
			t.Errorf("prefix %q: err = %v", prefix, err)
		}
	}
}

func TestCA_17_1_DownloadTimeoutIs10s(t *testing.T) {
	if got := NewRegistry(nil, 1).HTTP.Timeout; got != 10*time.Second {
		t.Errorf("openapi.json timeout = %v, want 10s", got)
	}
}
