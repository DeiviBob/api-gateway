//go:build integration

package routing_test

import (
	"context"
	"testing"

	"github.com/deivi/api-gateway/internal/catalog"
	"github.com/deivi/api-gateway/internal/platform/db/dbtest"
	"github.com/deivi/api-gateway/internal/routing"
)

func TestCA_01_6_And_25_6_TableHoldsOnlyActiveServices(t *testing.T) {
	pool := dbtest.Start(t)
	ctx := context.Background()
	reg := catalog.NewRegistry(pool, 1<<20)
	off := false
	for _, name := range []string{"on", "off"} {
		if _, err := reg.Register(ctx, catalog.RegisterInput{Name: name, UpstreamURL: "http://" + name + ":1", AutoDiscover: &off}, "register", "r"); err != nil {
			t.Fatal(err)
		}
		_, err := pool.Exec(ctx, `INSERT INTO routes (service_id, source, path_pattern, upstream_url, upstream_urls, allowed_methods)
			SELECT id, 'manual', '/' || name || '/{id}', upstream_url, ARRAY[upstream_url], '{GET}' FROM services WHERE name = $1`, name)
		if err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pool.Exec(ctx, `UPDATE services SET is_active = false, deactivated_by = 'manual' WHERE name = 'off'`); err != nil {
		t.Fatal(err)
	}

	rl := routing.NewReloader(func(ctx context.Context) (int64, []catalog.Route, error) { return catalog.LoadActive(ctx, pool) })
	if err := rl.Reload(ctx); err != nil {
		t.Fatal(err)
	}
	tbl := rl.Current()
	if tbl.Version != 2 {
		t.Errorf("version = %d, want 2 (one per register)", tbl.Version)
	}
	r, ok := tbl.Lookup("GET", "", "/on/7")
	if !ok || r.PathPattern != "/on/{id}" || r.AllowedMethods[0] != "GET" || r.Weight != 100 || r.CreatedAt.IsZero() {
		t.Errorf("active route: %+v, %v", r, ok)
	}
	if _, ok := tbl.Lookup("GET", "", "/off/7"); ok {
		t.Error("route of an inactive service is in the table")
	}
}

func TestLoadActiveWithNoRoutes(t *testing.T) {
	pool := dbtest.Start(t)
	v, routes, err := catalog.LoadActive(context.Background(), pool)
	if err != nil || v != 0 || len(routes) != 0 {
		t.Fatalf("v=%d routes=%v err=%v", v, routes, err)
	}
}
