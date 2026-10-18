package redisx

import (
	"bytes"
	"context"
	"log/slog"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
)

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string { s.mu.Lock(); defer s.mu.Unlock(); return s.b.String() }

func freeAddr(t *testing.T) string {
	t.Helper()
	ln, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	return addr
}

func TestHotPathTimeouts(t *testing.T) {
	o := New("localhost:6379", "pw").Options()
	if HotTimeout != 50*time.Millisecond || o.ReadTimeout != HotTimeout || o.WriteTimeout != HotTimeout ||
		o.DialTimeout != HotTimeout || o.PoolTimeout != HotTimeout || o.MaxRetries != 0 || o.Password != "pw" {
		t.Errorf("options = read %v write %v dial %v pool %v retries %d", o.ReadTimeout, o.WriteTimeout, o.DialTimeout, o.PoolTimeout, o.MaxRetries)
	}
}

// An operation against a Redis that does not answer gives up within the hot-path budget.
func TestOperationBoundedWhenRedisHangs(t *testing.T) {
	ln, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			defer func() { _ = c.Close() }()
		}
	}()
	c := New(ln.Addr().String(), "")
	defer func() { _ = c.Close() }()
	start := time.Now()
	if err := c.Get(context.Background(), "k").Err(); err == nil {
		t.Fatal("no error from a silent Redis")
	}
	if d := time.Since(start); d > 500*time.Millisecond {
		t.Errorf("operation took %v", d)
	}
}

func TestCA_26_2_ConnectRetriesUntilRedisAnswers(t *testing.T) {
	addr := freeAddr(t)
	c := New(addr, "")
	defer func() { _ = c.Close() }()
	var logs syncBuffer
	log := slog.New(slog.NewJSONHandler(&logs, nil))
	if Connect(t.Context(), c, log) {
		t.Fatal("connected to nothing")
	}
	if !strings.Contains(logs.String(), `"level":"ERROR"`) {
		t.Errorf("no ERROR log: %s", logs.String())
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan struct{})
	go func() { Reconnect(ctx, c, log); close(done) }()

	m := miniredis.NewMiniRedis()
	if err := m.StartAddr(addr); err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("did not reconnect")
	}
	if !strings.Contains(logs.String(), "redis connected") {
		t.Errorf("no reconnection log: %s", logs.String())
	}
	if err := c.Set(t.Context(), "k", "v", 0).Err(); err != nil {
		t.Errorf("client unusable after reconnect: %v", err)
	}
}

func TestReconnectStopsWithContext(t *testing.T) {
	c := New(freeAddr(t), "")
	defer func() { _ = c.Close() }()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { Reconnect(ctx, c, slog.New(slog.DiscardHandler)); close(done) }()
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Reconnect ignored the context")
	}
}
