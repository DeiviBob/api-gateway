package routing

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/deivi/api-gateway/internal/catalog"
)

// Loader reads the config version and the active routes; in production it is catalog.LoadActive.
type Loader func(ctx context.Context) (int64, []catalog.Route, error)

// Reloader owns the current table: readers never lock, reloads are serialized.
type Reloader struct {
	load Loader
	mu   sync.Mutex
	cur  atomic.Pointer[Table]
}

// NewReloader returns a Reloader with no table until the first Reload.
func NewReloader(load Loader) *Reloader { return &Reloader{load: load} }

// Reload rebuilds the whole table and swaps it atomically (CA-25.2). A version that is not
// newer than the loaded one is discarded, so a late reload never rolls the table back.
// On error the current table stays.
func (rl *Reloader) Reload(ctx context.Context) error {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	version, routes, err := rl.load(ctx)
	if err != nil {
		return fmt.Errorf("routing: reload: %w", err)
	}
	if cur := rl.cur.Load(); cur != nil && version <= cur.Version {
		return nil
	}
	rl.cur.Store(NewTable(version, routes))
	return nil
}

// Current returns the loaded table, or nil before the first successful Reload.
func (rl *Reloader) Current() *Table { return rl.cur.Load() }
