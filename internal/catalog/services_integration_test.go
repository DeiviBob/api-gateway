//go:build integration

package catalog_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/deivi/api-gateway/internal/catalog"
	"github.com/deivi/api-gateway/internal/platform/db/dbtest"
)

func TestCA_20_1_DeleteServiceCascades(t *testing.T) {
	pool := dbtest.Start(t)
	ctx := context.Background()
	register(t, pool, catalog.RegisterInput{Name: "orders", UpstreamURL: "http://orders:8000"})
	register(t, pool, catalog.RegisterInput{Name: "users", UpstreamURL: "http://users:8000"})
	r := catalog.NewRegistry(pool, 1<<20)
	for _, in := range []catalog.RouteInput{newRoute("orders", "/orders"), newRoute("users", "/users")} {
		if _, _, err := r.CreateRoute(ctx, in, "admin", "r"); err != nil {
			t.Fatal(err)
		}
	}
	// API keys arrive with T-30; the cascade is the schema's, so insert them by hand.
	if _, err := pool.Exec(ctx, `INSERT INTO api_keys (key_hash, service_id, name)
		SELECT repeat(left(name, 1), 64), id, name FROM services`); err != nil {
		t.Fatal(err)
	}
	before := counts(t, pool)

	auditID, err := r.DeleteService(ctx, "orders", "admin", "req-d")
	if err != nil {
		t.Fatal(err)
	}
	var services, keys int
	if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM services WHERE name = 'orders'),
		(SELECT count(*) FROM api_keys)`).Scan(&services, &keys); err != nil || services != 0 || keys != 1 {
		t.Errorf("services=%d keys=%d err=%v", services, keys, err)
	}
	if after := counts(t, pool); after != [3]int64{before[0] - 1, before[1] + 1, before[2] + 1} {
		t.Errorf("counts %v → %v", before, after)
	}
	var actor, action, target, result, reqID string
	var prev json.RawMessage
	if err := pool.QueryRow(ctx, `SELECT actor, action, target, result, request_id, before FROM audit_log WHERE id = $1`, auditID).
		Scan(&actor, &action, &target, &result, &reqID, &prev); err != nil || actor != "admin" || action != "service.delete" ||
		target != "orders" || result != "ok" || reqID != "req-d" || len(prev) == 0 {
		t.Errorf("audit: %s %s %s %s %s %s %v", actor, action, target, result, reqID, prev, err)
	}
	// The audit trail survives the service (RN-15).
	var trail int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM audit_log WHERE target = 'orders'`).Scan(&trail); err != nil || trail < 2 {
		t.Errorf("trail = %d, %v", trail, err)
	}
}

func TestCA_20_2_DeactivateTakesRoutesOutOfTheTable(t *testing.T) {
	pool := dbtest.Start(t)
	ctx := context.Background()
	register(t, pool, catalog.RegisterInput{Name: "orders", UpstreamURL: "http://orders:8000"})
	r := catalog.NewRegistry(pool, 1<<20)
	if _, _, err := r.CreateRoute(ctx, newRoute("orders", "/orders"), "admin", "r"); err != nil {
		t.Fatal(err)
	}
	before := counts(t, pool)
	auditID, err := r.DeactivateService(ctx, "orders", "admin", "req-x")
	if err != nil {
		t.Fatal(err)
	}
	var active bool
	var by string
	if err := pool.QueryRow(ctx, `SELECT is_active, deactivated_by FROM services WHERE name = 'orders'`).Scan(&active, &by); err != nil ||
		active || by != "manual" {
		t.Errorf("active=%v by=%q err=%v", active, by, err)
	}
	if after := counts(t, pool); after != [3]int64{before[0], before[1] + 1, before[2] + 1} {
		t.Errorf("counts %v → %v (routes stay in the database)", before, after)
	}
	if _, routes, err := catalog.LoadActive(ctx, pool); err != nil || len(routes) != 0 {
		t.Errorf("loaded = %v, %v", routes, err)
	}
	var action, target string
	var prev, next json.RawMessage
	if err := pool.QueryRow(ctx, `SELECT action, target, before, after FROM audit_log WHERE id = $1`, auditID).
		Scan(&action, &target, &prev, &next); err != nil || action != "service.deactivate" || target != "orders" || len(prev) == 0 || len(next) == 0 {
		t.Errorf("audit: %s %s %s %s %v", action, target, prev, next, err)
	}
}

func TestCA_20_3_ReRegisterReactivatesManualDeactivation(t *testing.T) {
	pool := dbtest.Start(t)
	ctx := context.Background()
	register(t, pool, catalog.RegisterInput{Name: "orders", UpstreamURL: "http://orders:8000"})
	r := catalog.NewRegistry(pool, 1<<20)
	if _, _, err := r.CreateRoute(ctx, newRoute("orders", "/orders"), "admin", "r"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.DeactivateService(ctx, "orders", "admin", "r"); err != nil {
		t.Fatal(err)
	}
	registerBy(t, pool, "admin", catalog.RegisterInput{Name: "orders", UpstreamURL: "http://orders:8000"}) // only admin revives it (C-06)
	var active bool
	var by *string
	if err := pool.QueryRow(ctx, `SELECT is_active, deactivated_by FROM services WHERE name = 'orders'`).Scan(&active, &by); err != nil ||
		!active || by != nil {
		t.Errorf("active=%v by=%v err=%v", active, by, err)
	}
	if _, routes, err := catalog.LoadActive(ctx, pool); err != nil || len(routes) != 1 {
		t.Errorf("loaded = %v, %v", routes, err)
	}
}

func TestCA_20_4_UnknownServiceIsNotFound(t *testing.T) {
	pool := dbtest.Start(t)
	r := catalog.NewRegistry(pool, 1<<20)
	before := counts(t, pool)
	if _, err := r.DeleteService(context.Background(), "ghost", "admin", "r"); !errors.Is(err, catalog.ErrNotFound) ||
		err.Error() != `service "ghost" not found` {
		t.Errorf("delete: %v", err)
	}
	if _, err := r.DeactivateService(context.Background(), "ghost", "admin", "r"); !errors.Is(err, catalog.ErrNotFound) ||
		err.Error() != `service "ghost" not found` {
		t.Errorf("deactivate: %v", err)
	}
	if after := counts(t, pool); after != before {
		t.Errorf("changed: %v → %v", before, after)
	}
}
