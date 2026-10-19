//go:build integration

package app

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/deivi/api-gateway/internal/apikeys"
	"github.com/deivi/api-gateway/internal/catalog"
	"github.com/deivi/api-gateway/internal/obs"
	"github.com/deivi/api-gateway/internal/platform/db/dbtest"
)

// T-82 (H-63): the gateway writes last_used_at by itself (RunTouches is wired) and the last batch reaches
// the database on shutdown, before the pool closes (CA-09.5).
func TestCA_09_5_LastUsedWrittenOnShutdown(t *testing.T) {
	pool := dbtest.Start(t)
	ctx := context.Background()
	key := apiKeyRoute(t, pool)

	cfg, public := testConfig(t, pool.Config().ConnString())
	runCtx, cancel := context.WithCancel(ctx)
	done := make(chan error, 1)
	go func() { done <- run(runCtx, cfg, obs.NewLogger(io.Discard), options{adminAddr: freeAddr(t)}) }()
	waitStatus(t, "http://"+public+"/orders?api_key="+key.Key, http.StatusOK)
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("run did not stop")
	}
	var used *time.Time
	if err := pool.QueryRow(ctx, `SELECT last_used_at FROM api_keys WHERE id = $1`, key.ID).Scan(&used); err != nil || used == nil {
		t.Errorf("last_used_at = %v, %v; want the use written on shutdown", used, err)
	}
}

// apiKeyRoute registers /orders, protected by API key, in front of a fake upstream that answers 200,
// and returns a new key for it.
func apiKeyRoute(t *testing.T, pool *pgxpool.Pool) apikeys.Created {
	t.Helper()
	ctx := context.Background()
	up := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	t.Cleanup(up.Close)
	reg := catalog.NewRegistry(pool, 1<<20)
	off := false
	if _, err := reg.Register(ctx, catalog.RegisterInput{Name: "orders", UpstreamURL: up.URL, AutoDiscover: &off}, "admin", "r"); err != nil {
		t.Fatal(err)
	}
	in := catalog.NewRouteInput()
	in.ServiceName, in.PathPattern, in.AuthType = "orders", "/orders", catalog.AuthAPIKey
	if _, _, err := reg.CreateRoute(ctx, in, "admin", "r"); err != nil {
		t.Fatal(err)
	}
	key, err := apikeys.NewStore(pool, nil, obs.NewLogger(io.Discard)).Create(ctx, apikeys.CreateInput{Name: "client"}, "admin", "r")
	if err != nil {
		t.Fatal(err)
	}
	return key
}
