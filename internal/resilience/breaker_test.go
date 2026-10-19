package resilience

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func newClock() *clock { return &clock{t: time.Date(2026, 10, 18, 12, 0, 0, 0, time.UTC)} }

func (c *clock) now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }

func (c *clock) advance(d time.Duration) { c.mu.Lock(); c.t = c.t.Add(d); c.mu.Unlock() }

var params = BreakerParams{MaxFailures: 5, Cooldown: 30 * time.Second}

func call(t *testing.T, b *Breakers, p BreakerParams, o Outcome) error {
	t.Helper()
	done, err := b.Allow("svc", p)
	if err == nil {
		done(o)
	}
	return err
}

func fail(t *testing.T, b *Breakers, n int) {
	t.Helper()
	for range n {
		if err := call(t, b, params, Failure); err != nil {
			t.Fatal(err)
		}
	}
}

func TestCA_14_1_OpensAfterMaxFailures(t *testing.T) {
	b := NewBreakers(newClock().now)
	fail(t, b, 4)
	if b.State("svc") != Closed {
		t.Fatal("open after 4 failures")
	}
	fail(t, b, 1)
	if err := call(t, b, params, Success); !errors.Is(err, ErrOpen) || b.State("svc") != Open {
		t.Fatalf("after 5 failures: %v, state %v", err, b.State("svc"))
	}
}

func TestCA_14_2_HalfOpenAfterCooldownFromLastFailure(t *testing.T) {
	c := newClock()
	b := NewBreakers(c.now)
	fail(t, b, 5)
	c.advance(29 * time.Second)
	if err := call(t, b, params, Success); !errors.Is(err, ErrOpen) {
		t.Fatal("let through before the cooldown")
	}
	c.advance(time.Second)
	done, err := b.Allow("svc", params)
	if err != nil || b.State("svc") != HalfOpen {
		t.Fatalf("probe at 30 s: %v, state %v", err, b.State("svc"))
	}
	if _, err := b.Allow("svc", params); !errors.Is(err, ErrOpen) {
		t.Fatal("second request while the probe runs")
	}
	done(Success)
}

func TestCA_14_2_SingleProbeUnderConcurrency(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := newClock()
		b := NewBreakers(c.now)
		fail(t, b, 5)
		c.advance(time.Minute)
		var through atomic.Int64
		var wg sync.WaitGroup
		release := make(chan struct{})
		for range 50 {
			wg.Go(func() {
				if done, err := b.Allow("svc", params); err == nil {
					through.Add(1)
					<-release
					done(Success)
				}
			})
		}
		synctest.Wait() // T-82: every goroutine has asked; the one let through waits for release
		close(release)
		wg.Wait()
		if n := through.Load(); n != 1 {
			t.Fatalf("%d requests passed in half-open, want 1", n)
		}
	})
}

func TestCA_14_3_ProbeClosesOrReopens(t *testing.T) {
	c := newClock()
	b := NewBreakers(c.now)
	fail(t, b, 5)
	c.advance(30 * time.Second)
	if err := call(t, b, params, Failure); err != nil {
		t.Fatal(err)
	}
	if b.State("svc") != Open {
		t.Fatal("failed probe did not reopen")
	}
	c.advance(30 * time.Second) // cooldown again from the probe's failure
	if err := call(t, b, params, Success); err != nil || b.State("svc") != Closed {
		t.Fatalf("successful probe: %v, state %v", err, b.State("svc"))
	}
	fail(t, b, 4) // the counter started again from 0
	if b.State("svc") != Closed {
		t.Fatal("counter not reset on close")
	}
}

func TestCA_14_4_SuccessResetsCounter(t *testing.T) {
	b := NewBreakers(newClock().now)
	fail(t, b, 4)
	_ = call(t, b, params, Success)
	fail(t, b, 4)
	if b.State("svc") != Closed {
		t.Fatal("success did not reset the counter")
	}
}

func TestCA_14_6_ParamsApplyOnNextCall(t *testing.T) {
	c := newClock()
	b := NewBreakers(c.now)
	fail(t, b, 3)
	strict := BreakerParams{MaxFailures: 4, Cooldown: 5 * time.Second}
	if err := call(t, b, strict, Failure); err != nil || b.State("svc") != Open {
		t.Fatalf("4th failure with max 4: state %v", b.State("svc"))
	}
	c.advance(5 * time.Second)
	if _, err := b.Allow("svc", strict); err != nil {
		t.Fatal("new cooldown not applied")
	}
}

func TestAbandonedProbeFreesTheSlot(t *testing.T) {
	c := newClock()
	b := NewBreakers(c.now)
	fail(t, b, 5)
	c.advance(time.Minute)
	if err := call(t, b, params, Abandoned); err != nil {
		t.Fatal(err)
	}
	if b.State("svc") != HalfOpen {
		t.Fatalf("state %v", b.State("svc"))
	}
	if _, err := b.Allow("svc", params); err != nil {
		t.Fatal("next request cannot probe")
	}
}

