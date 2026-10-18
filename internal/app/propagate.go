package app

import (
	"context"
	"log/slog"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/deivi/api-gateway/internal/catalog"
	"github.com/deivi/api-gateway/internal/config"
	"github.com/deivi/api-gateway/internal/health"
	"github.com/deivi/api-gateway/internal/platform/db"
	"github.com/deivi/api-gateway/internal/routing"
)

// NOTIFY channels of 03-arquitectura §7.4: every catalog write, and every round of the health poller.
const (
	configChannel = "gateway_config"
	healthChannel = "gateway_health"
)

// propagate keeps tables in step with the writes of every instance (HU-25): a reload on each notice
// that brings a newer version, a check on every (re)connection of the listener, and the 30 s backup.
// The returned func stops both loops and waits for them.
func propagate(ctx context.Context, pool *pgxpool.Pool, tables *routing.Reloader, log *slog.Logger) (stop func()) {
	ctx, cancel := context.WithCancel(ctx)
	version := func(ctx context.Context) (int64, error) { return catalog.ConfigVersion(ctx, pool) }
	check := func() {
		if err := tables.Check(ctx, version); err != nil {
			log.Error("reload after reconnect failed", "error", err)
		}
	}
	notice := func(payload string) {
		v, err := strconv.ParseInt(payload, 10, 64)
		if err != nil {
			check()
			return
		}
		rctx, cancel := context.WithTimeout(ctx, reloadTimeout)
		defer cancel()
		if err := tables.ReloadIfNewer(rctx, v); err != nil {
			log.Error("reload on notice failed", "version", v, "error", err)
		}
	}
	var wg sync.WaitGroup
	wg.Go(func() { db.Listen(ctx, pool, configChannel, check, notice, log) })
	wg.Go(func() { tables.Poll(ctx, version, log) })
	return func() {
		cancel()
		wg.Wait()
	}
}

// healthRefreshTimeout bounds one copy of health:instances.
const healthRefreshTimeout = 2 * time.Second

// watchHealth keeps snap in step with the poller (D-11): a copy on each gateway_health notice, on every
// (re)connection of the listener and every 30 s. A failed copy keeps the last one (S-09).
func watchHealth(ctx context.Context, pool *pgxpool.Pool, st health.Loader, snap *health.Snapshot, log *slog.Logger) (stop func()) {
	ctx, cancel := context.WithCancel(ctx)
	var down atomic.Bool
	refresh := func() {
		rctx, cancel := context.WithTimeout(ctx, healthRefreshTimeout)
		defer cancel()
		err := snap.Refresh(rctx, st)
		switch {
		case err != nil && ctx.Err() == nil && !down.Swap(true):
			log.Error("health snapshot not refreshed, keeping the last one", "error", err)
		case err == nil && down.Swap(false):
			log.Info("health snapshot refreshed again")
		}
	}
	var wg sync.WaitGroup
	wg.Go(func() { db.Listen(ctx, pool, healthChannel, refresh, func(string) { refresh() }, log) })
	wg.Go(func() {
		tick := time.NewTicker(config.HealthPollInterval)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				refresh()
			}
		}
	})
	return func() {
		cancel()
		wg.Wait()
	}
}
