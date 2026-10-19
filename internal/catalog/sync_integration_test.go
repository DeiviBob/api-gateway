//go:build integration

package catalog_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/deivi/api-gateway/internal/catalog"
	"github.com/deivi/api-gateway/internal/platform/db/dbtest"
)

// specServer serves whatever spec the test sets last, so one service can re-register with a new one.
type specServer struct {
	mu   sync.Mutex
	body string
	URL  string
}

func newSpecServer(t *testing.T, body string) *specServer {
	t.Helper()
	s := &specServer{body: body}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		_, _ = w.Write([]byte(s.body))
	}))
	t.Cleanup(srv.Close)
	s.URL = srv.URL
	return s
}

func (s *specServer) set(body string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.body = body
}

type syncedRoute struct {
	ID, Key, Source, Auth string
	Weight, RPM, Timeout  int
	Upstreams, Pinned     []string
}

// routesByKey returns the routes of the database keyed by "METHODS path_pattern".
func routesByKey(t *testing.T, pool *pgxpool.Pool) map[string]syncedRoute {
	t.Helper()
	rows, err := pool.Query(context.Background(), `SELECT id, array_to_string(allowed_methods, ',') || ' ' || path_pattern, source,
		auth_type, weight, rate_limit_rpm, timeout_ms, upstream_urls, pinned_fields FROM routes`)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]syncedRoute{}
	for _, r := range must(pgx.CollectRows(rows, pgx.RowToStructByPos[syncedRoute]))(t) {
		got[r.Key] = r
	}
	return got
}