func TestLateOutcomeIgnoredAndZeroMaxDisables(t *testing.T) {
	b := NewBreakers(newClock().now)
	late, _ := b.Allow("svc", params)
	fail(t, b, 5)
	late(Success) // let through before the circuit opened
	if b.State("svc") != Open {
		t.Fatal("a stale success closed the circuit")
	}
	off := BreakerParams{}
	for range 10 {
		done, _ := b.Allow("other", off)
		done(Failure)
	}
	if b.State("other") != Closed {
		t.Fatal("max 0 opened the circuit")
	}
}

func TestCA_14_2_ProbeHoldsItsSlotUntilItsOwnOutcome(t *testing.T) {
	// B-33 (H-79): the slot was freed by whichever request had taken the probe over last; now only the
	// probe's own outcome, once its request to the upstream ended, frees it.
	clk := &clock{t: time.Unix(0, 0)}
	b := NewBreakers(clk.now)
	params := BreakerParams{MaxFailures: 1, Cooldown: time.Second}
	late, _ := b.Allow("svc", params) // let through while closed, still in flight when the circuit opens
	done, _ := b.Allow("svc", params)
	done(Failure)
	clk.advance(2 * time.Second)
	probe, err := b.Allow("svc", params)
	if err != nil {
		t.Fatal(err)
	}
	for i := range 50 {
		if _, err := b.Allow("svc", params); !errors.Is(err, ErrOpen) {
			t.Fatalf("request %d passed while the probe was in flight: %v", i, err)
		}
	}
	late(Abandoned) // an older grant ending must not free the probe's slot
	if _, err := b.Allow("svc", params); !errors.Is(err, ErrOpen) {
		t.Fatalf("an older grant freed the probe's slot: %v", err)
	}
	probe(Abandoned) // its client went away: the slot is free, the circuit stays half-open
	if s := b.State("svc"); s != HalfOpen {
		t.Fatalf("state %v after an abandoned probe", s)
	}
	next, err := b.Allow("svc", params)
	if err != nil {
		t.Fatalf("the next request cannot probe: %v", err)
	}
	if _, err := b.Allow("svc", params); !errors.Is(err, ErrOpen) {
		t.Fatalf("a second probe passed: %v", err)
	}
	next(Success)
	if s := b.State("svc"); s != Closed {
		t.Fatalf("state %v after the probe succeeded", s)
	}
}

func TestCA_14_3_CooldownRestartsAfterAFailedProbe(t *testing.T) {
	// T-82 (H-40, m1): the cooldown counts from the probe's failure, not from the one that opened it.
	clk := &clock{t: time.Unix(0, 0)}
	b := NewBreakers(clk.now)
	params := BreakerParams{MaxFailures: 1, Cooldown: time.Second}
	done, _ := b.Allow("svc", params)
	done(Failure)
	clk.advance(2 * time.Second)
	probe, err := b.Allow("svc", params)
	if err != nil {
		t.Fatal(err)
	}
	probe(Failure)
	clk.advance(500 * time.Millisecond)
	if _, err := b.Allow("svc", params); !errors.Is(err, ErrOpen) {
		t.Fatalf("0.5 s after the failed probe the circuit must still be open: %v", err)
	}
	clk.advance(600 * time.Millisecond)
	if _, err := b.Allow("svc", params); err != nil {
		t.Fatalf("1.1 s after the failed probe the next probe must pass: %v", err)
	}
}

func TestCA_14_2_StreamingRequestNeverProbes(t *testing.T) {
	// B-35 (H-87): a request whose body still comes from its client would hold the probe for as long as
	// the client takes; it is let through while closed and gets ErrOpen otherwise, without taking the slot.
	clk := &clock{t: time.Unix(0, 0)}
	b := NewBreakers(clk.now)
	params := BreakerParams{MaxFailures: 1, Cooldown: time.Second}
	done, err := b.AllowStreaming("svc", params)
	if err != nil {
		t.Fatalf("closed: %v", err)
	}
	done(Failure)
	if _, err := b.AllowStreaming("svc", params); !errors.Is(err, ErrOpen) {
		t.Fatalf("open: %v", err)
	}
	clk.advance(2 * time.Second) // past the cooldown: still no probe for it
	if _, err := b.AllowStreaming("svc", params); !errors.Is(err, ErrOpen) {
		t.Fatalf("past the cooldown: %v", err)
	}
	probe, err := b.Allow("svc", params)
	if err != nil {
		t.Fatalf("the slot was taken: %v", err)
	}
	if _, err := b.AllowStreaming("svc", params); !errors.Is(err, ErrOpen) {
		t.Fatalf("half-open: %v", err)
	}
	probe(Abandoned)
	if _, err := b.AllowStreaming("svc", params); !errors.Is(err, ErrOpen) {
		t.Fatalf("half-open with the slot free: %v", err)
	}
	probe, _ = b.Allow("svc", params)
	probe(Success)
	if _, err := b.AllowStreaming("svc", params); err != nil {
		t.Fatalf("closed again: %v", err)
	}
}
