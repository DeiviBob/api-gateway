package routing

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/deivi/api-gateway/internal/catalog"
)

// versionedLoader returns, on each call, a new version whose route ids all carry that version.
func versionedLoader(n int) (Loader, *atomic.Int64) {
	var v atomic.Int64
	return func(context.Context) (int64, []catalog.Route, error) {
		ver := v.Add(1)
		routes := make([]catalog.Route, n)
		for i := range routes {
			routes[i] = catalog.Route{ID: fmt.Sprint(ver), ServiceActive: true, PathPattern: fmt.Sprintf("/s%d/", i)}
		}
		return ver, routes, nil
	}, &v
}

func TestCA_25_3_ConcurrentReadersSeeWholeVersions(t *testing.T) {
	load, _ := versionedLoader(50)
	rl := NewReloader(load)
	ctx := context.Background()
	if err := rl.Reload(ctx); err != nil {
		t.Fatal(err)
	}

	// T-82 (H-22): 1 000 reloads, one per millisecond, and the readers run until they are done. With a
	// ticker and a 1 s deadline, a loaded machine dropped ticks and the count fell under the threshold.
	const reloads = 1000
	stop := make(chan struct{})
	var reloader sync.WaitGroup
	reloader.Go(func() {
		defer close(stop)
		for range reloads {
			if err := rl.Reload(ctx); err != nil {
				t.Error(err)
			}
			time.Sleep(time.Millisecond)
		}
	})

	const readers = 100
	lat := make([][]time.Duration, readers)
	var wg sync.WaitGroup
	running := func() bool {
		select {
		case <-stop:
			return false
		default:
			return true
		}
	}
	for i := range readers {
		wg.Go(func() {
			for running() {
				start := time.Now()
				tbl := rl.Current()
				_, ok := tbl.Lookup("GET", "", "/s7/x")
				lat[i] = append(lat[i], time.Since(start))
				runtime.Gosched() // real readers block on I/O; spinning would starve the reloader
				if !ok {
					t.Error("lookup failed")
					return
				}
				want := fmt.Sprint(tbl.Version)
				for _, r := range tbl.routes {
					if r.ID != want {
						t.Errorf("route of version %s in table %s", r.ID, want)
						return
					}
				}
			}
		})
	}
	wg.Wait()
	reloader.Wait()

	all := slices.Concat(lat...)
	slices.Sort(all)
	if p99 := all[len(all)*99/100]; p99 >= time.Millisecond {
		t.Errorf("p99 = %v over %d reads", p99, len(all))
	}
	if v := rl.Current().Version; v != reloads+1 {
		t.Errorf("version %d after %d reloads", v, reloads)
	}
}

func TestCA_25_2_ReloadDiscardsOlderVersions(t *testing.T) {
	versions := []int64{3, 2, 3, 5}
	var calls int
	rl := NewReloader(func(context.Context) (int64, []catalog.Route, error) {
		v := versions[calls]
		calls++
		return v, []catalog.Route{{ID: fmt.Sprint(v), ServiceActive: true, PathPattern: "/"}}, nil
	})
	if rl.Current() != nil {
		t.Fatal("table before the first load")
	}
	for _, want := range []int64{3, 3, 3, 5} {
		if err := rl.Reload(context.Background()); err != nil {
			t.Fatal(err)
		}
		if got := rl.Current(); got.Version != want || got.routes[0].ID != fmt.Sprint(want) {
			t.Errorf("version = %d (route %s), want %d", got.Version, got.routes[0].ID, want)
		}
	}
}

func TestReloadErrorKeepsCurrentTable(t *testing.T) {
	fail := errors.New("db down")
	load, _ := versionedLoader(1)
	broken := false
	rl := NewReloader(func(ctx context.Context) (int64, []catalog.Route, error) {
		if broken {
			return 0, nil, fail
		}
		return load(ctx)
	})
	if err := rl.Reload(context.Background()); err != nil {
		t.Fatal(err)
	}
	broken = true
	if err := rl.Reload(context.Background()); !errors.Is(err, fail) {
		t.Fatalf("err = %v", err)
	}
	if rl.Current().Version != 1 {
		t.Error("table lost on error")
	}
}

// Reloads never overlap: two loads in flight could check against the same table and store the older
// one last (CA-25.2). The first load waits long enough for a second, unserialized one to enter.
func TestCA_25_2_ConcurrentReloadsAreSerialized(t *testing.T) {
	var calls, inFlight atomic.Int64
	var overlapped atomic.Bool
	firstIn := make(chan struct{})
	rl := NewReloader(func(context.Context) (int64, []catalog.Route, error) {
		if inFlight.Add(1) > 1 {
			overlapped.Store(true)
		}
		defer inFlight.Add(-1)
		v := calls.Add(1)
		if v == 1 {
			close(firstIn)
			time.Sleep(100 * time.Millisecond)
		}
		return v, nil, nil
	})
	var wg sync.WaitGroup
	wg.Go(func() { _ = rl.Reload(context.Background()) })
	<-firstIn
	wg.Go(func() { _ = rl.Reload(context.Background()) })
	wg.Wait()
	if overlapped.Load() || rl.Current().Version != 2 {
		t.Errorf("overlapped=%v version=%d, want serialized reloads ending at 2", overlapped.Load(), rl.Current().Version)
	}
}
