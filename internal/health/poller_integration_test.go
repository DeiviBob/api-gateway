//go:build integration

package health

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/deivi/api-gateway/internal/catalog"
	"github.com/deivi/api-gateway/internal/platform/db/dbtest"
	"github.com/deivi/api-gateway/internal/platform/redisx/redistest"
)

// counting counts the checks one poller sends.
type counting struct{ n atomic.Int64 }

func (c *counting) RoundTrip(r *http.Request) (*http.Response, error) {
	c.n.Add(1)
	return http.DefaultTransport.RoundTrip(r)
}

func integrationPoller(pool *pgxpool.Pool, rdb *redis.Client, c *counting) *Poller {
	return &Poller{
		Targets: func(ctx context.Context) ([]catalog.HealthTarget, error) { return catalog.HealthTargets(ctx, pool) },
		States:  NewStore(rdb),
		Notify: func(ctx context.Context) error {
			_, err := pool.Exec(ctx, `SELECT pg_notify('gateway_health', '')`)
			return err
		},
		Client:   &http.Client{Transport: c, Timeout: time.Second},
		Log:      slog.New(slog.NewTextHandler(io.Discard, nil)),
		Interval: 100 * time.Millisecond,
		LockTTL:  400 * time.Millisecond,
	}
}

func TestCA_15_5_TwoPollersOneLock(t *testing.T) {
	pool := dbtest.Start(t)
	rdb := redis.NewClient(&redis.Options{Addr: redistest.Start(t)})
	t.Cleanup(func() { _ = rdb.Close() })
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) }))
	t.Cleanup(up.Close)
	off := false
	ctx := context.Background()
	if _, err := catalog.NewRegistry(pool, 1<<20).Register(ctx, catalog.RegisterInput{
		Name: "orders", UpstreamURL: up.URL, AutoDiscover: &off,
	}, "admin", "r"); err != nil {
		t.Fatal(err)
	}

	var ca, cb counting
	actx, stopA := context.WithCancel(ctx)
	aDone := make(chan struct{})
	go func() { integrationPoller(pool, rdb, &ca).Run(actx); close(aDone) }()
	time.Sleep(50 * time.Millisecond) // A takes the lock first
	bctx, stopB := context.WithCancel(ctx)
	defer stopB()
	go integrationPoller(pool, rdb, &cb).Run(bctx)

	time.Sleep(600 * time.Millisecond)
	if ca.n.Load() < 3 || cb.n.Load() != 0 {
		t.Fatalf("checks: A %d, B %d; only A should run", ca.n.Load(), cb.n.Load())
	}
	stopA()
	<-aDone // Run returns once its cycle stopped
	stoppedAt := ca.n.Load()
	deadline := time.Now().Add(2 * time.Second)
	for cb.n.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if cb.n.Load() == 0 {
		t.Fatal("B never took the lock after A stopped")
	}
	if ca.n.Load() != stoppedAt {
		t.Fatal("A kept checking after it stopped")
	}
	states, err := NewStore(rdb).Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if s := states[up.URL]; s.Fails < 4 || s.Healthy {
		t.Fatalf("shared state %+v: the count must carry over from A to B", s)
	}
}
