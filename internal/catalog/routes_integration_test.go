//go:build integration

package catalog_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/deivi/api-gateway/internal/catalog"
	"github.com/deivi/api-gateway/internal/platform/db/dbtest"
)

func newRoute(service, pattern string, methods ...string) catalog.RouteInput {
	in := catalog.NewRouteInput()
	in.ServiceName, in.PathPattern, in.AllowedMethods = service, pattern, methods
	return in
}

// counts is a snapshot of what a write changes: routes, audit rows and the config version.
func counts(t *testing.T, pool *pgxpool.Pool) [3]int64 {
	t.Helper()
	var c [3]int64
	err := pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM routes), (SELECT count(*) FROM audit_log),
		(SELECT version FROM config_state)`).Scan(&c[0], &c[1], &c[2])
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestCA_18_1_CreateManualRouteWithDefaults(t *testing.T) {
	pool := dbtest.Start(t)
	ctx := context.Background()
	register(t, pool, catalog.RegisterInput{Name: "orders", UpstreamURL: "http://orders:8000", PublicPrefix: ptr("/api")})
	r := catalog.NewRegistry(pool, 1<<20)

	in := newRoute("orders", "/api/orders/{id}", "get")
	in.AuthScopes, in.Filters = []string{"read:orders"}, []catalog.Filter{{Name: "InjectUserHeaders"}}
	got, auditID, err := r.CreateRoute(ctx, in, "admin", "req-7")
	if err != nil {
		t.Fatal(err)
	}
	if got.ID == "" || got.CreatedAt.IsZero() || got.CreatedAt.Location().String() != "UTC" || got.Source != catalog.SourceManual ||
		got.ServiceName != "orders" || got.UpstreamURL != "http://orders:8000" || !slices.Equal(got.UpstreamURLs, []string{"http://orders:8000"}) ||
		!slices.Equal(got.AllowedMethods, []string{"GET"}) || !got.StripPrefix || got.AuthType != catalog.AuthJWT ||
		!slices.Equal(got.AuthScopes, []string{"read:orders"}) || got.TimeoutMS != 5000 || got.RetryCount != 2 || got.Weight != 100 ||
		string(got.Filters) != `[{"name": "InjectUserHeaders"}]` || got.CBMaxFailures != 5 || got.APIVersion != "v1" {
		t.Errorf("route = %+v", got)
	}

	var actor, action, target, result, reqID string
	var after json.RawMessage
	err = pool.QueryRow(ctx, `SELECT actor, action, target, result, request_id, after FROM audit_log WHERE id = $1`, auditID).
		Scan(&actor, &action, &target, &result, &reqID, &after)
	if err != nil {
		t.Fatal(err)
	}
	if actor != "admin" || action != "route.create" || target != got.ID || result != "ok" || reqID != "req-7" || len(after) == 0 {
		t.Errorf("audit: %s %s %s %s %s %s", actor, action, target, result, reqID, after)
	}

	// CA-18.7: the loader brings the same view of the route.
	_, loaded, err := catalog.LoadActive(ctx, pool)
	if err != nil || len(loaded) != 1 || loaded[0].ID != got.ID || loaded[0].AuthType != catalog.AuthJWT ||
		!slices.Equal(loaded[0].AuthScopes, got.AuthScopes) || !loaded[0].ServiceActive || loaded[0].PublicPrefix != "/api" {
		t.Errorf("loaded = %+v, %v", loaded, err)
	}
}

func TestCA_18_3_DuplicateRouteChangesNothing(t *testing.T) {
	pool := dbtest.Start(t)
	ctx := context.Background()
	register(t, pool, catalog.RegisterInput{Name: "orders", UpstreamURL: "http://orders:8000"})
	r := catalog.NewRegistry(pool, 1<<20)
	if _, _, err := r.CreateRoute(ctx, newRoute("orders", "/orders", "GET", "POST"), "admin", "r"); err != nil {
		t.Fatal(err)
	}
	before := counts(t, pool)
	_, _, err := r.CreateRoute(ctx, newRoute("orders", "/orders", "post", "get", "GET"), "admin", "r")
	if !errors.Is(err, catalog.ErrConflict) || err.Error() != "route already exists" {
		t.Fatalf("err = %v", err)
	}
	if after := counts(t, pool); after != before {
		t.Errorf("changed: %v → %v", before, after)
	}
	// Another set of methods is another route.
	if _, _, err := r.CreateRoute(ctx, newRoute("orders", "/orders", "GET"), "admin", "r"); err != nil {
		t.Error(err)
	}
}

func TestCA_18_3_SamePatternWithoutSlashOrNamesIsADuplicate(t *testing.T) {
	// C-07: the trailing slash and the names of the placeholders do not count.
	pool := dbtest.Start(t)
	ctx := context.Background()
	register(t, pool, catalog.RegisterInput{Name: "orders", UpstreamURL: "http://orders:8000"})
	r := catalog.NewRegistry(pool, 1<<20)
	if _, _, err := r.CreateRoute(ctx, newRoute("orders", "/orders/{id}", "GET"), "admin", "r"); err != nil {
		t.Fatal(err)
	}
	other, _, err := r.CreateRoute(ctx, newRoute("orders", "/orders/{id}.pdf", "GET"), "admin", "r")
	if err != nil {
		t.Fatal(err) // the text after "}" makes it another pattern
	}
	before := counts(t, pool)
	for _, pattern := range []string{"/orders/{oid}/", "/orders/{orderId}"} {
		if _, _, err := r.CreateRoute(ctx, newRoute("orders", pattern, "get"), "admin", "r"); !errors.Is(err, catalog.ErrConflict) || err.Error() != "route already exists" {
			t.Errorf("create %s: err = %v", pattern, err)
		}
	}
	if _, err := patch(t, r, other.ID, `{"path_pattern":"/orders/{x}/"}`); !errors.Is(err, catalog.ErrConflict) || err.Error() != "route already exists" {
		t.Errorf("patch: err = %v", err)
	}
	if after := counts(t, pool); after != before {
		t.Errorf("changed: %v → %v", before, after)
	}
}

func TestCA_18_10_CreateNestedInAnotherServiceChangesNothing(t *testing.T) {
	pool := dbtest.Start(t)
	ctx := context.Background()
	register(t, pool, catalog.RegisterInput{Name: "orders", UpstreamURL: "http://orders:8000"})
	register(t, pool, catalog.RegisterInput{Name: "admin", UpstreamURL: "http://admin:8000"})
	r := catalog.NewRegistry(pool, 1<<20)
	if _, _, err := r.CreateRoute(ctx, newRoute("orders", "/api/orders/{id}"), "admin", "r"); err != nil {
		t.Fatal(err)
	}
	before := counts(t, pool)
	_, _, err := r.CreateRoute(ctx, newRoute("admin", "/api/orders/admin"), "admin", "r")
	if !errors.Is(err, catalog.ErrConflict) || err.Error() != `route conflicts with service "orders"` {
		t.Fatalf("err = %v", err)
	}
	if after := counts(t, pool); after != before {
		t.Errorf("changed: %v → %v", before, after)
	}
}

func TestCA_18_1_UnknownServiceIsNotFound(t *testing.T) {
	pool := dbtest.Start(t)
	_, _, err := catalog.NewRegistry(pool, 1<<20).CreateRoute(context.Background(), newRoute("ghost", "/ghost"), "admin", "r")
	if !errors.Is(err, catalog.ErrNotFound) || err.Error() != `service "ghost" not found` {
		t.Errorf("err = %v", err)
	}
}

func TestCA_18_6_DeleteRoute(t *testing.T) {
	pool := dbtest.Start(t)
	ctx := context.Background()
	register(t, pool, catalog.RegisterInput{Name: "orders", UpstreamURL: "http://orders:8000"})
	r := catalog.NewRegistry(pool, 1<<20)
	created, _, err := r.CreateRoute(ctx, newRoute("orders", "/orders"), "admin", "r")
	if err != nil {
		t.Fatal(err)
	}
	before := counts(t, pool)
	auditID, err := r.DeleteRoute(ctx, created.ID, "admin", "req-9")
	if err != nil {
		t.Fatal(err)
	}
	if after := counts(t, pool); after != [3]int64{0, before[1] + 1, before[2] + 1} {
		t.Errorf("counts %v → %v", before, after)
	}
	var action, target string
	var prev json.RawMessage
	if err := pool.QueryRow(ctx, `SELECT action, target, before FROM audit_log WHERE id = $1`, auditID).Scan(&action, &target, &prev); err != nil ||
		action != "route.delete" || target != created.ID || len(prev) == 0 {
		t.Errorf("audit: %s %s %s %v", action, target, prev, err)
	}

	if _, err := r.DeleteRoute(ctx, created.ID, "admin", "r"); !errors.Is(err, catalog.ErrNotFound) || err.Error() != "route not found" {
		t.Errorf("second delete: %v", err)
	}
}

// CA-18.9 (S-04): a failed rebuild turns the audit row of the saved change to error.
func TestCA_18_9_MarkAuditError(t *testing.T) {
	pool := dbtest.Start(t)
	ctx := context.Background()
	register(t, pool, catalog.RegisterInput{Name: "orders", UpstreamURL: "http://orders:8000"})
	r := catalog.NewRegistry(pool, 1<<20)
	_, auditID, err := r.CreateRoute(ctx, newRoute("orders", "/orders"), "admin", "r")
	if err != nil {
		t.Fatal(err)
	}
	if err := r.MarkAuditError(ctx, auditID); err != nil {
		t.Fatal(err)
	}
	var result string
	if err := pool.QueryRow(ctx, `SELECT result FROM audit_log WHERE id = $1`, auditID).Scan(&result); err != nil || result != "error" {
		t.Errorf("result = %q, %v", result, err)
	}
}

func patch(t *testing.T, r *catalog.Registry, id, body string) (catalog.Route, error) {
	t.Helper()
	route, _, err := patchAudited(t, r, id, body)
	return route, err
}

func patchAudited(t *testing.T, r *catalog.Registry, id, body string) (catalog.Route, string, error) {
	t.Helper()
	var p map[string]json.RawMessage
	if err := json.Unmarshal([]byte(body), &p); err != nil {
		t.Fatal(err)
	}
	return r.UpdateRoute(context.Background(), id, p, "admin", "req-u")
}

func TestCA_18_4_PatchSubsetChangesOnlyThose(t *testing.T) {
	pool := dbtest.Start(t)
	ctx := context.Background()
	register(t, pool, catalog.RegisterInput{Name: "orders", UpstreamURL: "http://orders:8000"})
	r := catalog.NewRegistry(pool, 1<<20)
	in := newRoute("orders", "/orders", "GET")
	in.AuthScopes, in.RateLimitRPM = []string{"read:orders"}, 60
	created, _, err := r.CreateRoute(ctx, in, "admin", "r")
	if err != nil {
		t.Fatal(err)
	}
	before := counts(t, pool)

	got, auditID, err := patchAudited(t, r, created.ID, `{"timeout_ms":1000,"allowed_methods":["post","get"],"filters":[{"name":"AddRequestHeader","args":{"X":"1"}}]}`)
	if err != nil {
		t.Fatal(err)
	}
	if got.TimeoutMS != 1000 || !slices.Equal(got.AllowedMethods, []string{"GET", "POST"}) || got.RateLimitRPM != 60 ||
		!slices.Equal(got.AuthScopes, []string{"read:orders"}) || got.AuthType != catalog.AuthJWT || got.Weight != 100 ||
		got.ID != created.ID || !got.CreatedAt.Equal(created.CreatedAt) || len(got.PinnedFields) != 0 {
		t.Errorf("route = %+v", got)
	}
	if after := counts(t, pool); after != [3]int64{before[0], before[1] + 1, before[2] + 1} {
		t.Errorf("counts %v → %v", before, after)
	}
	var action string
	var prev, next json.RawMessage
	if err := pool.QueryRow(ctx, `SELECT action, before, after FROM audit_log WHERE id = $1`, auditID).Scan(&action, &prev, &next); err != nil ||
		action != "route.update" || len(prev) == 0 || len(next) == 0 {
		t.Errorf("audit: %s %s %s %v", action, prev, next, err)
	}
	// T-75: before is the route as it was and after as it ended up.
	var b, a struct {
		TimeoutMS int    `json:"timeout_ms"`
		ID        string `json:"id"`
	}
	if json.Unmarshal(prev, &b) != nil || json.Unmarshal(next, &a) != nil || b.TimeoutMS != 5000 || a.TimeoutMS != 1000 || b.ID != created.ID || a.ID != created.ID {
		t.Errorf("audit before %s, after %s", prev, next)
	}

	// A null on a list empties it; a null on a scalar leaves it.
	if got, err = patch(t, r, created.ID, `{"auth_scopes":null,"weight":null}`); err != nil || len(got.AuthScopes) != 0 || got.Weight != 100 {
		t.Errorf("null: %+v, %v", got, err)
	}
}

func TestCA_18_5_PatchRefusesNonEditableFields(t *testing.T) {
	pool := dbtest.Start(t)
	register(t, pool, catalog.RegisterInput{Name: "orders", UpstreamURL: "http://orders:8000"})
	r := catalog.NewRegistry(pool, 1<<20)
	created, _, err := r.CreateRoute(context.Background(), newRoute("orders", "/orders"), "admin", "r")
	if err != nil {
		t.Fatal(err)
	}
	before := counts(t, pool)
	for _, field := range []string{"id", "service_id", "source", "pinned_fields", "created_at"} {
		_, err := patch(t, r, created.ID, `{"weight":5,"`+field+`":"x"}`)
		if !errors.Is(err, catalog.ErrInvalid) || err.Error() != `field "`+field+`" is not editable` {
			t.Errorf("%s: err = %v", field, err)
		}
	}
	if after := counts(t, pool); after != before {
		t.Errorf("changed: %v → %v", before, after)
	}
}

func TestCA_18_2_PatchValidatesTheResult(t *testing.T) {
	pool := dbtest.Start(t)
	register(t, pool, catalog.RegisterInput{Name: "orders", UpstreamURL: "http://orders:8000"})
	r := catalog.NewRegistry(pool, 1<<20)
	created, _, err := r.CreateRoute(context.Background(), newRoute("orders", "/orders"), "admin", "r")
	if err != nil {
		t.Fatal(err)
	}
	before := counts(t, pool)
	for body, msg := range map[string]string{
		`{"weight":101}`: "invalid weight", `{"auth_type":"basic"}`: "invalid auth_type", `{"timeout_ms":-1}`: "invalid timeout_ms",
		`{"path_pattern":"x"}`: "invalid path_pattern", `{"weight":"x"}`: "invalid weight", // T-79: the type error names its field
	} {
		if _, err := patch(t, r, created.ID, body); !errors.Is(err, catalog.ErrInvalid) || err.Error() != msg {
			t.Errorf("%s: err = %v", body, err)
		}
	}
	if after := counts(t, pool); after != before {
		t.Errorf("changed: %v → %v", before, after)
	}
}

func TestCA_18_4_PatchOfDiscoveredRoutePinsTheChangedFields(t *testing.T) {
	pool := dbtest.Start(t)
	ctx := context.Background()
	register(t, pool, catalog.RegisterInput{Name: "orders", UpstreamURL: "http://orders:8000"})
	r := catalog.NewRegistry(pool, 1<<20)
	created, _, err := r.CreateRoute(ctx, newRoute("orders", "/orders"), "admin", "r")
	if err != nil {
		t.Fatal(err)
	}
	// T-21 is the one that creates discovered routes; until then, turn this one into one.
	if _, err := pool.Exec(ctx, `UPDATE routes SET source = 'openapi' WHERE id = $1`, created.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = patch(t, r, created.ID, `{"weight":5,"timeout_ms":900}`); err != nil {
		t.Fatal(err)
	}
	got, err := patch(t, r, created.ID, `{"weight":7,"auth_type":"none"}`)
	if err != nil || !slices.Equal(got.PinnedFields, []string{"auth_type", "timeout_ms", "weight"}) || got.Weight != 7 {
		t.Errorf("pinned = %v, %+v, %v", got.PinnedFields, got, err)
	}
}

func TestCA_18_3_PatchToAnExistingRouteIsConflict(t *testing.T) {
	pool := dbtest.Start(t)
	register(t, pool, catalog.RegisterInput{Name: "orders", UpstreamURL: "http://orders:8000"})
	r := catalog.NewRegistry(pool, 1<<20)
	ctx := context.Background()
	if _, _, err := r.CreateRoute(ctx, newRoute("orders", "/orders", "GET", "POST"), "admin", "r"); err != nil {
		t.Fatal(err)
	}
	other, _, err := r.CreateRoute(ctx, newRoute("orders", "/orders", "GET"), "admin", "r")
	if err != nil {
		t.Fatal(err)
	}
	before := counts(t, pool)
	if _, err := patch(t, r, other.ID, `{"allowed_methods":["post","get"]}`); !errors.Is(err, catalog.ErrConflict) || err.Error() != "route already exists" {
		t.Errorf("err = %v", err)
	}
	if after := counts(t, pool); after != before {
		t.Errorf("changed: %v → %v", before, after)
	}
}

func TestCA_18_10_PatchNestedInAnotherServiceChangesNothing(t *testing.T) {
	pool := dbtest.Start(t)
	ctx := context.Background()
	register(t, pool, catalog.RegisterInput{Name: "orders", UpstreamURL: "http://orders:8000"})
	register(t, pool, catalog.RegisterInput{Name: "admin", UpstreamURL: "http://admin:8000"})
	r := catalog.NewRegistry(pool, 1<<20)
	if _, _, err := r.CreateRoute(ctx, newRoute("orders", "/api/orders/{id}"), "admin", "r"); err != nil {
		t.Fatal(err)
	}
	mine, _, err := r.CreateRoute(ctx, newRoute("admin", "/api/admin"), "admin", "r")
	if err != nil {
		t.Fatal(err)
	}
	before := counts(t, pool)
	if _, err := patch(t, r, mine.ID, `{"path_pattern":"/api/orders/admin"}`); !errors.Is(err, catalog.ErrConflict) ||
		err.Error() != `route conflicts with service "orders"` {
		t.Errorf("err = %v", err)
	}
	if after := counts(t, pool); after != before {
		t.Errorf("changed: %v → %v", before, after)
	}
	var pattern string
	if err := pool.QueryRow(ctx, `SELECT path_pattern FROM routes WHERE id = $1`, mine.ID).Scan(&pattern); err != nil || pattern != "/api/admin" {
		t.Errorf("pattern = %q, %v", pattern, err)
	}
}

func TestCA_18_8_PatchUnknownRouteIsNotFound(t *testing.T) {
	pool := dbtest.Start(t)
	_, err := patch(t, catalog.NewRegistry(pool, 1<<20), "7f1d4fae-7dec-11d0-a765-00a0c91e6bf6", `{"weight":1}`)
	if !errors.Is(err, catalog.ErrNotFound) || err.Error() != "route not found" {
		t.Errorf("err = %v", err)
	}
}

func TestCA_18_6_DeleteTheLastRouteOfAService(t *testing.T) {
	pool := dbtest.Start(t)
	ctx := context.Background()
	register(t, pool, catalog.RegisterInput{Name: "orders", UpstreamURL: "http://orders:8000"})
	r := catalog.NewRegistry(pool, 1<<20)
	route, _, err := r.CreateRoute(ctx, newRoute("orders", "/orders"), "admin", "r")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.DeleteRoute(ctx, route.ID, "admin", "r"); err != nil {
		t.Fatalf("delete the only route: %v", err)
	}
	var routes, services int
	if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM routes), (SELECT count(*) FROM services)`).Scan(&routes, &services); err != nil ||
		routes != 0 || services != 1 {
		t.Errorf("routes %d, services %d, %v: the service stays without routes", routes, services, err)
	}
}
