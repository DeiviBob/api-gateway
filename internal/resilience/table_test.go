package resilience

import (
	"errors"
	"testing"
	"time"
)

// The table of HU-14 (C-10), one test per row: each one sets the breaker in the row's state, fires its
// event and checks the action and the next state.

var tableParams = BreakerParams{MaxFailures: 3, Cooldown: 30 * time.Second}

// inState returns a breaker of service "svc" in s: Closed with failures counted, Open with its last
// failure now, or HalfOpen with one probe in flight (whose done is returned).
func inState(t *testing.T, s State, failures int) (*Breakers, *clock, func(Outcome)) {
	t.Helper()
	c := newClock()
	b := NewBreakers(c.now)
	for range failures {
		mustAllow(t, b, false)(Failure)
	}
	if s == Closed {
		return b, c, nil
	}
	for range tableParams.MaxFailures - failures {
		mustAllow(t, b, false)(Failure)
	}
	if s == Open {
		return b, c, nil
	}
	c.advance(tableParams.Cooldown)
	return b, c, mustAllow(t, b, true)
}

func mustAllow(t *testing.T, b *Breakers, wantProbe bool) func(Outcome) {
	t.Helper()
	probe, done, err := b.Allow("svc", tableParams)
	if err != nil || probe != wantProbe {
		t.Fatalf("Allow: probe %v, err %v; want probe %v", probe, err, wantProbe)
	}
	return done
}

func mustRefuse(t *testing.T, b *Breakers) {
	t.Helper()
	if probe, done, err := b.Allow("svc", tableParams); !errors.Is(err, ErrOpen) || probe || done != nil {
		t.Fatalf("Allow: probe %v, err %v; want ErrOpen", probe, err)
	}
}

func wantState(t *testing.T, b *Breakers, s State, failures int) {
	t.Helper()
	if got := b.m["svc"]; got.state != s || got.failures != failures {
		t.Fatalf("breaker %v with %d failures, want %v with %d", got.state, got.failures, s, failures)
	}
}

func TestC10_T01_ClosedLetsTheRequestThrough(t *testing.T) {
	b, _, _ := inState(t, Closed, 2)
	mustAllow(t, b, false)
	wantState(t, b, Closed, 2)
}

func TestC10_T02_ClosedSuccessResetsTheCounter(t *testing.T) {
	b, _, _ := inState(t, Closed, 2)
	mustAllow(t, b, false)(Success)
	wantState(t, b, Closed, 0)
}

func TestC10_T03_ClosedFailureBelowTheLimitCounts(t *testing.T) {
	b, c, _ := inState(t, Closed, 1)
	c.advance(time.Second)
	mustAllow(t, b, false)(Failure)
	wantState(t, b, Closed, 2)
	if got := b.m["svc"].lastFailure; !got.Equal(c.now()) {
		t.Errorf("last failure %v, want %v", got, c.now())
	}
	t.Run("cb_max_failures 0 never opens", func(t *testing.T) {
		b := NewBreakers(newClock().now)
		off := BreakerParams{Cooldown: time.Second}
		for range 10 {
			_, done, _ := b.Allow("svc", off)
			done(Failure)
		}
		wantState(t, b, Closed, 10)
	})
}

func TestC10_T04_ClosedFailureAtTheLimitOpens(t *testing.T) {
	b, c, _ := inState(t, Closed, 2)
	mustAllow(t, b, false)(Failure)
	wantState(t, b, Open, 0)
	if got := b.m["svc"].lastFailure; !got.Equal(c.now()) {
		t.Errorf("last failure %v, want %v", got, c.now())
	}
}

func TestC10_T05_ClosedWithoutResultChangesNothing(t *testing.T) {
	b, _, _ := inState(t, Closed, 2)
	mustAllow(t, b, false)(Abandoned)
	wantState(t, b, Closed, 2)
}

