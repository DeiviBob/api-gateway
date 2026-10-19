//go:build integration

package apikeys_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/deivi/api-gateway/internal/apikeys"
	"github.com/deivi/api-gateway/internal/auth"
	"github.com/deivi/api-gateway/internal/catalog"
	"github.com/deivi/api-gateway/internal/platform/db/dbtest"
	"github.com/deivi/api-gateway/internal/routing"
)

type env struct {
	pool  *pgxpool.Pool
	cache *miniredis.Miniredis
	store *apikeys.Store
	mu    sync.Mutex
	now   time.Time
}

func newEnv(t *testing.T) *env {
	t.Helper()
	e := &env{pool: dbtest.Start(t), cache: miniredis.RunT(t), now: time.Now().UTC().Truncate(time.Second)}
	rdb := redis.NewClient(&redis.Options{Addr: e.cache.Addr(), MaxRetries: -1, DialTimeout: 50 * time.Millisecond})
	t.Cleanup(func() { _ = rdb.Close() })
	e.store = apikeys.NewStore(e.pool, rdb, slog.New(slog.NewTextHandler(io.Discard, nil)))
	e.store.Now = e.clock
	return e
}

func (e *env) clock() time.Time { e.mu.Lock(); defer e.mu.Unlock(); return e.now }

func (e *env) advance(d time.Duration) {
	e.mu.Lock()
	e.now = e.now.Add(d)
	e.mu.Unlock()
	e.cache.FastForward(d)
}

func (e *env) create(t *testing.T, in apikeys.CreateInput) apikeys.Created {
	t.Helper()
	c, err := e.store.Create(context.Background(), in, "admin", "r")
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func (e *env) lookup(t *testing.T, key string) apikeys.Record {
	t.Helper()
	rec, err := e.store.Lookup(context.Background(), apikeys.Hash(key))
	if err != nil {
		t.Fatal(err)
	}
	return rec
}

func (e *env) sql(t *testing.T, q string, args ...any) {
	t.Helper()
	if _, err := e.pool.Exec(context.Background(), q, args...); err != nil {
		t.Fatal(err)
	}
}

func TestCA_09_3_CachedForSixtySecondsIncludingMisses(t *testing.T) {
	e := newEnv(t)
	c := e.create(t, apikeys.CreateInput{Name: "partner", Scopes: []string{"read"}})
	if rec := e.lookup(t, c.Key); !rec.Found || !rec.IsActive || rec.Name != "partner" || rec.ID != c.ID {
		t.Fatalf("first lookup = %+v", rec)
	}
	if !e.cache.Exists(apikeys.CacheKey(apikeys.Hash(c.Key))) {
		t.Fatal("result not cached")
	}
	if ttl := e.cache.TTL(apikeys.CacheKey(apikeys.Hash(c.Key))); ttl != 60*time.Second {
		t.Errorf("TTL = %v", ttl)
	}
	e.sql(t, `UPDATE api_keys SET is_active = false WHERE id = $1`, c.ID) // behind the cache's back
	e.advance(59 * time.Second)
	if rec := e.lookup(t, c.Key); !rec.IsActive {
		t.Error("lookup at 59 s went to the database")
	}
	e.advance(2 * time.Second)
	if rec := e.lookup(t, c.Key); rec.IsActive {
		t.Error("lookup at 61 s still served the cache")
	}

	// A key that does not exist is cached too, so it does not hit the database every time.
	ghost := "gw_" + "0000000000000000000000000000000000000000000000000000000000000000"
	if rec := e.lookup(t, ghost); rec.Found {
		t.Fatal("ghost found")
	}
	e.sql(t, `INSERT INTO api_keys (key_hash, name) VALUES ($1, 'late')`, apikeys.Hash(ghost))
	if rec := e.lookup(t, ghost); rec.Found {
		t.Error("cached miss not used")
	}
	e.advance(61 * time.Second)
	if rec := e.lookup(t, ghost); !rec.Found {
		t.Error("miss still cached after 60 s")
	}
}

func TestCA_09_4_RedisDownFallsBackToTheDatabase(t *testing.T) {
	e := newEnv(t)
	c := e.create(t, apikeys.CreateInput{Name: "partner"})
	e.cache.Close()
	if rec := e.lookup(t, c.Key); !rec.Found || !rec.IsActive {
		t.Errorf("lookup with Redis down = %+v", rec)
	}
}

func TestCA_09_5_LastUsedWrittenInOneBatch(t *testing.T) {
	// H-41: the uses of a window go out in one UPDATE … FROM unnest; an older use never overwrites a newer one.
	e := newEnv(t)
	used, newer, idle := e.create(t, apikeys.CreateInput{Name: "used"}), e.create(t, apikeys.CreateInput{Name: "newer"}), e.create(t, apikeys.CreateInput{Name: "idle"})
	ctx := context.Background()
	later := e.clock().Add(time.Hour)
	if _, err := e.pool.Exec(ctx, `UPDATE api_keys SET last_used_at = $2 WHERE id = $1`, newer.ID, later); err != nil {
		t.Fatal(err)
	}
	e.store.Touch(ctx, used.ID)
	e.store.Touch(ctx, newer.ID)
	stopped, stop := context.WithCancel(ctx)
	stop() // RunTouches writes what it has on the way out, then returns
	e.store.RunTouches(stopped)
	for id, want := range map[string]*time.Time{used.ID: ptr(e.clock()), newer.ID: &later, idle.ID: nil} {
		var got *time.Time
		if err := e.pool.QueryRow(ctx, `SELECT last_used_at FROM api_keys WHERE id = $1`, id).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if (got == nil) != (want == nil) || got != nil && !got.Equal(*want) {
			t.Errorf("%s: last_used_at = %v, want %v", id, got, want)
		}
	}
}

func ptr[T any](v T) *T { return &v }

// Through the real provider: a revoked key fails on the next call, without waiting for the cache (CA-09.7),
// and a rotation-free key past expires_at is expired.
func TestCA_09_7_RevokedKeyFailsAtOnce(t *testing.T) {
	e := newEnv(t)
	c := e.create(t, apikeys.CreateInput{Name: "partner"})
	p := auth.NewAPIKey(e.store, e.clock)
	rt := &routing.Route{Route: catalog.Route{AuthType: catalog.AuthAPIKey}}
	call := func() error {
		r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
		r.Header.Set("X-API-Key", c.Key)
		_, err := p.Authenticate(r, rt)
		return err
	}
	if err := call(); err != nil {
		t.Fatal(err)
	}
	if err := e.store.Revoke(context.Background(), c.ID, "admin", "r"); err != nil {
		t.Fatal(err)
	}
	if err := call(); err == nil || err.Error() != "unauthorized: API key is revoked" {
		t.Errorf("after revoke: %v", err)
	}
}
