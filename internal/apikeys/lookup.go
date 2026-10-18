package apikeys

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/redis/go-redis/v9"

	"github.com/deivi/api-gateway/internal/config"
)

// lastUsedTimeout bounds the background last_used_at write (CA-09.5).
const lastUsedTimeout = 2 * time.Second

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

// Touch records a successful use without making the request wait (CA-09.5); the write has its own
// 2 s deadline and survives the request ending.
func (s *Store) Touch(ctx context.Context, id string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), lastUsedTimeout)
	go func() {
		defer cancel()
		if _, err := s.DB.Exec(ctx, `UPDATE api_keys SET last_used_at = $2 WHERE id = $1`, id, s.Now()); err != nil {
			s.Log.Warn("apikeys: last_used_at not updated", "api_key_id", id, "error", err)
		}
	}()
}
