package apikeys

import (
	"context"
	"io"
	"log/slog"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/deivi/api-gateway/internal/config"
)

// execDB records the statements Touch ends up running; nothing else of the Store is used.
type execDB struct {
	mu    sync.Mutex
	calls []execCall
}

type execCall struct {
	ids      []string
	ats      []time.Time
	deadline time.Duration // what was left of the context when the statement ran
}

func (d *execDB) Begin(context.Context) (pgx.Tx, error)            { panic("not used") }
func (d *execDB) QueryRow(context.Context, string, ...any) pgx.Row { panic("not used") }
func (d *execDB) Exec(ctx context.Context, _ string, args ...any) (pgconn.CommandTag, error) {
	dl, _ := ctx.Deadline()
	d.mu.Lock()
	defer d.mu.Unlock()
	d.calls = append(d.calls, execCall{ids: args[0].([]string), ats: args[1].([]time.Time), deadline: time.Until(dl)})
	return pgconn.CommandTag{}, nil
}

func (d *execDB) snapshot() []execCall {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.calls)
}

// used maps each id of a call to the time written for it.
func (c execCall) used() map[string]time.Time {
	m := map[string]time.Time{}
	for i, id := range c.ids {
		m[id] = c.ats[i]
	}
	return m
}

func TestCA_09_5_FlushIntervalWithinTheArchitecture(t *testing.T) {
	// T-82 (H-63): the test below waits whatever the interval is; the architecture fixes it between 10 and 30 s.
	if i := config.LastUsedFlushInterval; i < 10*time.Second || i > 30*time.Second {
		t.Errorf("LastUsedFlushInterval = %v, want 10 to 30 s", i)
	}
}

func TestCA_09_5_UsesWrittenOncePerWindow(t *testing.T) {
	// H-41: N uses of a window are one UPDATE, with the last use of each key, and the request never waits.
	synctest.Test(t, func(t *testing.T) {
		d := &execDB{}
		s := &Store{DB: d, Now: time.Now, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
		ctx, stop := context.WithCancel(t.Context())
		done := make(chan struct{})
		go func() { defer close(done); s.RunTouches(ctx) }()

		start := time.Now()
		for range 100 {
			s.Touch(t.Context(), "a")
			s.Touch(t.Context(), "b")
			time.Sleep(10 * time.Millisecond)
		}
		lastUse := time.Now().Add(-10 * time.Millisecond)
		if took := time.Since(start); took != time.Second {
			t.Fatalf("Touch waited: 200 uses took %v of fake time", took)
		}
		time.Sleep(config.LastUsedFlushInterval - time.Second)
		synctest.Wait()
		calls := d.snapshot()
		if len(calls) != 1 {
			t.Fatalf("%d statements for one window, want 1", len(calls))
		}
		if got := calls[0].used(); len(got) != 2 || !got["a"].Equal(lastUse) || !got["b"].Equal(lastUse) {
			t.Errorf("wrote %v, want a and b at %v", got, lastUse)
		}
		if calls[0].deadline != 2*time.Second { // fake time: exactly what lastUsedTimeout leaves
			t.Errorf("statement deadline %v, want 2 s (CA-09.5)", calls[0].deadline)
		}

		time.Sleep(config.LastUsedFlushInterval) // a window without uses writes nothing
		synctest.Wait()
		if n := len(d.snapshot()); n != 1 {
			t.Fatalf("%d statements after an idle window", n)
		}

		s.Touch(t.Context(), "c") // used just before the shutdown: written on the way out (RN-19)
		stop()
		<-done
		calls = d.snapshot()
		if len(calls) != 2 || len(calls[1].ids) != 1 || calls[1].ids[0] != "c" {
			t.Errorf("final write: %+v", calls)
		}
	})
}

// rowDB records the deadline of the lookup query and answers no rows.
type rowDB struct {
	execDB
	deadline time.Duration
}

func (d *rowDB) QueryRow(ctx context.Context, _ string, _ ...any) pgx.Row {
	dl, _ := ctx.Deadline()
	d.deadline = time.Until(dl)
	return noRow{}
}

type noRow struct{}

func (noRow) Scan(...any) error { return pgx.ErrNoRows }

func TestCA_09_4_DatabaseLookupHasItsOwnTimeout(t *testing.T) {
	// T-87 (H-64): with Redis down every key goes to the database; a slow one must not hold the request,
	// nor the pool, for longer than lookupTimeout.
	synctest.Test(t, func(t *testing.T) {
		d := &rowDB{}
		s := &Store{DB: d, Now: time.Now, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
		if _, err := s.load(t.Context(), "hash"); err != nil {
			t.Fatal(err)
		}
		if d.deadline != lookupTimeout || lookupTimeout > 2*time.Second {
			t.Errorf("lookup deadline %v (lookupTimeout %v)", d.deadline, lookupTimeout)
		}
	})
}

func TestCA_09_5_BatchTakesTheRowsInOrder(t *testing.T) {
	// T-87 (H-64): the ids go sorted, so two instances lock the rows in the same order and cannot deadlock.
	d := &execDB{}
	s := &Store{DB: d, Now: time.Now, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	for _, id := range []string{"c", "a", "d", "b"} {
		s.Touch(t.Context(), id)
	}
	s.writeUses(t.Context())
	if calls := d.snapshot(); len(calls) != 1 || !slices.Equal(calls[0].ids, []string{"a", "b", "c", "d"}) {
		t.Errorf("calls = %+v", calls)
	}
}
