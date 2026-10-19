package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/deivi/api-gateway/internal/admin"
	"github.com/deivi/api-gateway/internal/apikeys"
	"github.com/deivi/api-gateway/internal/audit"
	"github.com/deivi/api-gateway/internal/auth"
	"github.com/deivi/api-gateway/internal/catalog"
	"github.com/deivi/api-gateway/internal/config"
	"github.com/deivi/api-gateway/internal/gateway"
	"github.com/deivi/api-gateway/internal/health"
	"github.com/deivi/api-gateway/internal/obs"
	"github.com/deivi/api-gateway/internal/platform/db"
	"github.com/deivi/api-gateway/internal/platform/redisx"
	"github.com/deivi/api-gateway/internal/ratelimit"
	"github.com/deivi/api-gateway/internal/resilience"
	"github.com/deivi/api-gateway/internal/routing"
)

// Start-up failures; each one ends the process with a non-zero code (CA-26.1).
var (
	errDatabase   = errors.New("database unavailable")
	errMigrations = errors.New("migrations failed")
	errTable      = errors.New("route table not loaded")
)

const (
	// dbStartTimeout bounds the first ping, so a database that never answers ends the start.
	dbStartTimeout = 10 * time.Second
	// reloadTimeout bounds a reload triggered by a notice.
	reloadTimeout = 5 * time.Second
	// traceFlushTimeout bounds sending the pending spans on exit.
	traceFlushTimeout = 5 * time.Second
)

// Run starts the gateway in the D-16 order — admin server → database → migrations → Redis → route table →
// public server — and blocks until ctx ends (nil) or a step or a server fails (error).
func Run(ctx context.Context, cfg config.Config, log *slog.Logger) error {
	return run(ctx, cfg, log, options{adminAddr: fmt.Sprintf(":%d", config.AdminPort)})
}

// options are what tests change: where admin listens, and a shorter grace (S-01).
type options struct {
	adminAddr string
	grace     time.Duration // 0 = config.ShutdownGrace
}

func run(ctx context.Context, cfg config.Config, log *slog.Logger, o options) (err error) {
	adminAddr, grace := o.adminAddr, cmp.Or(o.grace, config.ShutdownGrace)
	// Registered first, so it runs after every other deferred close; a failure is logged by the caller.
	defer func() {
		if err == nil {
			log.Info("gateway stopped")
		}
	}()
	// pgxpool connects lazily, so the admin server can hold the pool before the database answers;
	// nothing uses it until the table loads (/readyz and the API answer 503 before that).
	pc, err := poolConfig(cfg.PostgresDSN)
	if err != nil {
		return fmt.Errorf("%w: %w", errDatabase, err)
	}
	pool, err := pgxpool.NewWithConfig(ctx, pc)
	if err != nil {
		return fmt.Errorf("%w: %w", errDatabase, err)
	}
	defer pool.Close()
	tables := routing.NewReloader(func(ctx context.Context) (int64, []catalog.Route, error) {
		return catalog.LoadActive(ctx, pool)
	})

	// Like the pool, the Redis client connects lazily; it is pinged after the migrations (CA-26.1).
	rdb := redisx.New(cfg.RedisAddr, cfg.RedisPass)
	defer func() { _ = rdb.Close() }()
	keys := apikeys.NewStore(pool, rdb, log)
	metrics := newMetrics(tables)
	metrics.WatchPool(func() obs.PoolStat {
		s := pool.Stat()
		return obs.PoolStat{Acquired: s.AcquiredConns(), Idle: s.IdleConns(), Max: s.MaxConns(), EmptyAcquires: s.EmptyAcquireCount()}
	})

	registry := catalog.NewRegistry(pool, cfg.MaxBodyBytes)
	errc := make(chan error, 2)
	var draining atomic.Bool
	adminSrv, err := serve(ctx, adminAddr, adminServer(admin.NewHandler(admin.Deps{
		Tokens:       admin.Tokens{Admin: cfg.AdminToken, Readonly: cfg.AdminReadonlyToken, Register: cfg.RegisterToken},
		Registry:     registry,
		APIKeys:      keys,
		Tables:       tables,
		DB:           pool,
		Metrics:      metrics.Handler(),
		Audit:        audit.NewStore(pool),
		ShuttingDown: &draining,
		MaxBodyBytes: cfg.MaxBodyBytes,
		Log:          log,
	})), errc)
	if err != nil {
		return err
	}
	// The deferred steps run in reverse: public drain → health and table followers → poller → traces → admin → pools (RN-19).
	defer shutdownAdmin(ctx, adminSrv)

	pingCtx, cancel := context.WithTimeout(ctx, dbStartTimeout)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		return fmt.Errorf("%w: %w", errDatabase, err)
	}
	if err := db.Migrate(ctx, cfg.PostgresDSN); err != nil {
		return fmt.Errorf("%w: %w", errMigrations, err)
	}
	// Redis is optional at start: without it the gateway runs degraded and reconnects (CA-26.2, S-08).
	// The background loops outlive the signal: each stops in its deferred step, after the public drain (RN-19).
	bg, stopBG := context.WithCancel(context.WithoutCancel(ctx))
	defer stopBG()
	if !redisx.Connect(ctx, rdb, log) {
		go redisx.Reconnect(bg, rdb, log)
	}
	// The health poller runs in one gateway at a time (lock in Redis); it stops before the pools close.
	pollerDone := make(chan struct{})
	go func() { defer close(pollerDone); newPoller(pool, rdb, registry, log).Run(bg) }()
	defer func() { stopBG(); <-pollerDone }()
	// API key uses are written in batches; the last batch goes out after the public drain, before the pool closes.
	touchesDone := make(chan struct{})
	go func() { defer close(touchesDone); keys.RunTouches(bg) }()
	defer func() { stopBG(); <-touchesDone }()
	if err := tables.Reload(ctx); err != nil {
		return fmt.Errorf("%w: %w", errTable, err)
	}
	// From here the table follows the writes of every instance (CA-25.4, CA-25.5), and the balancing the poller's verdicts.
	defer propagate(bg, pool, tables, log)()
	snapshot := &health.Snapshot{}
	defer watchHealth(bg, pool, health.NewStore(rdb), snapshot, log)()
	tracing, stopTracing := obs.NewTracing(cfg.OTLPEndpoint, cfg.TraceSampleRatio)
	defer func() { // flush the last spans; a collector that is down must not hold the exit
		flushCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), traceFlushTimeout)
		defer cancel()
		if err := stopTracing(flushCtx); err != nil {
			log.Warn("traces not flushed", "error", err)
		}
	}()

	pipeline := gateway.Options{
		TrustedProxies: cfg.TrustedProxies, CORSOrigins: cfg.CORSOrigins, CORSAllowHeaders: cfg.CORSAllowHeaders, MaxBodyBytes: cfg.MaxBodyBytes,
		Auth: authProviders(cfg, keys, log), Metrics: metrics, RateLimiter: ratelimit.New(rdb),
		RequestDeadline: cfg.RequestDeadline,
		Ejector:         resilience.NewEjector(time.Now),
		Budgets:         resilience.NewBudgets(time.Now),
		Breakers:        resilience.NewBreakers(time.Now),
		Health:          snapshot,
		Hijacked:        gateway.NewHijacked(),
		Tracing:         tracing,
	}
	metrics.Watch(gateway.Sources(tables, pipeline))
	publicSrv, err := serve(ctx, fmt.Sprintf(":%d", cfg.Port), publicServer(gateway.NewHandler(tables, pipeline, log)), errc)
	if err != nil {
		return err
	}
	defer drain(ctx, publicSrv, pipeline.Hijacked, &draining, grace, log)
	log.Info("gateway started", "port", cfg.Port, "admin_addr", adminAddr, "config_version", tables.Current().Version)

	select {
	case <-ctx.Done(): // SIGTERM or SIGINT (cmd/gateway)
		return nil
	case err := <-errc:
		return err
	}
}

