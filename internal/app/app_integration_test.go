//go:build integration

package app

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/deivi/api-gateway/internal/obs"
	"github.com/deivi/api-gateway/internal/platform/db"
	"github.com/deivi/api-gateway/internal/platform/db/dbtest"
)

// With a real database the start runs to the end: migrations, table, then the public server,
// which answers 404 with no routes registered; cancelling the context stops Run cleanly (CA-26.1).
func TestCA_26_1_StartsInOrderAndStops(t *testing.T) {
	pool := dbtest.Start(t)
	cfg, public := testConfig(t, pool.Config().ConnString())
	admin := freeAddr(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	logs := &syncBuffer{}
	go func() { done <- run(ctx, cfg, obs.NewLogger(logs), options{adminAddr: admin}) }()

	waitStatus(t, "http://"+public+"/anything", http.StatusNotFound)
	if got, err := get(t, "http://"+admin+"/readyz"); err != nil || got != http.StatusOK {
		t.Errorf("GET /readyz after start-up = %d, %v; want 200", got, err)
	}

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("run() after cancel = %v, want nil", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("run() did not stop after cancel")
	}
	// CA-28.6: start and shutdown leave their lines, in order.
	out := logs.String()
	started, stopping, stopped := strings.Index(out, `"msg":"gateway started"`), strings.Index(out, `"msg":"gateway shutting down"`), strings.Index(out, `"msg":"gateway stopped"`)
	if started < 0 || stopping < started || stopped < stopping {
		t.Errorf("lifecycle lines missing or out of order: %s", out)
	}
}

// While another session locks routes, the table cannot load: the admin probes answer, /readyz says 503
// and the public port stays closed; once the lock goes, the public server opens (CA-25.1).
func TestCA_25_1_PublicPortOpensOnlyAfterTheTable(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Start(t)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "LOCK TABLE routes IN ACCESS EXCLUSIVE MODE"); err != nil {
		t.Fatal(err)
	}
	cfg, public := testConfig(t, pool.Config().ConnString())
	admin := freeAddr(t)
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- run(runCtx, cfg, obs.NewLogger(io.Discard), options{adminAddr: admin}) }()

	waitStatus(t, "http://"+admin+"/healthz", http.StatusOK)
	waitLockedQuery(t, pool)
	if got, err := get(t, "http://"+admin+"/readyz"); err != nil || got != http.StatusServiceUnavailable {
		t.Errorf("GET /readyz with the table locked = %d, %v; want 503", got, err)
	}
	assertStarting(t, done, public)

	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	waitStatus(t, "http://"+public+"/anything", http.StatusNotFound)
}

// waitLockedQuery waits until some session is blocked on a lock: run reached the table load.
func waitLockedQuery(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		var n int
		if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM pg_stat_activity WHERE wait_event_type = 'Lock'").Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n > 0 {
			return
		}
	}
	t.Fatal("run never reached the locked routes table")
}

// The start migrates the database itself: on one with no tables it still loads and serves (CA-26.1).
func TestCA_26_1_StartMigratesAnEmptyDatabase(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Start(t)
	dsn := pool.Config().ConnString()
	if err := db.MigrateDown(ctx, dsn); err != nil {
		t.Fatal(err)
	}
	cfg, public := testConfig(t, dsn)
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	admin := freeAddr(t)
	go func() { _ = run(runCtx, cfg, obs.NewLogger(io.Discard), options{adminAddr: admin}) }()

	waitStatus(t, "http://"+public+"/anything", http.StatusNotFound)
	var n int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM config_state").Scan(&n); err != nil || n != 1 {
		t.Errorf("config_state rows = %d, %v; want 1", n, err)
	}
}

// A table that cannot load ends the start with errTable and the public port never opens (CA-26.1).
func TestCA_26_1_TableLoadFailureEndsStart(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Start(t)
	// The migrations are already applied, so nothing recreates it; LoadActive fails like on a broken schema.
	if _, err := pool.Exec(ctx, "ALTER TABLE routes RENAME TO routes_gone"); err != nil {
		t.Fatal(err)
	}
	cfg, public := testConfig(t, pool.Config().ConnString())
	done := make(chan error, 1)
	admin := freeAddr(t)
	go func() { done <- run(ctx, cfg, obs.NewLogger(io.Discard), options{adminAddr: admin}) }()

	select {
	case err := <-done:
		if !errors.Is(err, errTable) {
			t.Fatalf("run() = %v, want errTable", err)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("run() went on without a route table")
	}
	if c, err := new(net.Dialer).DialContext(ctx, "tcp", public); err == nil {
		_ = c.Close()
		t.Error("public port open after the table failed")
	}
}

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string { s.mu.Lock(); defer s.mu.Unlock(); return s.b.String() }

// With Redis down the process starts, logs ERROR and is ready; once Redis comes up it connects
// (CA-26.2, CA-32.4).
func TestCA_26_2_StartsWithoutRedisAndConnectsLater(t *testing.T) {
	pool := dbtest.Start(t)
	cfg, public := testConfig(t, pool.Config().ConnString())
	admin := freeAddr(t)
	var logs syncBuffer
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = run(ctx, cfg, obs.NewLogger(&logs), options{adminAddr: admin}) }()

	waitStatus(t, "http://"+public+"/anything", http.StatusNotFound)
	if got, err := get(t, "http://"+admin+"/readyz"); err != nil || got != http.StatusOK {
		t.Errorf("GET /readyz with Redis down = %d, %v; want 200", got, err)
	}
	if !strings.Contains(logs.String(), `"level":"ERROR","msg":"redis unavailable`) {
		t.Errorf("no ERROR about Redis: %s", logs.String())
	}

	m := miniredis.NewMiniRedis()
	if err := m.StartAddr(cfg.RedisAddr); err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	deadline := time.Now().Add(10 * time.Second)
	for !strings.Contains(logs.String(), `"msg":"redis connected"`) {
		if time.Now().After(deadline) {
			t.Fatalf("never connected to Redis: %s", logs.String())
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// B-31: pool_max_conns in POSTGRES_DSN is for pgxpool, not a Postgres setting. The start migrates anyway,
// serves a request with an API key, and the pool keeps its own size (12), not the 1 of the DSN (H-41, H-63).
func TestB_31_DSNWithPoolParamsStarts(t *testing.T) {
	pool := dbtest.Start(t)
	key := apiKeyRoute(t, pool)
	cfg, public := testConfig(t, pool.Config().ConnString()+"&pool_max_conns=1&pool_min_conns=1")
	admin := freeAddr(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- run(ctx, cfg, obs.NewLogger(io.Discard), options{adminAddr: admin}) }()

	deadline := time.Now().Add(10 * time.Second)
	for got, _ := get(t, "http://"+public+"/orders?api_key="+key.Key); got != http.StatusOK; got, _ = get(t, "http://"+public+"/orders?api_key="+key.Key) {
		select {
		case err := <-done:
			t.Fatalf("run() = %v, want it serving", err)
		default:
		}
		if time.Now().After(deadline) {
			t.Fatalf("GET /orders with an API key = %d, want 200", got)
		}
		time.Sleep(50 * time.Millisecond)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+admin+"/metrics", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+cfg.AdminToken)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(resp.Body)
	if !strings.Contains(string(body), "\ngateway_db_pool_max_conns 12\n") {
		t.Errorf("pool size not 12:\n%s", body)
	}
}
