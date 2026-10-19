package apikeys

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/redis/go-redis/v9"

	"github.com/deivi/api-gateway/internal/platform/db"
)

// Sentinel errors; the admin layer maps them to 400 and 404.
var (
	ErrInvalid  = errors.New("invalid input")
	ErrNotFound = errors.New("api key not found")
)

type invalidError string

func (e invalidError) Error() string        { return string(e) }
func (e invalidError) Is(target error) bool { return target == ErrInvalid }

// DB is satisfied by *pgxpool.Pool.
type DB interface {
	db.Beginner
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// Store keeps API keys in Postgres and their lookups in Redis (RN-12). Now is replaceable in tests.
type Store struct {
	DB    DB
	Cache redis.Cmdable
	Now   func() time.Time
	Log   *slog.Logger

	cacheDown atomic.Bool // Redis failed: a dead Redis logs once instead of on every request

	usedMu sync.Mutex
	used   map[string]time.Time // last use of each key since the last write (RunTouches)
}

// NewStore builds a Store on the real clock.
func NewStore(d DB, cache redis.Cmdable, log *slog.Logger) *Store {
	return &Store{DB: d, Cache: cache, Now: time.Now, Log: log}
}

// Key is an API key as listed: never the key nor its hash (CA-21.3).
type Key struct {
	ID           string     `json:"id"`
	Name         string     `json:"name"`
	ServiceID    *string    `json:"service_id"`
	Scopes       []string   `json:"scopes"`
	RateLimitRPM int        `json:"rate_limit_rpm"`
	IsActive     bool       `json:"is_active"`
	ExpiresAt    *time.Time `json:"expires_at"`
	RotatedFrom  *string    `json:"rotated_from"`
	CreatedAt    time.Time  `json:"created_at"`
	LastUsedAt   *time.Time `json:"last_used_at"`
}

// utc keeps every date in UTC whatever the session time zone (RN-21).
func (k *Key) utc() {
	k.CreatedAt = k.CreatedAt.UTC()
	for _, t := range []*time.Time{k.ExpiresAt, k.LastUsedAt} {
		if t != nil {
			*t = t.UTC()
		}
	}
}

// keyView is the one mapping from columns to Key, as JSON (key_hash left out).
const keyView = `SELECT id, name, service_id, scopes, rate_limit_rpm, is_active, expires_at, rotated_from, created_at, last_used_at FROM api_keys`

// invalidateCache drops the cached lookup of a key whose state changed. A Redis error is logged, not
// returned: the change is committed, and the entry expires within 60 s anyway (03-arquitectura §17).
func (s *Store) invalidateCache(ctx context.Context, hash, id string) {
	if err := s.Cache.Del(ctx, CacheKey(hash)).Err(); err != nil {
		s.Log.Error("apikeys: cache entry not removed; it expires within 60 s", "api_key_id", id, "error", err)
	}
}