// poolConfig sizes the pool explicitly (H-41): the query connections plus the two that LISTEN keeps,
// whatever pool_max_conns the DSN brings.
func poolConfig(dsn string) (*pgxpool.Config, error) {
	pc, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, err
	}
	pc.MaxConns = config.PostgresQueryConns + config.PostgresListenConns
	pc.MinConns = min(pc.MinConns, pc.MaxConns) // a larger pool_min_conns would fail the start without a clear error (H-66)
	return pc, nil
}

// newPoller checks the services of the catalog and shares what it finds through Redis and a notice.
func newPoller(pool *pgxpool.Pool, rdb *redis.Client, svc health.Services, log *slog.Logger) *health.Poller {
	return &health.Poller{
		Targets: func(ctx context.Context) ([]catalog.HealthTarget, error) { return catalog.HealthTargets(ctx, pool) },
		States:  health.NewStore(rdb),
		Notify: func(ctx context.Context) error {
			_, err := pool.Exec(ctx, `SELECT pg_notify($1, '')`, healthChannel)
			return err
		},
		Apply: health.Apply(svc, log),
		Log:   log,
	}
}

// newMetrics reports the loaded table at scrape time: gateway_config_version tells whether the
// instances are in step (CA-29.6, D-06).
func newMetrics(tables *routing.Reloader) *obs.Metrics {
	return obs.NewMetrics(func() (int64, int) {
		if t := tables.Current(); t != nil {
			return t.Version, t.Len()
		}
		return 0, 0
	})
}

// authProviders is the registry of the public pipeline. config guarantees either JWT_JWKS_URL (which
// wins) or JWT_SECRET (CA-27.4).
func authProviders(cfg config.Config, keys auth.KeyLookup, log *slog.Logger) *auth.Registry {
	jwtCfg := auth.JWTConfig{Secret: cfg.JWTSecret, Issuer: cfg.JWTIssuer, Audience: cfg.JWTAudience}
	if cfg.JWTJWKSURL != "" {
		jwtCfg.Keys = auth.NewJWKS(auth.JWKSConfig{URL: cfg.JWTJWKSURL, Log: log})
	}
	reg := auth.NewRegistry()
	reg.Register(auth.JWT, auth.NewJWT(jwtCfg))
	reg.Register(auth.APIKey, auth.NewAPIKey(keys, time.Now))
	return reg
}

// serve listens on addr right away, so a busy port fails the start, and reports a later failure on errc.
// srv.Addr is set to the address it listens on.
func serve(ctx context.Context, addr string, srv *http.Server, errc chan<- error) (*http.Server, error) {
	ln, err := new(net.ListenConfig).Listen(ctx, "tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("listen %s: %w", addr, err)
	}
	srv.Addr = ln.Addr().String()
	go func() {
		if err := srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
			errc <- fmt.Errorf("serve %s: %w", addr, err)
		}
	}()
	return srv, nil
}
