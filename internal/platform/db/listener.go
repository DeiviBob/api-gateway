package db

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Reconnect backoff of the listener: short, so a dropped session stays well inside the 5 s of RNF-02.
const (
	listenMinBackoff = 100 * time.Millisecond
	listenMaxBackoff = 2 * time.Second
)

// Listen holds a dedicated connection that LISTENs on channel and hands each payload to notify. After
// every connection, the first one included, it calls connected: notices sent while it was down are
// lost, so the caller reloads then (03-arquitectura §7.4). It reconnects with backoff and returns when
// ctx ends.
func Listen(ctx context.Context, pool *pgxpool.Pool, channel string, connected func(), notify func(payload string), log *slog.Logger) {
	backoff := listenMinBackoff
	for {
		ok, err := listenOnce(ctx, pool, channel, connected, notify)
		if ctx.Err() != nil {
			return
		}
		if ok {
			backoff = listenMinBackoff
		}
		log.Warn("listener disconnected, reconnecting", "channel", channel, "in", backoff, "error", err)
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		backoff = min(2*backoff, listenMaxBackoff)
	}
}

// listenOnce runs one connection until it fails; ok says whether it got to LISTEN.
func listenOnce(ctx context.Context, pool *pgxpool.Pool, channel string, connected func(), notify func(string)) (bool, error) {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return false, fmt.Errorf("db: acquire listener: %w", err)
	}
	// A connection that was LISTENing must not go back to the pool, broken or not.
	defer func() { _ = conn.Hijack().Close(context.WithoutCancel(ctx)) }()
	if _, err := conn.Exec(ctx, "LISTEN "+pgx.Identifier{channel}.Sanitize()); err != nil {
		return false, fmt.Errorf("db: listen %s: %w", channel, err)
	}
	connected()
	for {
		n, err := conn.Conn().WaitForNotification(ctx)
		if err != nil {
			return true, fmt.Errorf("db: wait on %s: %w", channel, err)
		}
		notify(n.Payload)
	}
}
