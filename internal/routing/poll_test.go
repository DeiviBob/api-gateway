package routing

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/deivi/api-gateway/internal/catalog"
)

// stored is a fake catalog: a version that writes raise and a count of full loads.
type stored struct {
	version atomic.Int64
	loads   atomic.Int64
	down    atomic.Bool
}

func (s *stored) load(context.Context) (int64, []catalog.Route, error) {
	s.loads.Add(1)
	return s.version.Load(), nil, nil
}

func (s *stored) current(context.Context) (int64, error) {
	if s.down.Load() {
		return 0, errors.New("db down")
	}
	return s.version.Load(), nil
}

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

func TestCA_25_5_PollReloadsAfter30sWithoutNotice(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := &stored{}
		s.version.Store(1)
		rl := NewReloader(s.load)
		if err := rl.Reload(t.Context()); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan struct{})
		go func() { rl.Poll(ctx, s.current, quiet); close(done) }()

		s.version.Store(2) // a write on another instance whose notice never arrives
		time.Sleep(30*time.Second - time.Nanosecond)
		synctest.Wait()
		if v := rl.Current().Version; v != 1 {
			t.Fatalf("reloaded before 30 s: v%d", v)
		}
		time.Sleep(time.Nanosecond)
		synctest.Wait()
		if v := rl.Current().Version; v != 2 {
			t.Fatalf("not reloaded at 30 s: v%d", v)
		}
		// D-06: an unchanged version costs one cheap query and no rebuild.
		loads := s.loads.Load()
		time.Sleep(90 * time.Second)
		synctest.Wait()
		if got := s.loads.Load(); got != loads {
			t.Errorf("rebuilt %d times with no change", got-loads)
		}
		// A failing check keeps the table and tries again on the next tick.
		s.down.Store(true)
		s.version.Store(3)
		time.Sleep(30 * time.Second)
		synctest.Wait()
		s.down.Store(false)
		time.Sleep(30 * time.Second)
		synctest.Wait()
		if v := rl.Current().Version; v != 3 {
			t.Errorf("after the failure: v%d", v)
		}
		cancel()
		<-done
	})
}

func TestReloadIfNewer(t *testing.T) {
	s := &stored{}
	s.version.Store(5)
	rl := NewReloader(s.load)
	// No table yet: any version loads one.
	if err := rl.ReloadIfNewer(t.Context(), 0); err != nil || rl.Current() == nil || s.loads.Load() != 1 {
		t.Fatalf("first: %v, %d loads", err, s.loads.Load())
	}
	for _, v := range []int64{4, 5} {
		if err := rl.ReloadIfNewer(t.Context(), v); err != nil || s.loads.Load() != 1 {
			t.Errorf("v%d: %v, %d loads", v, err, s.loads.Load())
		}
	}
	s.version.Store(6)
	if err := rl.ReloadIfNewer(t.Context(), 6); err != nil || rl.Current().Version != 6 {
		t.Errorf("v6: %v, table v%d", err, rl.Current().Version)
	}
}
