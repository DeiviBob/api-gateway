//go:build integration

package catalog_test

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

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/deivi/api-gateway/internal/catalog"
	"github.com/deivi/api-gateway/internal/platform/db/dbtest"
)

func ptr[T any](v T) *T { return &v }

func register(t *testing.T, pool *pgxpool.Pool, in catalog.RegisterInput) catalog.RegisterResult {
	t.Helper()
	return registerBy(t, pool, "register", in)
}

// registerBy registers as actor: admin for what the register token may not do (RN-28).
func registerBy(t *testing.T, pool *pgxpool.Pool, actor string, in catalog.RegisterInput) catalog.RegisterResult {
	t.Helper()
	if in.AutoDiscover == nil { // these tests have no upstream serving an OpenAPI
		in.AutoDiscover = ptr(false)
	}
	res, err := catalog.NewRegistry(pool, 1<<20).Register(context.Background(), in, actor, "req-1")
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestCA_16_1_And_16_3_RegisterStoresDefaults(t *testing.T) {
	pool := dbtest.Start(t)
	res := register(t, pool, catalog.RegisterInput{Name: "echo", UpstreamURL: "http://echo:8000"})
	if res.Routes != 0 {
		t.Errorf("routes = %d", res.Routes)
	}
	var health, apiVersion string
	var cbMax, cbCool, hft, weight int
	err := pool.QueryRow(context.Background(), `SELECT health_path, api_version, cb_max_failures,
		cb_cooldown_seconds, health_fail_threshold, initial_weight FROM services WHERE name = 'echo'`).
		Scan(&health, &apiVersion, &cbMax, &cbCool, &hft, &weight)
	if err != nil {
		t.Fatal(err)
	}
	if health != "/health" || apiVersion != "v1" || cbMax != 5 || cbCool != 30 || hft != 3 || weight != 100 {
		t.Errorf("defaults: %s %s %d %d %d %d", health, apiVersion, cbMax, cbCool, hft, weight)
	}

	register(t, pool, catalog.RegisterInput{
		Name: "full", UpstreamURL: "http://full:1", PublicPrefix: ptr("/full/"), HealthPath: ptr("/up"),
		APIVersion: ptr("v2"), CBMaxFailures: ptr(9), CBCooldownSeconds: ptr(7), HealthFailThreshold: ptr(1),
		InitialWeight: ptr(50), Version: ptr("1.2.3"),
	})
	var prefix, version string
	err = pool.QueryRow(context.Background(), `SELECT public_prefix, health_path, api_version, cb_max_failures,
		cb_cooldown_seconds, health_fail_threshold, initial_weight, version FROM services WHERE name = 'full'`).
		Scan(&prefix, &health, &apiVersion, &cbMax, &cbCool, &hft, &weight, &version)
	if err != nil {
		t.Fatal(err)
	}
	if prefix != "/full" || health != "/up" || apiVersion != "v2" || cbMax != 9 || cbCool != 7 || hft != 1 || weight != 50 || version != "1.2.3" {
		t.Errorf("stored: %s %s %s %d %d %d %d %s", prefix, health, apiVersion, cbMax, cbCool, hft, weight, version)
	}
}

func TestCA_16_1_RoutesCountsServiceRoutes(t *testing.T) {
	pool := dbtest.Start(t)
	in := catalog.RegisterInput{Name: "echo", UpstreamURL: "http://echo:8000", AutoDiscover: ptr(false)}
	register(t, pool, in)
	for _, p := range []string{"/a", "/b"} {
		_, err := pool.Exec(context.Background(), `INSERT INTO routes (service_id, source, path_pattern, upstream_url, upstream_urls)
			SELECT id, 'manual', $1, upstream_url, ARRAY[upstream_url] FROM services WHERE name = 'echo'`, p)
		if err != nil {
			t.Fatal(err)
		}
	}
	// CA-16.6: with auto_discover false the routes stay as they are.
	if res := register(t, pool, in); res.Routes != 2 {
		t.Errorf("routes = %d, want 2", res.Routes)
	}
}

func TestCA_16_5_ReRegisterUpdatesSentFieldsAndReactivates(t *testing.T) {
	pool := dbtest.Start(t)
	ctx := context.Background()
	register(t, pool, catalog.RegisterInput{Name: "echo", UpstreamURL: "http://old:1", HealthPath: ptr("/up")})
	for _, by := range []string{"manual", "health"} {
		_, err := pool.Exec(ctx, `UPDATE services SET is_active = false, deactivated_by = $1,
			registered_at = now() - interval '1 hour' WHERE name = 'echo'`, by)
		if err != nil {
			t.Fatal(err)
		}
		registerBy(t, pool, "admin", catalog.RegisterInput{Name: "echo", UpstreamURL: "http://new:1"}) // C-06: a new URL and a manual reactivation
		var url, health string
		var active bool
		var deact *string
		var at time.Time
		err = pool.QueryRow(ctx, `SELECT upstream_url, health_path, is_active, deactivated_by, registered_at
			FROM services WHERE name = 'echo'`).Scan(&url, &health, &active, &deact, &at)
		if err != nil {
			t.Fatal(err)
		}
		if url != "http://new:1" || health != "/up" || !active || deact != nil || time.Since(at) > time.Minute {
			t.Errorf("%s: url=%s health=%s active=%v deact=%v at=%v", by, url, health, active, deact, at)
		}
	}
}

func TestCA_16_8_And_23_1_VersionNotifyAndAuditInSameTx(t *testing.T) {
	pool := dbtest.Start(t)
	ctx := context.Background()
	conn, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx, "LISTEN gateway_config"); err != nil {
		t.Fatal(err)
	}

	register(t, pool, catalog.RegisterInput{Name: "echo", UpstreamURL: "http://echo:1"})
	registerBy(t, pool, "admin", catalog.RegisterInput{Name: "echo", UpstreamURL: "http://echo:2"})

	var version int64
	if err := pool.QueryRow(ctx, "SELECT version FROM config_state").Scan(&version); err != nil || version != 2 {
		t.Fatalf("version = %d, %v", version, err)
	}
	waitCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	for want := range []string{"1", "2"} {
		n, err := conn.Conn().WaitForNotification(waitCtx)
		if err != nil || n.Payload != []string{"1", "2"}[want] {
			t.Fatalf("notification %d = %+v, %v", want, n, err)
		}
	}

	rows, err := pool.Query(ctx, `SELECT actor, action, target, before IS NULL, after->>'upstream_url', result, request_id
		FROM audit_log ORDER BY at, id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	type row struct {
		actor, action, target, after, result, reqID string
		noBefore                                    bool
	}
	var got []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.actor, &r.action, &r.target, &r.noBefore, &r.after, &r.result, &r.reqID); err != nil {
			t.Fatal(err)
		}
		got = append(got, r)
	}
	want := []row{
		{"register", "service.register", "echo", "http://echo:1", "ok", "req-1", true},
		{"admin", "service.register", "echo", "http://echo:2", "ok", "req-1", false},
	}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("audit = %+v", got)
	}
}

const spec = `{"info":{"version":"9.9"},"paths":{"/":{"get":{}},"/orders":{"get":{},"post":{}}}}`

func openapiServer(t *testing.T, body string) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(body)) }))
	t.Cleanup(srv.Close)
	return srv.URL
}

func TestCA_17_1_RegisterCreatesRoutesWithDefaults(t *testing.T) {
	pool := dbtest.Start(t)
	ctx := context.Background()
	url := openapiServer(t, spec)
	res, err := catalog.NewRegistry(pool, 1<<20).Register(ctx,
		catalog.RegisterInput{Name: "orders", UpstreamURL: url, PublicPrefix: ptr("/api/v1/orders"), InitialWeight: ptr(40)}, "register", "r")
	if err != nil || res.Routes != 3 {
		t.Fatalf("res = %+v, %v", res, err)
	}
	rows, err := pool.Query(ctx, `SELECT path_pattern, allowed_methods[1], source, strip_prefix, weight, upstream_urls[1] = $1, auth_type, retry_count
		FROM routes ORDER BY path_pattern, allowed_methods`, url)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var pattern, method, source, auth string
		var strip, sameURL bool
		var weight, retry int
		if err := rows.Scan(&pattern, &method, &source, &strip, &weight, &sameURL, &auth, &retry); err != nil {
			t.Fatal(err)
		}
		if source != "openapi" || !strip || weight != 40 || !sameURL || auth != "jwt" || retry != 2 {
			t.Errorf("%s %s: %s %v %d %v %s %d", method, pattern, source, strip, weight, sameURL, auth, retry)
		}
		got = append(got, method+" "+pattern)
	}
	want := []string{"GET /api/v1/orders", "GET /api/v1/orders/orders", "POST /api/v1/orders/orders"}
	if len(got) != 3 || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
		t.Errorf("routes = %v", got)
	}
}

func TestCA_16_7_BodyVersionWinsOverSpec(t *testing.T) {
	pool := dbtest.Start(t)
	url := openapiServer(t, spec)
	r := catalog.NewRegistry(pool, 1<<20)
	for name, body := range map[string]*string{"from-spec": nil, "from-body": ptr("1.0")} {
		if _, err := r.Register(context.Background(), catalog.RegisterInput{Name: name, UpstreamURL: url, Version: body, PublicPrefix: ptr("/" + name)}, "register", "r"); err != nil {
			t.Fatal(err)
		}
	}
	for name, want := range map[string]string{"from-spec": "9.9", "from-body": "1.0"} {
		var v string
		if err := pool.QueryRow(context.Background(), `SELECT version FROM services WHERE name = $1`, name).Scan(&v); err != nil || v != want {
			t.Errorf("%s: version = %q, %v", name, v, err)
		}
	}
}

func TestCA_17_5_FailedDiscoveryChangesNothing(t *testing.T) {
	pool := dbtest.Start(t)
	ctx := context.Background()
	url := openapiServer(t, "{not json")
	_, err := catalog.NewRegistry(pool, 1<<20).Register(ctx, catalog.RegisterInput{Name: "bad", UpstreamURL: url}, "register", "r")
	if !errors.Is(err, catalog.ErrDiscovery) {
		t.Fatalf("err = %v", err)
	}
	var services, audits int
	var version int64
	err = pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM services), (SELECT count(*) FROM audit_log), (SELECT version FROM config_state)`).
		Scan(&services, &audits, &version)
	if err != nil || services != 0 || audits != 0 || version != 0 {
		t.Errorf("services=%d audits=%d version=%d, %v", services, audits, version, err)
	}
}