func must[T any](v T, err error) func(*testing.T) T {
	return func(t *testing.T) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

func syncRegister(t *testing.T, r *catalog.Registry, in catalog.RegisterInput) catalog.RegisterResult {
	t.Helper()
	res, err := r.Register(context.Background(), in, "register", "req-s")
	if err != nil {
		t.Fatal(err)
	}
	return res
}

const specV1 = `{"paths":{
  "/orders": {"get": {"x-gateway-timeout": 3000}, "post": {}},
  "/old":    {"get": {}}
}}`

const specV2 = `{"paths":{
  "/orders": {"get": {"x-gateway-timeout": 1000, "x-gateway-auth": "none", "x-gateway-rate-limit": 9}, "post": {"x-gateway-auth": "apikey"}},
  "/new":    {"get": {}}
}}`

func TestCA_17_7_And_17_8_ReRegisterSyncsDiscoveredRoutes(t *testing.T) {
	pool := dbtest.Start(t)
	ctx := context.Background()
	spec := newSpecServer(t, specV1)
	r := catalog.NewRegistry(pool, 1<<20)
	in := catalog.RegisterInput{Name: "orders", UpstreamURL: spec.URL, PublicPrefix: ptr("/api"), InitialWeight: ptr(30)}
	syncRegister(t, r, in)
	v1 := routesByKey(t, pool)
	get, post := v1["GET /api/orders"], v1["POST /api/orders"]
	if len(v1) != 3 || get.Weight != 30 || get.Timeout != 3000 {
		t.Fatalf("v1 = %+v", v1)
	}
	// The API changes weight, rate limit and upstreams of GET, and only the weight of POST.
	if _, err := r.SetWeight(ctx, get.ID, 5, "admin", "r"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.SetRateLimit(ctx, get.ID, 77, "admin", "r"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.ReplaceUpstreams(ctx, get.ID, []string{"http://o1:1", "http://o2:1"}, "admin", "r"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.SetWeight(ctx, post.ID, 6, "admin", "r"); err != nil {
		t.Fatal(err)
	}

	spec.set(specV2)
	in.InitialWeight = ptr(80)
	if res := syncRegister(t, r, in); res.Routes != 3 {
		t.Errorf("routes = %d", res.Routes)
	}
	v2 := routesByKey(t, pool)
	if len(v2) != 3 {
		t.Fatalf("v2 = %+v", v2)
	}
	// Existing: same id, spec fields updated, pinned ones kept (CA-17.7), weight kept (CA-17.8).
	g := v2["GET /api/orders"]
	if g.ID != get.ID || g.Timeout != 1000 || g.Auth != "none" || g.Weight != 5 || g.RPM != 77 ||
		!slices.Equal(g.Upstreams, []string{"http://o1:1", "http://o2:1"}) {
		t.Errorf("GET = %+v", g)
	}
	p := v2["POST /api/orders"]
	if p.ID != post.ID || p.Auth != "apikey" || p.Weight != 6 || p.RPM != 0 || !slices.Equal(p.Upstreams, []string{spec.URL}) {
		t.Errorf("POST = %+v", p)
	}
	// New: created with the service's initial_weight (CA-17.8). Gone from the spec: deleted.
	if n, ok := v2["GET /api/new"]; !ok || n.Weight != 80 || n.Source != "openapi" {
		t.Errorf("new = %+v, %v", n, ok)
	}
	if _, ok := v2["GET /api/old"]; ok {
		t.Error("/old is no longer in the spec and was kept")
	}
}

func TestCA_17_7_NewUpstreamURLReachesUnpinnedRoutes(t *testing.T) {
	pool := dbtest.Start(t)
	spec := newSpecServer(t, specV1)
	r := catalog.NewRegistry(pool, 1<<20)
	syncRegister(t, r, catalog.RegisterInput{Name: "orders", UpstreamURL: spec.URL})
	// Same spec, another address of the same service: localhost instead of 127.0.0.1.
	moved := strings.Replace(spec.URL, "127.0.0.1", "localhost", 1)
	if _, err := r.Register(context.Background(), catalog.RegisterInput{Name: "orders", UpstreamURL: moved}, "admin", "req-s"); err != nil { // C-06
		t.Fatal(err)
	}
	for key, route := range routesByKey(t, pool) {
		if !slices.Equal(route.Upstreams, []string{moved}) {
			t.Errorf("%s upstreams = %v", key, route.Upstreams)
		}
	}
	_, loaded, err := catalog.LoadActive(context.Background(), pool)
	if err != nil || len(loaded) == 0 || loaded[0].UpstreamURL != moved {
		t.Errorf("loaded = %+v, %v", loaded, err)
	}
}

func TestCA_17_9_ManualRoutesAreNeverTouched(t *testing.T) {
	pool := dbtest.Start(t)
	ctx := context.Background()
	spec := newSpecServer(t, `{"paths":{"/orders":{"get":{}}}}`)
	r := catalog.NewRegistry(pool, 1<<20)
	register(t, pool, catalog.RegisterInput{Name: "orders", UpstreamURL: spec.URL, PublicPrefix: ptr("/api")})
	manual := newRoute("orders", "/api/orders", "GET")
	manual.TimeoutMS = 1234
	clash, _, err := r.CreateRoute(ctx, manual, "admin", "r")
	if err != nil {
		t.Fatal(err)
	}
	other, _, err := r.CreateRoute(ctx, newRoute("orders", "/api/extra"), "admin", "r")
	if err != nil {
		t.Fatal(err)
	}

	res := syncRegister(t, r, catalog.RegisterInput{Name: "orders", UpstreamURL: spec.URL})
	got := routesByKey(t, pool)
	if c := got["GET /api/orders"]; len(got) != 2 || c.ID != clash.ID || c.Source != "manual" || c.Timeout != 1234 || got[" /api/extra"].ID != other.ID {
		t.Errorf("routes = %+v", got)
	}
	if want := []string{`operation GET /orders clashes with manual route GET /api/orders; not created`}; !slices.Equal(res.Warnings, want) {
		t.Errorf("warnings = %q", res.Warnings)
	}
	// A spec without operations deletes no manual route either.
	spec.set(`{"paths":{}}`)
	if res := syncRegister(t, r, catalog.RegisterInput{Name: "orders", UpstreamURL: spec.URL}); res.Routes != 2 || len(res.Warnings) != 0 {
		t.Errorf("res = %+v", res)
	}
}

func TestCA_17_10_PrefixChangeRecreatesDiscoveredRoutes(t *testing.T) {
	pool := dbtest.Start(t)
	ctx := context.Background()
	spec := newSpecServer(t, `{"paths":{"/orders":{"get":{}}}}`)
	r := catalog.NewRegistry(pool, 1<<20)
	syncRegister(t, r, catalog.RegisterInput{Name: "orders", UpstreamURL: spec.URL, PublicPrefix: ptr("/v1")})
	old := routesByKey(t, pool)["GET /v1/orders"]
	if _, err := r.SetWeight(ctx, old.ID, 3, "admin", "r"); err != nil {
		t.Fatal(err)
	}
	// Moving a service to another prefix needs admin since C-07 (CA-16.13).
	if _, err := r.Register(ctx, catalog.RegisterInput{Name: "orders", UpstreamURL: spec.URL, PublicPrefix: ptr("/v2")}, "admin", "r"); err != nil {
		t.Fatal(err)
	}
	got := routesByKey(t, pool)
	n, ok := got["GET /v2/orders"]
	if len(got) != 1 || !ok || n.ID == old.ID || n.Weight != 100 || len(n.Pinned) != 0 {
		t.Errorf("routes = %+v", got)
	}
}

func TestCA_17_11_FailureMidSyncChangesNothing(t *testing.T) {
	pool := dbtest.Start(t)
	ctx := context.Background()
	spec := newSpecServer(t, specV1)
	r := catalog.NewRegistry(pool, 1<<20)
	syncRegister(t, r, catalog.RegisterInput{Name: "orders", UpstreamURL: spec.URL})
	// The update of /orders runs before the insert of /zz-boom fails.
	if _, err := pool.Exec(ctx, `
		CREATE FUNCTION boom() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'boom'; END $$;
		CREATE TRIGGER boom BEFORE INSERT ON routes FOR EACH ROW WHEN (NEW.path_pattern = '/zz-boom') EXECUTE FUNCTION boom();`); err != nil {
		t.Fatal(err)
	}
	before := routesByKey(t, pool)
	snapshot := func() [2]int64 {
		var s [2]int64
		if err := pool.QueryRow(ctx, `SELECT (SELECT version FROM config_state), (SELECT count(*) FROM audit_log)`).Scan(&s[0], &s[1]); err != nil {
			t.Fatal(err)
		}
		return s
	}
	state := snapshot()

	spec.set(`{"paths":{"/orders":{"get":{"x-gateway-timeout":1}},"/zz-boom":{"get":{}}}}`)
	if _, err := r.Register(ctx, catalog.RegisterInput{Name: "orders", UpstreamURL: spec.URL}, "register", "r"); err == nil ||
		!strings.Contains(err.Error(), "boom") {
		t.Fatalf("err = %v", err)
	}
	after := routesByKey(t, pool)
	if len(after) != len(before) || snapshot() != state {
		t.Errorf("changed: %+v → %+v", before, after)
	}
	for k, b := range before {
		a := after[k]
		if a.ID != b.ID || a.Timeout != b.Timeout || !slices.Equal(a.Upstreams, b.Upstreams) {
			t.Errorf("%s: %+v → %+v", k, b, a)
		}
	}
}
