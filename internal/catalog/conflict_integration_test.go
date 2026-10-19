//go:build integration

package catalog_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/deivi/api-gateway/internal/catalog"
	"github.com/deivi/api-gateway/internal/platform/db/dbtest"
)

func TestCA_16_9_NestedPrefixConflictChangesNothing(t *testing.T) {
	pool := dbtest.Start(t)
	ctx := context.Background()
	url := openapiServer(t, spec) // routes /api/v1/orders and /api/v1/orders/orders
	r := catalog.NewRegistry(pool, 1<<20)
	if _, err := r.Register(ctx, catalog.RegisterInput{Name: "orders", UpstreamURL: url, PublicPrefix: ptr("/api/v1/orders")}, "register", "r"); err != nil {
		t.Fatal(err)
	}
	// S-34: an inactive service still counts.
	if _, err := pool.Exec(ctx, `UPDATE services SET is_active = false`); err != nil {
		t.Fatal(err)
	}
	var before [3]int64
	snapshot := func(dst *[3]int64) {
		t.Helper()
		err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM services), (SELECT count(*) FROM audit_log), (SELECT version FROM config_state)`).
			Scan(&dst[0], &dst[1], &dst[2])
		if err != nil {
			t.Fatal(err)
		}
	}
	snapshot(&before)

	for _, prefix := range []string{"/api/v1/orders/orders/admin", "/api"} {
		_, err := r.Register(ctx, catalog.RegisterInput{Name: "admin", UpstreamURL: url, PublicPrefix: ptr(prefix)}, "register", "r")
		if !errors.Is(err, catalog.ErrConflict) || err.Error() != `route conflicts with service "orders"` {
			t.Fatalf("%s: err = %v", prefix, err)
		}
		var after [3]int64
		snapshot(&after)
		if after != before {
			t.Errorf("%s: changed: before=%v after=%v", prefix, before, after)
		}
	}
}

func TestCA_16_9_IdenticalPrefixIsAccepted(t *testing.T) {
	pool := dbtest.Start(t)
	ctx := context.Background()
	url := openapiServer(t, spec)
	r := catalog.NewRegistry(pool, 1<<20)
	for _, name := range []string{"orders", "orders-canary"} { // a canary between services is opened by an admin (RN-28)
		res, err := r.Register(ctx, catalog.RegisterInput{Name: name, UpstreamURL: url, PublicPrefix: ptr("/api/v1/orders")}, "admin", "r")
		if err != nil || res.Routes != 3 {
			t.Fatalf("%s: res = %+v, %v", name, res, err)
		}
	}
	// A sibling prefix is not nested.
	if _, err := r.Register(ctx, catalog.RegisterInput{Name: "ordersbis", UpstreamURL: url, PublicPrefix: ptr("/api/v1/ordersbis")}, "register", "r"); err != nil {
		t.Fatal(err)
	}
}

// B-19: deleting the deep route of one side of a canary would leave the other side's deep prefix nested
// inside a service that no longer has it (RN-27), so the delete is refused and nothing changes.
func TestRN_27_DeleteThatLeavesNestedPrefixChangesNothing(t *testing.T) {
	pool := dbtest.Start(t)
	ctx := context.Background()
	url := openapiServer(t, spec)
	r := catalog.NewRegistry(pool, 1<<20)
	for _, name := range []string{"orders", "orders-canary"} {
		if _, err := r.Register(ctx, catalog.RegisterInput{Name: name, UpstreamURL: url, PublicPrefix: ptr("/api/v1/orders")}, "admin", "r"); err != nil {
			t.Fatal(err)
		}
	}
	// The spec gives two deep routes (GET and POST /orders): deleting the first still leaves one.
	rows, err := pool.Query(ctx, `SELECT r.id FROM routes r JOIN services s ON s.id = r.service_id
		WHERE s.name = 'orders' AND r.path_pattern = '/api/v1/orders/orders' ORDER BY r.id`)
	if err != nil {
		t.Fatal(err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil || len(ids) != 2 {
		t.Fatalf("deep routes = %v, %v", ids, err)
	}
	if _, err := r.DeleteRoute(ctx, ids[0], "admin", "r"); err != nil {
		t.Fatal(err)
	}
	id := ids[1]
	before := counts(t, pool)
	if _, err := r.DeleteRoute(ctx, id, "admin", "r"); !errors.Is(err, catalog.ErrConflict) || err.Error() != `route conflicts with service "orders-canary"` {
		t.Fatalf("err = %v", err)
	}
	if after := counts(t, pool); after != before {
		t.Errorf("changed: %v → %v", before, after)
	}
}
