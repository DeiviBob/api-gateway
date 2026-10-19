package apikeys

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/redis/go-redis/v9"

	"github.com/deivi/api-gateway/internal/config"
)

// lastUsedTimeout bounds the background last_used_at write (CA-09.5).
const lastUsedTimeout = 2 * time.Second

// lookupTimeout bounds the database lookup of a key, which runs on the request: with Redis down every key
// goes there, and a slow database must not hold requests and pool connections without limit (H-64).
const lookupTimeout = time.Second

// Record is what the gateway needs to judge a key; Found false is cached too (CA-09.3).
type Record struct {
	Found        bool       `json:"found"`
	ID           string     `json:"id,omitempty"`
	Name         string     `json:"name,omitempty"`
	ServiceID    string     `json:"service_id,omitempty"` // "" = valid for every service (CA-09.9)
	Scopes       []string   `json:"scopes,omitempty"`
	RateLimitRPM int        `json:"rate_limit_rpm,omitempty"`
	IsActive     bool       `json:"is_active,omitempty"`
	ExpiresAt    *time.Time `json:"expires_at,omitempty"`
}

// Lookup finds a key by hash: Redis first, then the database, and caches what it found, misses included,
// for 60 s. A failing Redis is skipped (RN-03, CA-09.4); a failing database is an error.
func (s *Store) Lookup(ctx context.Context, hash string) (Record, error) {
	cacheKey := CacheKey(hash)
	raw, err := s.Cache.Get(ctx, cacheKey).Bytes()
	var rec Record
	switch {
	case err == nil && json.Unmarshal(raw, &rec) == nil:
		s.cacheResult(nil)
		return rec, nil
	case err != nil && !errors.Is(err, redis.Nil):
		s.cacheResult(err)
	}
	rec, err = s.load(ctx, hash)
	if err != nil {
		return Record{}, err
	}
	if b, err := json.Marshal(rec); err == nil {
		s.cacheResult(s.Cache.Set(ctx, cacheKey, b, config.APIKeyCacheTTL).Err())
	}
	return rec, nil
}

func (s *Store) load(ctx context.Context, hash string) (Record, error) {
	ctx, cancel := context.WithTimeout(ctx, lookupTimeout)
	defer cancel()
	rec := Record{Found: true}
	err := s.DB.QueryRow(ctx, `SELECT id, name, coalesce(service_id::text, ''), scopes, rate_limit_rpm, is_active, expires_at
		FROM api_keys WHERE key_hash = $1`, hash).
		Scan(&rec.ID, &rec.Name, &rec.ServiceID, &rec.Scopes, &rec.RateLimitRPM, &rec.IsActive, &rec.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Record{}, nil
	}
	if err != nil {
		return Record{}, fmt.Errorf("apikeys: lookup: %w", err)
	}
	return rec, nil
}

// cacheResult logs the transitions of Redis: ERROR when it starts failing, INFO when it answers again.
func (s *Store) cacheResult(err error) {
	switch {
	case err != nil && !s.cacheDown.Swap(true):
		s.Log.Error("apikeys: Redis unavailable, validating keys against the database", "error", err)
	case err == nil && s.cacheDown.Swap(false):
		s.Log.Info("apikeys: Redis available again")
	}
}

// Touch records a successful use without making the request wait (CA-09.5): RunTouches writes it later,
// with the other uses of its interval. Only valid keys get here, so the map holds at most one entry per key.
func (s *Store) Touch(_ context.Context, id string) {
	now := s.Now()
	s.usedMu.Lock()
	if s.used == nil {
		s.used = map[string]time.Time{}
	}
	s.used[id] = now
	s.usedMu.Unlock()
}

// RunTouches writes the recorded uses every config.LastUsedFlushInterval until ctx ends, and once more
// then, so the last ones survive a shutdown (RN-19). It must stop before the pool closes.
func (s *Store) RunTouches(ctx context.Context) {
	tick := time.NewTicker(config.LastUsedFlushInterval)
	defer tick.Stop()
	for {
		select {
		case <-tick.C:
			s.writeUses(ctx)
		case <-ctx.Done():
			s.writeUses(context.WithoutCancel(ctx))
			return
		}
	}
}

// writeUses is one UPDATE for every key used since the last call, instead of one per request (H-41);
// a failed write is logged and dropped, as last_used_at is informative. An older use never wins.
func (s *Store) writeUses(ctx context.Context) {
	s.usedMu.Lock()
	used := s.used
	s.used = nil
	s.usedMu.Unlock()
	if len(used) == 0 {
		return
	}
	// Sorted, so concurrent instances lock the rows in the same order and cannot deadlock (H-64).
	ids := slices.Sorted(maps.Keys(used))
	ats := make([]time.Time, len(ids))
	for i, id := range ids {
		ats[i] = used[id]
	}
	ctx, cancel := context.WithTimeout(ctx, lastUsedTimeout)
	defer cancel()
	if _, err := s.DB.Exec(ctx, `UPDATE api_keys AS k SET last_used_at = u.at
		FROM unnest($1::uuid[], $2::timestamptz[]) AS u(id, at)
		WHERE k.id = u.id AND (k.last_used_at IS NULL OR k.last_used_at < u.at)`, ids, ats); err != nil {
		s.Log.Warn("apikeys: last_used_at not updated", "api_keys", len(ids), "error", err)
	}
}
