package redisx

import (
	"context"
	"log/slog"
	"time"

	"github.com/redis/go-redis/v9"
)

// HotTimeout bounds each Redis operation of the request path; past it the gateway goes on without
// Redis (RN-03, 03-arquitectura §11).
const HotTimeout = 50 * time.Millisecond

const (
	reconnectFirst   = 100 * time.Millisecond
	reconnectLongest = 2 * time.Second
)

// New returns a client whose dial, read, write and pool wait each give up after HotTimeout, with no
// retries: a slow or dead Redis costs a request at most a few tens of milliseconds. It connects lazily.
func New(addr, password string) *redis.Client {
	return redis.NewClient(&redis.Options{
		Addr:                  addr,
		Password:              password,
		DialTimeout:           HotTimeout,
		DialerRetries:         1,
		ReadTimeout:           HotTimeout,
		WriteTimeout:          HotTimeout,
		PoolTimeout:           HotTimeout,
		MaxRetries:            -1,
		ContextTimeoutEnabled: true,
	})
}

// Connect pings once; on failure it logs ERROR and returns false so the caller starts degraded (CA-26.2).
func Connect(ctx context.Context, c *redis.Client, log *slog.Logger) bool {
	if err := c.Ping(ctx).Err(); err != nil {
		log.Error("redis unavailable, starting without it; retrying in the background", "addr", c.Options().Addr, "error", err)
		return false
	}
	return true
}

// Reconnect pings with backoff until Redis answers or ctx ends. The client reconnects on its own on the
// next command; this only reports when Redis is back (S-08).
func Reconnect(ctx context.Context, c *redis.Client, log *slog.Logger) {
	wait := reconnectFirst
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		if c.Ping(ctx).Err() == nil {
			log.Info("redis connected", "addr", c.Options().Addr)
			return
		}
		wait = min(2*wait, reconnectLongest)
	}
}