// B-21: an upstream_url with a query is a 400 that leaves no row with the secret (RNF-07).
func TestRNF_07_UpstreamQueryChangesNothing(t *testing.T) {
	pool := dbtest.Start(t)
	ctx := context.Background()
	in := catalog.RegisterInput{Name: "q", UpstreamURL: "http://svc:1/?api_key=secret", AutoDiscover: ptr(false)}
	if _, err := catalog.NewRegistry(pool, 1<<20).Register(ctx, in, "register", "r"); !errors.Is(err, catalog.ErrInvalid) {
		t.Fatalf("err = %v", err)
	}
	var services, audits int
	err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM services), (SELECT count(*) FROM audit_log)`).Scan(&services, &audits)
	if err != nil || services != 0 || audits != 0 {
		t.Errorf("services=%d audits=%d, %v", services, audits, err)
	}
}

// B-20: a re-register without public_prefix keeps the stored one (CA-16.5) and discovers under it.
func TestCA_16_5_ReRegisterWithoutPrefixDiscoversUnderStoredPrefix(t *testing.T) {
	pool := dbtest.Start(t)
	ctx := context.Background()
	url := openapiServer(t, spec)
	reg := catalog.NewRegistry(pool, 1<<20)
	if _, err := reg.Register(ctx, catalog.RegisterInput{Name: "orders", UpstreamURL: url, PublicPrefix: ptr("/api/v1/orders")}, "register", "r"); err != nil {
		t.Fatal(err)
	}
	res, err := reg.Register(ctx, catalog.RegisterInput{Name: "orders", UpstreamURL: url}, "register", "r")
	if err != nil || res.Routes != 3 {
		t.Fatalf("re-register = %+v, %v", res, err)
	}
	rows, err := pool.Query(ctx, `SELECT allowed_methods[1] || ' ' || path_pattern FROM routes ORDER BY path_pattern, allowed_methods`)
	if err != nil {
		t.Fatal(err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if want := []string{"GET /api/v1/orders", "GET /api/v1/orders/orders", "POST /api/v1/orders/orders"}; err != nil || !slices.Equal(got, want) {
		t.Errorf("routes = %v, %v; want %v", got, err, want)
	}
}

func TestCA_17_2_OrdersExampleCreatesExactlyThreeRoutes(t *testing.T) {
	pool := dbtest.Start(t)
	ctx := context.Background()
	body, err := os.ReadFile("testdata/orders_openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	res, err := catalog.NewRegistry(pool, 1<<20).Register(ctx,
		catalog.RegisterInput{Name: "orders", UpstreamURL: openapiServer(t, string(body)), PublicPrefix: ptr("/api/v1/orders")}, "register", "r")
	if err != nil || res.Routes != 3 {
		t.Fatalf("res = %+v, %v", res, err)
	}
	_, routes, err := catalog.LoadActive(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]catalog.Route{}
	for _, r := range routes {
		got[strings.Join(r.AllowedMethods, ",")+" "+r.PathPattern] = r
	}
	orders, reports, health := got["GET /api/v1/orders/orders"], got["GET /api/v1/orders/reports"], got["GET /api/v1/orders/health"]
	if len(got) != 3 || orders.ID == "" || reports.ID == "" || health.ID == "" {
		t.Fatalf("routes = %v", got)
	}
	if orders.AuthType != catalog.AuthJWT || !slices.Equal(orders.AuthScopes, []string{"read:orders"}) || orders.RateLimitRPM != 60 ||
		orders.TimeoutMS != 3000 || string(orders.Filters) != `[{"name": "InjectUserHeaders"}]` || orders.RetryCount != 2 {
		t.Errorf("orders = %+v", orders)
	}
	if reports.AuthType != catalog.AuthAPIKey || !slices.Equal(reports.AuthScopes, []string{"read:reports"}) || reports.TimeoutMS != 5000 {
		t.Errorf("reports = %+v", reports)
	}
	if health.AuthType != catalog.AuthNone || len(health.AuthScopes) != 0 || string(health.Filters) != "[]" {
		t.Errorf("health = %+v", health)
	}
}

func TestCA_17_6_InvalidExtensionChangesNothing(t *testing.T) {
	pool := dbtest.Start(t)
	ctx := context.Background()
	register(t, pool, catalog.RegisterInput{Name: "orders", UpstreamURL: "http://orders:8000", AutoDiscover: ptr(false)})
	var before int64
	if err := pool.QueryRow(ctx, `SELECT (SELECT version FROM config_state) + (SELECT count(*) FROM audit_log)`).Scan(&before); err != nil {
		t.Fatal(err)
	}
	url := openapiServer(t, `{"paths":{"/a":{"get":{}},"/b":{"post":{"x-gateway-timeout":-5}}}}`)
	// admin: with the register token the new upstream_url is refused before the download (RN-28).
	_, err := catalog.NewRegistry(pool, 1<<20).Register(ctx, catalog.RegisterInput{Name: "orders", UpstreamURL: url}, "admin", "r")
	if !errors.Is(err, catalog.ErrDiscovery) || err.Error() != "registration failed: invalid x-gateway-timeout in POST /b" {
		t.Fatalf("err = %v", err)
	}
	var after, routes int64
	var upstream string
	if err := pool.QueryRow(ctx, `SELECT (SELECT version FROM config_state) + (SELECT count(*) FROM audit_log), (SELECT count(*) FROM routes),
		(SELECT upstream_url FROM services)`).Scan(&after, &routes, &upstream); err != nil || after != before || routes != 0 || upstream != "http://orders:8000" {
		t.Errorf("changed: %d → %d, routes %d, upstream %s, %v", before, after, routes, upstream, err)
	}
}

func TestCA_16_4_RootPrefixMeansNoPrefix(t *testing.T) {
	// T-76 (H-28): "/" loses its trailing slash and used to be stored as "", a second way to say "no prefix".
	pool := dbtest.Start(t)
	ctx := context.Background()
	r := catalog.NewRegistry(pool, 1<<20)
	prefix := func(name string) *string {
		t.Helper()
		var p *string
		if err := pool.QueryRow(ctx, `SELECT public_prefix FROM services WHERE name = $1`, name).Scan(&p); err != nil {
			t.Fatal(err)
		}
		return p
	}
	reg := func(name, p string) {
		t.Helper()
		in := catalog.RegisterInput{Name: name, UpstreamURL: "http://" + name + ":1", PublicPrefix: ptr(p), AutoDiscover: ptr(false)}
		if _, err := r.Register(ctx, in, "admin", "r"); err != nil {
			t.Fatal(err)
		}
	}
	reg("root", "/")
	if p := prefix("root"); p != nil {
		t.Errorf("new service with \"/\": public_prefix = %q, want NULL", *p)
	}
	reg("moved", "/x")
	reg("moved", "/")
	if p := prefix("moved"); p != nil {
		t.Errorf("re-register with \"/\": public_prefix = %q, want NULL", *p)
	}
	var empty int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM services WHERE public_prefix = ''`).Scan(&empty); err != nil || empty != 0 {
		t.Errorf("rows with an empty public_prefix: %d, %v", empty, err)
	}
}

