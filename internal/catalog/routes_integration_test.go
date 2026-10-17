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
