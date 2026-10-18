//go:build integration

package db_test

import (
	"context"
	"io"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"

	"github.com/deivi/api-gateway/internal/platform/db"
	"github.com/deivi/api-gateway/internal/platform/db/dbtest"
)

func TestListenDeliversNoticesAndReconnects(t *testing.T) {
	pool := dbtest.Start(t)
	ctx, cancel := context.WithCancel(context.Background())
	var connects atomic.Int32
	payloads := make(chan string, 10)
	done := make(chan struct{})
	go func() {
		db.Listen(ctx, pool, "gateway_config", func() { connects.Add(1) }, func(p string) { payloads <- p },
			slog.New(slog.NewTextHandler(io.Discard, nil)))
		close(done)
	}()
	waitFor(t, func() bool { return connects.Load() == 1 })

	notify := func(payload string) {
		t.Helper()
		if _, err := pool.Exec(context.Background(), `SELECT pg_notify('gateway_config', $1)`, payload); err != nil {
			t.Fatal(err)
		}
	}
	expect := func(want string) {
		t.Helper()
		select {
		case got := <-payloads:
			if got != want {
				t.Fatalf("payload = %q, want %q", got, want)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("no notice %q", want)
		}
	}
	notify("7")
	expect("7")

	// The server drops the listening session: Listen connects again and says so, so the caller reloads
	// whatever changed meanwhile (§7.4).
	var killed int
	if err := pool.QueryRow(context.Background(), `SELECT count(pg_terminate_backend(pid)) FROM pg_stat_activity
		WHERE query ILIKE 'listen%'`).Scan(&killed); err != nil || killed != 1 {
		t.Fatalf("terminated %d, %v", killed, err)
	}
	waitFor(t, func() bool { return connects.Load() == 2 })
	notify("8")
	expect("8")

	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Listen did not return after cancel")
	}
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if cond() {
			return
		}
	}
	t.Fatal("condition not met in 10 s")
}