func TestCA_17_5_TooManyOperationsChangesNothing(t *testing.T) {
	pool := dbtest.Start(t)
	paths := make([]string, 1001)
	for i := range paths {
		paths[i] = fmt.Sprintf(`"/p%d":{"get":{}}`, i)
	}
	url := openapiServer(t, `{"paths":{`+strings.Join(paths, ",")+`}}`)
	r := catalog.NewRegistry(pool, 1<<30)
	before := counts(t, pool)
	_, err := r.Register(context.Background(), catalog.RegisterInput{Name: "big", UpstreamURL: url}, "admin", "r")
	if !errors.Is(err, catalog.ErrDiscovery) || err.Error() != "registration failed: too many operations" {
		t.Fatalf("err = %v", err)
	}
	if after := counts(t, pool); after != before {
		t.Errorf("changed: %v → %v", before, after)
	}
}

func TestCA_17_1_ManyOperationsInOneRegister(t *testing.T) {
	// T-78: the discovered routes go in one batch; all of them, with their fields, must land.
	pool := dbtest.Start(t)
	paths := make([]string, 300)
	for i := range paths {
		paths[i] = fmt.Sprintf(`"/p%d/{id}":{"get":{"x-gateway-auth":"none","x-gateway-scopes":["s%d"]},"post":{}}`, i, i)
	}
	url := openapiServer(t, `{"paths":{`+strings.Join(paths, ",")+`}}`)
	res, err := catalog.NewRegistry(pool, 1<<30).Register(context.Background(), catalog.RegisterInput{Name: "big", UpstreamURL: url}, "admin", "r")
	if err != nil || res.Routes != 600 {
		t.Fatalf("res = %+v, %v", res, err)
	}
	var n int
	err = pool.QueryRow(context.Background(), `SELECT count(*) FROM routes
		WHERE path_pattern = '/p7/{id}' AND allowed_methods = '{GET}' AND auth_type = 'none' AND auth_scopes = '{s7}'`).Scan(&n)
	if err != nil || n != 1 {
		t.Errorf("route /p7/{id} GET: %d, %v", n, err)
	}
}