func TestC10_T06_OpenWithinTheCooldownRefuses(t *testing.T) {
	b, c, _ := inState(t, Open, 0)
	c.advance(tableParams.Cooldown - time.Nanosecond)
	mustRefuse(t, b)
	wantState(t, b, Open, 0)
}

func TestC10_T07_OpenPastTheCooldownProbes(t *testing.T) {
	b, c, _ := inState(t, Open, 0)
	c.advance(tableParams.Cooldown)
	mustAllow(t, b, true)
	wantState(t, b, HalfOpen, 0)
	if b.m["svc"].probes != 1 {
		t.Errorf("%d probes in flight, want 1", b.m["svc"].probes)
	}
}

func TestC10_T08_HalfOpenWithAFreeSlotProbes(t *testing.T) {
	b, _, probe := inState(t, HalfOpen, 0)
	probe(Abandoned) // frees the only slot (T12)
	mustAllow(t, b, true)
	wantState(t, b, HalfOpen, 0)
}

func TestC10_T09_HalfOpenWithEverySlotTakenRefuses(t *testing.T) {
	b, _, _ := inState(t, HalfOpen, 0)
	for range 5 {
		mustRefuse(t, b)
	}
	wantState(t, b, HalfOpen, 0)
}

func TestC10_T10_ProbeSuccessCloses(t *testing.T) {
	b, _, probe := inState(t, HalfOpen, 0)
	probe(Success)
	wantState(t, b, Closed, 0)
	mustAllow(t, b, false)
}

func TestC10_T11_ProbeFailureReopensAndRestartsTheCooldown(t *testing.T) {
	b, c, probe := inState(t, HalfOpen, 0)
	c.advance(10 * time.Second)
	probe(Failure)
	wantState(t, b, Open, 0)
	c.advance(tableParams.Cooldown - time.Nanosecond) // counted from the probe's failure, not the first one
	mustRefuse(t, b)
	c.advance(time.Nanosecond)
	mustAllow(t, b, true)
}

func TestC10_T12_ProbeWithoutResultFreesItsSlot(t *testing.T) {
	b, _, probe := inState(t, HalfOpen, 0)
	probe(Abandoned)
	wantState(t, b, HalfOpen, 0)
	if b.m["svc"].probes != 0 {
		t.Fatalf("%d probes in flight, want 0", b.m["svc"].probes)
	}
	mustAllow(t, b, true)
}

func TestC10_T13_OutcomeOfAnEarlierStateIsIgnored(t *testing.T) {
	t.Run("granted while closed, ends half-open", func(t *testing.T) {
		b, c, _ := inState(t, Closed, 0)
		late := mustAllow(t, b, false)
		for range tableParams.MaxFailures {
			mustAllow(t, b, false)(Failure)
		}
		c.advance(tableParams.Cooldown)
		probe := mustAllow(t, b, true)
		for _, o := range []Outcome{Success, Abandoned} {
			late(o) // neither closes the circuit nor frees the probe's slot
			wantState(t, b, HalfOpen, 0)
			mustRefuse(t, b)
		}
		probe(Success)
		wantState(t, b, Closed, 0)
	})
	t.Run("granted while closed, fails once open", func(t *testing.T) {
		b, c, _ := inState(t, Closed, 0)
		late := mustAllow(t, b, false)
		for range tableParams.MaxFailures {
			mustAllow(t, b, false)(Failure)
		}
		c.advance(tableParams.Cooldown - time.Second)
		late(Failure) // does not count, nor start the cooldown again
		wantState(t, b, Open, 0)
		c.advance(time.Second)
		mustAllow(t, b, true)
	})
	t.Run("probe of a closed circuit fails", func(t *testing.T) {
		b, _, probe := inState(t, HalfOpen, 0)
		b.m["svc"].probes = 0 // a second probe, as with N = 2, so that one closes before the other ends
		other := mustAllow(t, b, true)
		other(Success)
		probe(Failure) // the circuit already closed: ignored
		wantState(t, b, Closed, 0)
	})
}
