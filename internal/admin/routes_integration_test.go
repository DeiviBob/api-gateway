//go:build integration

package admin_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/deivi/api-gateway/internal/admin"
	"github.com/deivi/api-gateway/internal/catalog"
	"github.com/deivi/api-gateway/internal/platform/db/dbtest"
	"github.com/deivi/api-gateway/internal/routing"
)

const adminAuth = "Bearer admin-token-0123456789abcdef"

// brokenReload keeps the real table but fails every rebuild, like a database that dies after the commit.
type brokenReload struct{ *routing.Reloader }

func (brokenReload) Reload(context.Context) error { return errors.New("db down") }

func routesEnv(t *testing.T, broken bool) (http.Handler, *pgxpool.Pool, *routing.Reloader) {
	t.Helper()
	pool := dbtest.Start(t)
	ctx := context.Background()
	reg := catalog.NewRegistry(pool, 1<<20)
	f := false
	if _, err := reg.Register(ctx, catalog.RegisterInput{Name: "orders", UpstreamURL: "http://orders:8000", AutoDiscover: &f}, "admin", "r"); err != nil {
		t.Fatal(err)
	}
	rl := routing.NewReloader(func(ctx context.Context) (int64, []catalog.Route, error) { return catalog.LoadActive(ctx, pool) })
	if err := rl.Reload(ctx); err != nil {
		t.Fatal(err)
	}
	var tables admin.Tables = rl
	if broken {
		tables = brokenReload{rl}
	}
	h := admin.NewHandler(admin.Deps{
		Tokens: admin.Tokens{Admin: "admin-token-0123456789abcdef"}, Registry: reg, Tables: tables, DB: pool,
		MaxBodyBytes: 1 << 20, Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	return h, pool, rl
}

func do(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequestWithContext(context.Background(), method, path, strings.NewReader(body))
	r.Header.Set("Authorization", adminAuth)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestCA_18_1_6_7_CreateListDelete(t *testing.T) {
	h, _, rl := routesEnv(t, false)

	if w := do(h, "GET", "/gateway/routes", ""); w.Code != 200 || w.Body.String() != "[]\n" {
		t.Errorf("empty list: %d %q", w.Code, w.Body.String())
	}

	w := do(h, "POST", "/gateway/routes", `{"service_name":"orders","path_pattern":"/orders/{id}","allowed_methods":["get"],"auth_type":"none","timeout_ms":3000}`)
	if w.Code != http.StatusCreated {
		t.Fatalf("create: %d %q", w.Code, w.Body.String())
	}
	var created map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	id, _ := created["id"].(string)
	if id == "" || created["created_at"] == nil || created["source"] != "manual" || created["auth_type"] != "none" ||
		created["timeout_ms"] != 3000.0 || created["service_name"] != "orders" {
		t.Errorf("created = %v", created)
	}
	// CA-25.2: the next request on this instance already sees the route.
	if route, ok := rl.Current().Lookup("GET", "", "/orders/1"); !ok || route.ID != id {
		t.Errorf("table: %+v %v", route, ok)
	}

	w = do(h, "GET", "/gateway/routes", "")
	var list []map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil || w.Code != 200 || len(list) != 1 {
		t.Fatalf("list: %d %q %v", w.Code, w.Body.String(), err)
	}
	for _, field := range []string{
		"id", "service_id", "service_name", "source", "path_pattern", "upstream_url", "upstream_urls", "allowed_methods",
		"strip_prefix", "auth_type", "auth_scopes", "rate_limit_rpm", "timeout_ms", "retry_count", "filters", "weight",
		"pinned_fields", "created_at", "cb_max_failures", "cb_cooldown_seconds", "health_fail_threshold", "api_version",
	} {
		if _, ok := list[0][field]; !ok {
			t.Errorf("list item without %q: %v", field, list[0])
		}
	}

	if w := do(h, "POST", "/gateway/routes", `{"service_name":"orders","path_pattern":"/orders/{id}","allowed_methods":["GET"]}`); w.Code != 409 || w.Body.String() != "route already exists\n" {
		t.Errorf("duplicate: %d %q", w.Code, w.Body.String())
	}

	if w := do(h, "DELETE", "/gateway/routes/"+id, ""); w.Code != 200 || w.Body.String() != `{"status":"deleted"}`+"\n" {
		t.Errorf("delete: %d %q", w.Code, w.Body.String())
	}
	if _, ok := rl.Current().Lookup("GET", "", "/orders/1"); ok {
		t.Error("deleted route still in the table")
	}
}

func TestCA_18_8_NotFoundAndBadBody(t *testing.T) {
	h, _, _ := routesEnv(t, false)
	cases := []struct {
		method, path, body string
		code               int
		msg                string
	}{
		{"DELETE", "/gateway/routes/not-a-uuid", "", 404, "route not found\n"},
		{"DELETE", "/gateway/routes/7f1d4fae-7dec-11d0-a765-00a0c91e6bf6", "", 404, "route not found\n"},
		{"POST", "/gateway/routes", `{"service_name":`, 400, "invalid request body\n"},
		{"POST", "/gateway/routes", `{"service_name":"orders"}`, 400, "invalid request body\n"},
		{"POST", "/gateway/routes", `{"service_name":"orders","path_pattern":"/x","weight":101}`, 400, "invalid weight\n"},
		{"POST", "/gateway/routes", `{"service_name":"ghost","path_pattern":"/x"}`, 404, "service \"ghost\" not found\n"},
	}
	for _, c := range cases {
		if w := do(h, c.method, c.path, c.body); w.Code != c.code || w.Body.String() != c.msg {
			t.Errorf("%s %s %s: %d %q", c.method, c.path, c.body, w.Code, w.Body.String())
		}
	}
}

// CA-18.9 (S-04): the change stays saved, the response is 500 and the audit row says error.
func TestCA_18_9_RebuildFailureKeepsChangeAndAuditsError(t *testing.T) {
	h, pool, _ := routesEnv(t, true)
	w := do(h, "POST", "/gateway/routes", `{"service_name":"orders","path_pattern":"/orders"}`)
	if w.Code != 500 || w.Body.String() != "table rebuild failed\n" {
		t.Fatalf("%d %q", w.Code, w.Body.String())
	}
	var routes int
	var result string
	err := pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM routes),
		(SELECT result FROM audit_log WHERE action = 'route.create')`).Scan(&routes, &result)
	if err != nil || routes != 1 || result != "error" {
		t.Errorf("routes=%d result=%q err=%v", routes, result, err)
	}
}

func TestCA_18_4_5_Patch(t *testing.T) {
	h, _, rl := routesEnv(t, false)
	w := do(h, "POST", "/gateway/routes", `{"service_name":"orders","path_pattern":"/orders","allowed_methods":["GET"]}`)
	var created map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	id, _ := created["id"].(string)

	w = do(h, "PATCH", "/gateway/routes/"+id, `{"auth_type":"none","weight":0}`)
	var got map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || w.Code != 200 || got["auth_type"] != "none" || got["weight"] != 0.0 ||
		got["path_pattern"] != "/orders" || got["id"] != id {
		t.Fatalf("patch: %d %q %v", w.Code, w.Body.String(), err)
	}
	// CA-25.2: the table already has the change.
	if route, ok := rl.Current().Lookup("GET", "", "/orders"); !ok || route.AuthType != catalog.AuthNone || route.Weight != 0 {
		t.Errorf("table: %+v %v", route, ok)
	}

	for body, want := range map[string]string{
		`{"source":"openapi"}`: "field \"source\" is not editable\n", `{"weight":101}`: "invalid weight\n", `{`: "invalid request body\n",
	} {
		if w := do(h, "PATCH", "/gateway/routes/"+id, body); w.Code != 400 || w.Body.String() != want {
			t.Errorf("%s: %d %q", body, w.Code, w.Body.String())
		}
	}
	if w := do(h, "PATCH", "/gateway/routes/7f1d4fae-7dec-11d0-a765-00a0c91e6bf6", `{}`); w.Code != 404 || w.Body.String() != "route not found\n" {
		t.Errorf("missing: %d %q", w.Code, w.Body.String())
	}
}

func TestCA_20_1_To_20_4_ServiceEndpoints(t *testing.T) {
	h, pool, rl := routesEnv(t, false)
	if w := do(h, "POST", "/gateway/routes", `{"service_name":"orders","path_pattern":"/orders"}`); w.Code != 201 {
		t.Fatalf("create: %d %q", w.Code, w.Body.String())
	}

	if w := do(h, "POST", "/gateway/services/orders/deactivate", ""); w.Code != 200 || w.Body.String() != `{"status":"deactivated"}`+"\n" {
		t.Errorf("deactivate: %d %q", w.Code, w.Body.String())
	}
	if _, ok := rl.Current().Lookup("GET", "", "/orders"); ok {
		t.Error("deactivated service still in the table")
	}
	if w := do(h, "POST", "/gateway/register", `{"name":"orders","upstream_url":"http://orders:8000","auto_discover":false}`); w.Code != 201 {
		t.Fatalf("register: %d %q", w.Code, w.Body.String())
	}
	if _, ok := rl.Current().Lookup("GET", "", "/orders"); !ok {
		t.Error("re-registered service not back in the table (CA-20.3)")
	}

	if w := do(h, "DELETE", "/gateway/services/orders", ""); w.Code != 200 || w.Body.String() != `{"status":"deregistered"}`+"\n" {
		t.Errorf("delete: %d %q", w.Code, w.Body.String())
	}
	if _, ok := rl.Current().Lookup("GET", "", "/orders"); ok {
		t.Error("deleted service still in the table")
	}
	var routes int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM routes`).Scan(&routes); err != nil || routes != 0 {
		t.Errorf("routes = %d, %v", routes, err)
	}

	for _, c := range []struct{ method, path string }{
		{"DELETE", "/gateway/services/orders"}, {"POST", "/gateway/services/orders/deactivate"},
	} {
		if w := do(h, c.method, c.path, ""); w.Code != 404 || w.Body.String() != "service \"orders\" not found\n" {
			t.Errorf("%s %s: %d %q", c.method, c.path, w.Code, w.Body.String())
		}
	}
}

func TestCA_19_1_19_2_19_3_19_4_HotEndpoints(t *testing.T) {
	h, _, rl := routesEnv(t, false)
	w := do(h, "POST", "/gateway/routes", `{"service_name":"orders","path_pattern":"/orders"}`)
	var created map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	base := "/gateway/routes/" + created["id"].(string)
	const missing = "/gateway/routes/7f1d4fae-7dec-11d0-a765-00a0c91e6bf6"

	cases := []struct {
		method, path, body string
		code               int
		want               string
	}{
		{"PATCH", base + "/weight", `{"weight":5}`, 200, `{"status":"updated","weight":5}`},
		{"PATCH", base + "/weight", `{"weight":101}`, 400, "weight must be between 0 and 100"},
		{"PATCH", base + "/weight", `{}`, 400, "invalid request body"},
		{"PATCH", missing + "/weight", `{"weight":5}`, 404, "route not found"},
		{"PATCH", base + "/rate-limit", `{"rate_limit_rpm":60}`, 200, `{"rate_limit_rpm":60,"status":"updated"}`},
		{"PATCH", base + "/rate-limit", `{"rate_limit_rpm":-1}`, 400, "invalid rate_limit_rpm"},
		{"PATCH", missing + "/rate-limit", `{"rate_limit_rpm":1}`, 404, "route not found"},
		{
			"PUT", base + "/upstreams", `{"upstream_urls":["http://o1:8000","http://o2:8000"]}`, 200,
			`{"status":"updated","upstream_urls":["http://o1:8000","http://o2:8000"]}`,
		},
		{"PUT", base + "/upstreams", `{"upstream_urls":[]}`, 400, "upstream_urls cannot be empty"},
		{"PUT", base + "/upstreams", `{}`, 400, "upstream_urls cannot be empty"},
		{"PUT", base + "/upstreams", `{"upstream_urls":["o1:8000"]}`, 400, "invalid upstream_urls"},
		{"PUT", missing + "/upstreams", `{"upstream_urls":["http://o1:8000"]}`, 404, "route not found"},
		{"PUT", "/gateway/routes/nope/upstreams", `{"upstream_urls":["http://o1:8000"]}`, 404, "route not found"},
	}
	for _, c := range cases {
		if w := do(h, c.method, c.path, c.body); w.Code != c.code || strings.TrimSpace(w.Body.String()) != c.want {
			t.Errorf("%s %s %s: %d %q", c.method, c.path, c.body, w.Code, w.Body.String())
		}
	}
	// CA-19.5 on this instance: the table was rebuilt before answering.
	route, ok := rl.Current().Lookup("GET", "", "/orders")
	if !ok || route.Weight != 5 || route.RateLimitRPM != 60 || route.UpstreamURL != "http://o1:8000" || len(route.UpstreamURLs) != 2 {
		t.Errorf("table: %+v %v", route, ok)
	}
}

func TestCA_18_2_UnsupportedAndOutOfRangeFields(t *testing.T) {
	// T-79: each case used to answer 500 (Postgres) or silently drop the field.
	h, _, _ := routesEnv(t, false)
	w := do(h, "POST", "/gateway/routes", `{"service_name":"orders","path_pattern":"/orders"}`)
	if w.Code != http.StatusCreated {
		t.Fatalf("setup: %d %s", w.Code, w.Body)
	}
	var created struct{ ID string }
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ method, path, body, want string }{
		{"POST", "/gateway/routes", `{"service_name":"orders","path_pattern":"/x","host":"a.example.com"}`, `field "host" is not supported yet`},
		{"PATCH", "/gateway/routes/" + created.ID, `{"canary_match":{"type":"header"}}`, `field "canary_match" is not supported yet`},
		{"POST", "/gateway/routes", `{"service_name":"orders","path_pattern":"/x","weight":"high"}`, "invalid weight"},
		{"PATCH", "/gateway/routes/" + created.ID, `{"timeout_ms":99999999999}`, "invalid timeout_ms"},
		{"POST", "/gateway/routes", `{"service_name":"orders","path_pattern":"/x\u0000"}`, "invalid path_pattern"},
		{"POST", "/gateway/register", `{"name":"orders","upstream_url":"http://orders:8000","cb_max_failures":3000000000}`, "invalid cb_max_failures"},
		{"POST", "/gateway/register", `{"name":"a\u0000","upstream_url":"http://a:1"}`, "invalid name"},
		{"POST", "/gateway/register", `{"name":"a","upstream_url":"http://a:1","health_fail_threshold":"3"}`, "invalid health_fail_threshold"},
	} {
		w := do(h, c.method, c.path, c.body)
		if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), c.want) {
			t.Errorf("%s %s %s: %d %q, want 400 %q", c.method, c.path, c.body, w.Code, w.Body.String(), c.want)
		}
	}
}
