package ratelimit

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func newLimiter(t *testing.T) (*Limiter, *miniredis.Miniredis) {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	return New(rdb), mr
}

var t0 = time.Date(2026, 10, 18, 12, 0, 0, 0, time.UTC)

func at(sec float64) time.Time { return t0.Add(time.Duration(sec * float64(time.Second))) }

func allow(t *testing.T, l *Limiter, now time.Time, limits ...Limit) Decision {
	t.Helper()
	d, err := l.Allow(context.Background(), now, "req", limits...)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestCA_12_1_ExactSlidingWindow(t *testing.T) {
	l, _ := newLimiter(t)
	lim := Limit{Key: RouteKey("r1", "1.2.3.4"), RPM: 60}
	for i := range 60 { // t = 0 s … 59 s
		if d := allow(t, l, at(float64(i)), lim); !d.Allowed {
			t.Fatalf("request %d at %d s denied", i+1, i)
		}
	}
	if d := allow(t, l, at(59.9), lim); d.Allowed {
		t.Fatal("61st request at 59.9 s allowed")
	}
	if d := allow(t, l, at(60.1), lim); !d.Allowed {
		t.Fatal("request at 60.1 s denied: the one at 0 s left the window")
	}
}

func TestCA_12_2_RetryAfterUntilOldestLeaves(t *testing.T) {
	l, _ := newLimiter(t)
	lim := Limit{Key: RouteKey("r1", "c"), RPM: 2}
	allow(t, l, at(0), lim)
	allow(t, l, at(10), lim)
	d := allow(t, l, at(20.5), lim)
	if d.Allowed || d.RetryAfter != 39500*time.Millisecond || d.Remaining != 0 || d.Limit != 2 {
		t.Fatalf("decision %+v", d)
	}
}

func TestCA_12_5_ZeroLimitIsNotApplied(t *testing.T) {
	l, mr := newLimiter(t)
	for range 5 {
		if d := allow(t, l, at(0), Limit{Key: "rl:r:x:c", RPM: 0}); !d.Allowed || d.Limit != 0 {
			t.Fatalf("decision %+v", d)
		}
	}
	if keys := mr.Keys(); len(keys) != 0 {
		t.Fatalf("no limit should not touch Redis, keys %v", keys)
	}
}

func TestCA_12_6_TightestLimitAndBothCounted(t *testing.T) {
	l, mr := newLimiter(t)
	route, consumer := Limit{Key: RouteKey("r1", "u"), RPM: 10}, Limit{Key: ConsumerKey("k1"), RPM: 3}
	d := allow(t, l, at(0), route, consumer)
	if !d.Allowed || d.Limit != 3 || d.Remaining != 2 || d.Reset != time.Minute {
		t.Fatalf("decision %+v", d)
	}
	allow(t, l, at(1), consumer)
	allow(t, l, at(2), route, consumer)
	d = allow(t, l, at(3), route, consumer) // consumer full: the route window must not grow
	if d.Allowed || d.RetryAfter != 57*time.Second {
		t.Fatalf("decision %+v", d)
	}
	if n, _ := mr.ZMembers(route.Key); len(n) != 2 {
		t.Fatalf("route window has %d entries, want 2", len(n))
	}
	if ttl := mr.TTL(route.Key); ttl != time.Minute {
		t.Fatalf("ttl %v", ttl)
	}
}

func TestCA_12_3_TwoLimitersShareTheWindow(t *testing.T) {
	a, mr := newLimiter(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	b := New(rdb)
	lim := Limit{Key: RouteKey("r1", "c"), RPM: 60}
	for i := range 60 {
		l := a
		if i%2 == 1 {
			l = b
		}
		if d := allow(t, l, at(float64(i)/2), lim); !d.Allowed {
			t.Fatalf("request %d denied", i+1)
		}
	}
	if d := allow(t, a, at(40), lim); d.Allowed {
		t.Fatal("61st request allowed")
	}
}

func TestStoreDownIsAnError(t *testing.T) {
	l, mr := newLimiter(t)
	mr.Close()
	if _, err := l.Allow(context.Background(), at(0), "req", Limit{Key: "k", RPM: 1}); err == nil {
		t.Fatal("no error with Redis down")
	}
}
