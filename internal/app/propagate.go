package app

import (
	"context"
	"log/slog"
	"strconv"
	"sync"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/deivi/api-gateway/internal/catalog"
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
