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

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/deivi/api-gateway/internal/auth"
	"github.com/deivi/api-gateway/internal/catalog"
	"github.com/deivi/api-gateway/internal/gateway"
	"github.com/deivi/api-gateway/internal/health"
	"github.com/deivi/api-gateway/internal/obs"
	"github.com/deivi/api-gateway/internal/platform/db/dbtest"
	"github.com/deivi/api-gateway/internal/platform/redisx/redistest"
)

// healthUpstream serves the route with 200 and its health path with a status the test switches.
type healthUpstream struct {
	*httptest.Server
	health, hits atomic.Int64
}

func newHealthUpstream(t *testing.T) *healthUpstream {
	t.Helper()
	u := &healthUpstream{}
	u.health.Store(http.StatusOK)
	u.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" {
			w.WriteHeader(int(u.health.Load()))
			return
		}
		u.hits.Add(1)
	}))
	t.Cleanup(u.Close)
	return u
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatalf("%s: not within 5 s", what)
}

func TestCA_15_3_15_4_And_03_6_HealthAppliedAcrossInstances(t *testing.T) {
	pool := dbtest.Start(t)
	rdb := redis.NewClient(&redis.Options{Addr: redistest.Start(t)})
	t.Cleanup(func() { _ = rdb.Close() })
	ctx := context.Background()
	log := obs.NewLogger(io.Discard)
	a, b := newHealthUpstream(t), newHealthUpstream(t)

	reg := catalog.NewRegistry(pool, 1<<20)
	off := false
	if _, err := reg.Register(ctx, catalog.RegisterInput{Name: "orders", UpstreamURL: a.URL, AutoDiscover: &off}, "admin", "r"); err != nil {
		t.Fatal(err)
	}
	in := catalog.NewRouteInput()
	in.ServiceName, in.PathPattern, in.AuthType, in.RetryCount = "orders", "/orders", catalog.AuthNone, 0
	route, _, err := reg.CreateRoute(ctx, in, "admin", "r")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := reg.ReplaceUpstreams(ctx, route.ID, []string{a.URL, b.URL}, "admin", "r"); err != nil {
		t.Fatal(err)
	}

	// Instance A runs the poller; instance B only serves traffic with its own table and snapshot.
	poller := newPoller(pool, rdb, reg, log)
	cycle := func(n int) {
		for range n {
			if err := poller.Cycle(ctx); err != nil {
				t.Fatal(err)
			}
		}
	}
	other := newInstance(t, pool.Config().ConnString())
	snap := &health.Snapshot{}
	t.Cleanup(watchHealth(ctx, other.pool, health.NewStore(rdb), snap, log))
	h := gateway.NewHandler(other.tables, gateway.Options{Auth: auth.NewRegistry(), MaxBodyBytes: 1 << 20, Health: snap}, log)
	send := func(n int) int {
		var last int
		for range n {
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequestWithContext(ctx, http.MethodGet, "/orders", nil))
			last = w.Code
		}
		return last
	}

	a.health.Store(http.StatusServiceUnavailable)
	cycle(1)
	if err := snap.Refresh(ctx, health.NewStore(rdb)); err != nil { // T-82: B reads the state now, without waiting for the notice
		t.Fatal(err)
	}
	send(6)
	if a.hits.Load() == 0 {
		t.Fatal("one failed check took the instance out (CA-03.7)")
	}
	cycle(2) // third failure: the threshold
	eventually(t, "B excludes the instance", func() bool { return !snap.Healthy(a.URL) })
	before := a.hits.Load()
	send(6)
	if a.hits.Load() != before || b.hits.Load() == 0 {
		t.Fatalf("hits after the threshold: a +%d, b %d", a.hits.Load()-before, b.hits.Load())
	}

	b.health.Store(http.StatusServiceUnavailable)
	cycle(3)
	eventually(t, "B drops the service's routes", func() bool { return other.tables.Current().Len() == 0 })
	if code := send(1); code != http.StatusNotFound {
		t.Fatalf("inactive service answered %d", code)
	}
	assertAudit(t, pool, "service.health_deactivate", "health")

	a.health.Store(http.StatusOK)
	cycle(1)
	eventually(t, "B gets the route back", func() bool { _, ok := other.tables.Current().Lookup("GET", "", "/orders"); return ok })
	assertAudit(t, pool, "service.health_activate", "")

	if _, err := reg.DeactivateService(ctx, "orders", "admin", "r"); err != nil {
		t.Fatal(err)
	}
	cycle(2)
	var active bool
	if err := pool.QueryRow(ctx, `SELECT is_active FROM services WHERE name = 'orders'`).Scan(&active); err != nil || active {
		t.Fatalf("a manual deactivation was undone by the poller (active %v, %v)", active, err)
	}
	eventually(t, "B serves no route", func() bool { return other.tables.Current().Len() == 0 })
}

// assertAudit checks the poller's last write: its audit row and the service's deactivated_by ("" = NULL).
func assertAudit(t *testing.T, pool *pgxpool.Pool, action, deactivatedBy string) {
	t.Helper()
	var actor, by string
	err := pool.QueryRow(context.Background(), `SELECT a.actor, coalesce(s.deactivated_by, '')
		FROM audit_log a, services s WHERE a.action = $1 AND s.name = 'orders' ORDER BY a.at DESC LIMIT 1`, action).Scan(&actor, &by)
	if err != nil || actor != catalog.HealthActor || by != deactivatedBy {
		t.Fatalf("%s: actor %q, deactivated_by %q, %v", action, actor, by, err)
	}
}
