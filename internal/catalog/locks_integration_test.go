//go:build integration

package catalog_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/deivi/api-gateway/internal/catalog"
	"github.com/deivi/api-gateway/internal/platform/db/dbtest"
)

// waitForLockWait fails unless, before done closes, another session shows up waiting on a lock.
func waitForLockWait(t *testing.T, pool *pgxpool.Pool, done <-chan error) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		select {
		case err := <-done:
			t.Fatalf("the write finished without waiting for the lock: %v", err)
		default:
		}
		var n int
		if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM pg_stat_activity
			WHERE wait_event_type = 'Lock' AND datname = current_database()`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n > 0 {
			return
		}
	}
	t.Fatal("no session waited for the lock")
}

func TestS_35_EveryWriteChecksRN27AfterTheConfigStateLock(t *testing.T) {
	// T-75 (H-04): another session holds config_state and, in that transaction, adds a route of "other"
	// nested under orders' /api/orders. Each write of orders waits for it and, checking after the lock,
	// must see it and answer 409; checking before the lock, it would pass and leave the nesting.
	for _, c := range []struct {
		name  string
		write func(r *catalog.Registry, routeID string) error
	}{
		{"register", func(r *catalog.Registry, _ string) error {
			_, err := r.Register(context.Background(), catalog.RegisterInput{Name: "orders", UpstreamURL: "http://orders:8000", AutoDiscover: ptr(false)}, "admin", "r")
			return err
		}},
		{"create route", func(r *catalog.Registry, _ string) error {
			_, _, err := r.CreateRoute(context.Background(), newRoute("orders", "/orders-new"), "admin", "r")
			return err
		}},
		{"update route", func(r *catalog.Registry, id string) error {
			_, _, err := r.UpdateRoute(context.Background(), id, map[string]json.RawMessage{"weight": json.RawMessage("7")}, "admin", "r")
			return err
		}},
		{"delete route", func(r *catalog.Registry, id string) error {
			_, err := r.DeleteRoute(context.Background(), id, "admin", "r")
			return err
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			pool := dbtest.Start(t)
			ctx := context.Background()
			register(t, pool, catalog.RegisterInput{Name: "orders", UpstreamURL: "http://orders:8000"})
			register(t, pool, catalog.RegisterInput{Name: "other", UpstreamURL: "http://other:8000"})
			r := catalog.NewRegistry(pool, 1<<20)
			if _, _, err := r.CreateRoute(ctx, newRoute("orders", "/api/orders"), "admin", "r"); err != nil {
				t.Fatal(err)
			}
			extra, _, err := r.CreateRoute(ctx, newRoute("orders", "/extra"), "admin", "r")
			if err != nil {
				t.Fatal(err)
			}
			x, err := pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = x.Rollback(ctx) }()
			if _, err := x.Exec(ctx, `SELECT 1 FROM config_state FOR UPDATE`); err != nil {
				t.Fatal(err)
			}
			if _, err := x.Exec(ctx, `INSERT INTO routes (service_id, source, path_pattern, upstream_url, upstream_urls, allowed_methods)
				SELECT id, 'manual', '/api/orders/x', upstream_url, ARRAY[upstream_url], '{}' FROM services WHERE name = 'other'`); err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 1)
			go func() { done <- c.write(r, extra.ID) }()
			waitForLockWait(t, pool, done)
			if err := x.Commit(ctx); err != nil {
				t.Fatal(err)
			}
			if err := <-done; !errors.Is(err, catalog.ErrConflict) || err.Error() != `route conflicts with service "other"` {
				t.Errorf("err = %v, want the 409 of RN-27", err)
			}
		})
	}
}

func TestCA_18_6_DeleteLocksTheServiceFirst(t *testing.T) {
	// T-75: the same lock order as the other writes (service, then route); without it a delete and a
	// register of the service can deadlock.
	pool := dbtest.Start(t)
	ctx := context.Background()
	register(t, pool, catalog.RegisterInput{Name: "orders", UpstreamURL: "http://orders:8000"})
	r := catalog.NewRegistry(pool, 1<<20)
	route, _, err := r.CreateRoute(ctx, newRoute("orders", "/orders"), "admin", "r")
	if err != nil {
		t.Fatal(err)
	}
	x, err := pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = x.Rollback(ctx) }() // a failed check must not leave the pool waiting for this connection
	if _, err := x.Exec(ctx, `SELECT 1 FROM services WHERE name = 'orders' FOR UPDATE`); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { _, err := r.DeleteRoute(ctx, route.ID, "admin", "r"); done <- err }()
	waitForLockWait(t, pool, done)
	if err := x.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Errorf("delete after the lock: %v", err)
	}
}
