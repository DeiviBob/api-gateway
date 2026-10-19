package app

import (
	"context"
	"log/slog"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/deivi/api-gateway/internal/config"
	"github.com/deivi/api-gateway/internal/gateway"
)

// adminShutdownTimeout bounds closing the admin server once the public one is drained.
const adminShutdownTimeout = 5 * time.Second

// publicServer has the timeouts of CA-26.7 and the header limit of CA-07.5. WebSocket is exempt from the
// write timeout: net/http clears the deadlines when a connection is hijacked (RN-26).
func publicServer(h http.Handler) *http.Server {
	return &http.Server{
		Handler:        h,
		ReadTimeout:    config.PublicReadTimeout,
		WriteTimeout:   config.PublicWriteTimeout,
		IdleTimeout:    config.PublicIdleTimeout,
		MaxHeaderBytes: config.PublicMaxHeaderBytes,
	}
}

// adminServer reads a request in at most 5 s (CA-26.7).
func adminServer(h http.Handler) *http.Server {
	return &http.Server{Handler: h, ReadTimeout: config.AdminReadTimeout}
}

// drain is the first step of the shutdown (RN-19): /readyz turns 503, the public listener closes (new
// connections are refused) and the running requests get grace to finish (CA-26.5). What is still running
// when it ends is cut (CA-26.6), and so are the hijacked connections, which Shutdown does not wait for:
// they get what is left of the grace.
func drain(ctx context.Context, public *http.Server, hijacked *gateway.Hijacked, draining *atomic.Bool, grace time.Duration, log *slog.Logger) {
	draining.Store(true)
	log.Info("gateway shutting down", "grace", grace.String())
	// ctx is already cancelled by the signal; the grace is a deadline of its own.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), grace)
	defer cancel()
	if err := public.Shutdown(ctx); err != nil {
		log.Warn("shutdown grace over, cutting the requests still running")
		_ = public.Close()
	}
	// ponytail: polls like http.Server.Shutdown does for idle connections, instead of a notification from Hijacked.
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	for hijacked.Len() > 0 && ctx.Err() == nil {
		select {
		case <-tick.C:
		case <-ctx.Done():
		}
	}
	if n := hijacked.Len(); n > 0 {
		log.Warn("shutdown grace over, closing hijacked connections", "connections", n)
	}
	hijacked.CloseAll()
}

// shutdownAdmin closes the admin server last among the servers, so the probes answer during the drain.
func shutdownAdmin(ctx context.Context, srv *http.Server) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), adminShutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		_ = srv.Close()
	}
}
