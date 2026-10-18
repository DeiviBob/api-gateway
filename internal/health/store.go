package health

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// Redis keys of 03-arquitectura §6.
const (
	instancesKey = "health:instances"
	lockKey      = "lock:health-poller"
)

// Instance is the shared health of one upstream instance (CA-03.6).
type Instance struct {
	Fails     int       `json:"fails"`
	Healthy   bool      `json:"healthy"`
	CheckedAt time.Time `json:"checked_at"`
}

// Store keeps the instances' health and the poller's lock in Redis.
type Store struct{ rdb redis.Cmdable }

// NewStore wraps a Redis client.
func NewStore(rdb redis.Cmdable) *Store { return &Store{rdb: rdb} }

// lockScript renews the lock if token holds it, or takes it if it is free.
var lockScript = redis.NewScript(`
if redis.call('GET', KEYS[1]) == ARGV[1] then
  return redis.call('PEXPIRE', KEYS[1], ARGV[2])
end
if redis.call('SET', KEYS[1], ARGV[1], 'NX', 'PX', ARGV[2]) then
  return 1
end
return 0`)

// Lock reports whether the poller holding token may run this cycle: it renews its own lock or takes
// a free one, for ttl (CA-15.5).
func (s *Store) Lock(ctx context.Context, token string, ttl time.Duration) (bool, error) {
	n, err := lockScript.Run(ctx, s.rdb, []string{lockKey}, token, ttl.Milliseconds()).Int()
	if err != nil {
		return false, fmt.Errorf("health: lock: %w", err)
	}
	return n == 1, nil
}

// Load reads every instance's health; an unreadable entry is skipped (it reads as healthy, S-09).
func (s *Store) Load(ctx context.Context) (map[string]Instance, error) {
	raw, err := s.rdb.HGetAll(ctx, instancesKey).Result()
	if err != nil {
		return nil, fmt.Errorf("health: load: %w", err)
	}
	out := make(map[string]Instance, len(raw))
	for url, v := range raw {
		var in Instance
		if json.Unmarshal([]byte(v), &in) == nil {
			out[url] = in
		}
	}
	return out, nil
}

// Save writes the given instances, leaving the others as they are.
func (s *Store) Save(ctx context.Context, states map[string]Instance) error {
	if len(states) == 0 {
		return nil
	}
	fields := make([]any, 0, 2*len(states))
	for url, in := range states {
		b, err := json.Marshal(in)
		if err != nil {
			return fmt.Errorf("health: encode %s: %w", url, err)
		}
		fields = append(fields, url, b)
	}
	if err := s.rdb.HSet(ctx, instancesKey, fields...).Err(); err != nil {
		return fmt.Errorf("health: save: %w", err)
	}
	return nil
}