func TestCA_18_6_ReRegisterRecreatesDeletedRouteUnderStoredPrefix(t *testing.T) {
	// T-75 (B-20): without public_prefix, a re-register recreates a deleted discovered route and adds a new
	// operation, both under the stored prefix; another service in the catalog changes nothing (no 409).
	pool := dbtest.Start(t)
	ctx := context.Background()
	spec := newSpecServer(t, `{"paths":{"/a":{"get":{}},"/b":{"get":{}}}}`)
	r := catalog.NewRegistry(pool, 1<<20)
	if _, err := r.Register(ctx, catalog.RegisterInput{Name: "orders", UpstreamURL: spec.URL, PublicPrefix: ptr("/api")}, "register", "r"); err != nil {
		t.Fatal(err)
	}
	register(t, pool, catalog.RegisterInput{Name: "users", UpstreamURL: "http://users:1", PublicPrefix: ptr("/users")})
	if _, _, err := r.CreateRoute(ctx, newRoute("users", "/users"), "admin", "r"); err != nil {
		t.Fatal(err)
	}
	var deleted string
	if err := pool.QueryRow(ctx, `SELECT id FROM routes WHERE path_pattern = '/api/b'`).Scan(&deleted); err != nil {
		t.Fatal(err)
	}
	if _, err := r.DeleteRoute(ctx, deleted, "admin", "r"); err != nil {
		t.Fatal(err)
	}
	spec.set(`{"paths":{"/a":{"get":{}},"/b":{"get":{}},"/c":{"post":{}}}}`)
	if _, err := r.Register(ctx, catalog.RegisterInput{Name: "orders", UpstreamURL: spec.URL}, "register", "r"); err != nil {
		t.Fatalf("re-register with another service present: %v", err)
	}
	if got, want := routeKeys(t, pool, "orders"), []string{"GET /api/a", "GET /api/b", "POST /api/c"}; !slices.Equal(got, want) {
		t.Errorf("routes = %v, want %v", got, want)
	}
}

func TestCA_17_1_DiscoveryWithoutPrefix(t *testing.T) {
	pool := dbtest.Start(t)
	spec := newSpecServer(t, `{"paths":{"/":{"get":{}},"/items/{id}":{"get":{},"delete":{}}}}`)
	if _, err := catalog.NewRegistry(pool, 1<<20).Register(context.Background(), catalog.RegisterInput{Name: "root", UpstreamURL: spec.URL}, "register", "r"); err != nil {
		t.Fatal(err)
	}
	if got, want := routeKeys(t, pool, "root"), []string{"GET /", "DELETE /items/{id}", "GET /items/{id}"}; !slices.Equal(got, want) {
		t.Errorf("routes = %v, want %v", got, want)
	}
}

func routeKeys(t *testing.T, pool *pgxpool.Pool, service string) []string {
	t.Helper()
	rows, err := pool.Query(context.Background(), `SELECT array_to_string(r.allowed_methods, ',') || ' ' || r.path_pattern
		FROM routes r JOIN services s ON s.id = r.service_id WHERE s.name = $1 ORDER BY r.path_pattern, 1`, service)
	if err != nil {
		t.Fatal(err)
	}
	keys, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	return keys
}
