package health

import (
	"context"
	"sync/atomic"
)

// Snapshot is this gateway's copy of health:instances, so balancing never waits on Redis (D-11).
// It is refreshed on each gateway_health notice and every 30 s; when Redis fails the last copy stays (S-09).
type Snapshot struct {
	cur atomic.Pointer[map[string]bool]
}

// Healthy reports whether the poller keeps inst in the balancing; with no data it is healthy (S-09).
func (s *Snapshot) Healthy(inst string) bool {
	m := s.cur.Load()
	if m == nil {
		return true
	}
	h, ok := (*m)[inst]
	return !ok || h
}

// Loader reads the shared states; *Store satisfies it.
type Loader interface {
	Load(ctx context.Context) (map[string]Instance, error)
}

// Refresh replaces the copy with what the store holds now; on error the copy stays as it was.
func (s *Snapshot) Refresh(ctx context.Context, st Loader) error {
	states, err := st.Load(ctx)
	if err != nil {
		return err
	}
	m := make(map[string]bool, len(states))
	for inst, in := range states {
		m[inst] = in.Healthy
	}
	s.cur.Store(&m)
	return nil
}
