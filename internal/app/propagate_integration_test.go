//go:build integration

package app

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/deivi/api-gateway/internal/auth"
	"github.com/deivi/api-gateway/internal/catalog"
	"github.com/deivi/api-gateway/internal/gateway"
	"github.com/deivi/api-gateway/internal/obs"
	"github.com/deivi/api-gateway/internal/platform/db/dbtest"
	"github.com/deivi/api-gateway/internal/routing"
)

// queryCounter counts every statement a pool sends (RNF-01: none on the hot path).
type queryCounter struct{ n atomic.Int64 }

func (c *queryCounter) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	c.n.Add(1)
	return ctx
}

func (*queryCounter) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

// instance is one gateway process: its own pool and table, kept in step by propagate.
type instance struct {
	pool    *pgxpool.Pool
	tables  *routing.Reloader
	queries *queryCounter
}

func newInstance(t *testing.T, dsn string) instance {
	t.Helper()
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	counter := &queryCounter{}
	cfg.ConnConfig.Tracer = counter
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	tables := routing.NewReloader(func(ctx context.Context) (int64, []catalog.Route, error) { return catalog.LoadActive(ctx, pool) })
	if err := tables.Reload(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(propagate(context.Background(), pool, tables, obs.NewLogger(io.Discard)))
	return instance{pool, tables, counter}
}

// within fails unless instance b serves a table that passes ok in under 5 s (RNF-02).
func within(t *testing.T, b instance, ok func(*routing.Table) bool) time.Duration {
	t.Helper()
	start := time.Now()
	for time.Since(start) < 5*time.Second {
		if ok(b.tables.Current()) {
			return time.Since(start)
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("instance B still on v%d after 5 s", b.tables.Current().Version)
	return 0
}

func TestCA_25_4_And_19_5_WriteOnAReachesB(t *testing.T) {
	dsn := dbtest.Start(t).Config().ConnString()
	ctx := context.Background()
	a, b := newInstance(t, dsn), newInstance(t, dsn)
	reg := catalog.NewRegistry(a.pool, 1<<20)

	off := false
	if _, err := reg.Register(ctx, catalog.RegisterInput{Name: "orders", UpstreamURL: "http://orders:8000", AutoDiscover: &off}, "admin", "r"); err != nil {
		t.Fatal(err)
	}
	route, _, err := reg.CreateRoute(ctx, catalog.RouteInput{
		ServiceName: "orders", PathPattern: "/orders", AuthType: catalog.AuthNone, Weight: 100,
	}, "admin", "r")
	if err != nil {
		t.Fatal(err)
	}
	took := within(t, b, func(tbl *routing.Table) bool { _, ok := tbl.Lookup("GET", "", "/orders"); return ok })
	t.Logf("route reached B in %v", took)

	if _, err := reg.SetWeight(ctx, route.ID, 5, "admin", "r"); err != nil {
		t.Fatal(err)
	}
	within(t, b, func(tbl *routing.Table) bool { r, ok := tbl.Lookup("GET", "", "/orders"); return ok && r.Weight == 5 })

	// B's listening session dies; the change made meanwhile still arrives, via the reload on reconnect.
	if _, err := a.pool.Exec(ctx, `SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE query ILIKE 'listen%'`); err != nil {
		t.Fatal(err)
	}
	if _, err := reg.SetRateLimit(ctx, route.ID, 42, "admin", "r"); err != nil {
		t.Fatal(err)
	}
	within(t, b, func(tbl *routing.Table) bool {
		r, ok := tbl.Lookup("GET", "", "/orders")
		return ok && r.RateLimitRPM == 42
	})
	within(t, a, func(tbl *routing.Table) bool {
		r, ok := tbl.Lookup("GET", "", "/orders")
		return ok && r.RateLimitRPM == 42
	})
}

func TestRNF_01_NoSQLOnTheHotPath(t *testing.T) {
	dsn := dbtest.Start(t).Config().ConnString()
	ctx := context.Background()
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))
	defer upstream.Close()
	b := newInstance(t, dsn)
	off := false
	reg := catalog.NewRegistry(b.pool, 1<<20)
	if _, err := reg.Register(ctx, catalog.RegisterInput{Name: "echo", UpstreamURL: upstream.URL, AutoDiscover: &off}, "admin", "r"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := reg.CreateRoute(ctx, catalog.RouteInput{ServiceName: "echo", PathPattern: "/echo", AuthType: catalog.AuthNone}, "admin", "r"); err != nil {
		t.Fatal(err)
	}
	within(t, b, func(tbl *routing.Table) bool { _, ok := tbl.Lookup("GET", "", "/echo"); return ok })

	public := httptest.NewServer(gateway.NewHandler(b.tables, gateway.Options{MaxBodyBytes: 1 << 20, Auth: auth.NewRegistry()}, obs.NewLogger(io.Discard)))
	defer public.Close()
	before := b.queries.n.Load()
	for i := range 1000 {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, public.URL+"/echo/x", nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := public.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("request %d: %d", i, resp.StatusCode)
		}
	}
	if n := b.queries.n.Load() - before; n != 0 {
		t.Errorf("%d SQL statements during 1 000 requests", n)
	}
}
