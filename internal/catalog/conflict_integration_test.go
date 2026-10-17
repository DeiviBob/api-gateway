//go:build integration

package catalog_test

import (
	"context"
	"errors"
	"testing"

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
	for _, name := range []string{"orders", "orders-canary"} {
		res, err := r.Register(ctx, catalog.RegisterInput{Name: name, UpstreamURL: url, PublicPrefix: ptr("/api/v1/orders")}, "register", "r")
		if err != nil || res.Routes != 3 {
			t.Fatalf("%s: res = %+v, %v", name, res, err)
		}
	}
	// A sibling prefix is not nested.
	if _, err := r.Register(ctx, catalog.RegisterInput{Name: "ordersbis", UpstreamURL: url, PublicPrefix: ptr("/api/v1/ordersbis")}, "register", "r"); err != nil {
		t.Fatal(err)
	}
}
