//go:build integration

package ratelimit

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/deivi/api-gateway/internal/platform/redisx/redistest"
)

// Two gateway instances, each with its own client, against one real Redis (CA-12.3).
func TestCA_12_3_TwoInstancesOneRedis(t *testing.T) {
	addr := redistest.Start(t)
	var limiters [2]*Limiter
	for i := range limiters {
		rdb := redis.NewClient(&redis.Options{Addr: addr})
		t.Cleanup(func() { _ = rdb.Close() })
		limiters[i] = New(rdb)
	}
	lim := Limit{Key: RouteKey("r1", "10.0.0.1"), RPM: 60}
	now := time.Now()
	var allowed atomic.Int64
	var wg sync.WaitGroup
	for i := range 61 {
		wg.Go(func() {
			d, err := limiters[i%2].Allow(context.Background(), now.Add(time.Duration(i)*time.Millisecond), "req", lim)
			if err != nil {
				t.Error(err)
			}
			if d.Allowed {
				allowed.Add(1)
			}
		})
	}
	wg.Wait()
	if n := allowed.Load(); n != 60 {
		t.Fatalf("%d of 61 requests allowed, want 60", n)
	}
	d, err := limiters[0].Allow(context.Background(), now.Add(time.Minute+time.Second), "req", lim)
	if err != nil || !d.Allowed {
		t.Fatalf("after the window: %+v %v", d, err)
	}
}
