//go:build integration

package app

import (
	"context"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/deivi/api-gateway/internal/obs"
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
	go func() { done <- run(ctx, cfg, obs.NewLogger(io.Discard), admin) }()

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
}
