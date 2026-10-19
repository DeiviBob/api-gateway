package resilience

import (
	"errors"
	"sync"
	"time"
)

// ErrOpen means the service's circuit rejects the request (503 `service unavailable`, CA-14.1).
var ErrOpen = errors.New("circuit open")

// State is the breaker state; its value is the one of gateway_circuit_breaker_state (fuente §7.3).
type State int

// Breaker states.
const (
	Closed   State = 0
	Open     State = 1
	HalfOpen State = 2
)

// BreakerParams come from the service on every call, so a change applies with the next table (CA-14.6).
// MaxFailures ≤ 0 disables the breaker.
type BreakerParams struct {
	MaxFailures int
	Cooldown    time.Duration
}

// Outcome is how a request let through ended.
type Outcome int

// Outcomes. Abandoned (the client went away) says nothing about the service: it counts neither way,
// and a half-open probe that ends like that just frees the slot for the next request.
const (
	Success Outcome = iota
	Failure
	Abandoned
)

// Breakers holds one breaker per service, local to this instance (RN-04).
type Breakers struct {
	now func() time.Time
	mu  sync.Mutex
	m   map[string]*breaker
}

type breaker struct {
	state       State
	failures    int
	lastFailure time.Time
	probing     bool        // half-open: the single probe is in flight (CA-14.2)
	pending     func() bool // the probe still waits for its client's body (B-30); nil if it has none
	probe       uint64      // which grant is the current probe
	gen         uint64
}

// NewBreakers returns an empty set; now is time.Now outside tests.
func NewBreakers(now func() time.Time) *Breakers {
	return &Breakers{now: now, m: map[string]*breaker{}}
}

// Allow lets the request through or returns ErrOpen. done must be called once with the outcome; an
// outcome that arrives after the breaker moved on (another request opened or closed it) is ignored.
func (bs *Breakers) Allow(serviceID string, p BreakerParams) (done func(Outcome), err error) {
	return bs.AllowPending(serviceID, p, nil)
}

// AllowPending is Allow for a request with a body: pending reports whether the upstream transport is
// waiting for the client to send it. A half-open probe in that state says nothing about the service yet, so
// the next request without body may take its slot over instead of getting 503; one with a body may not, or
// they would take over in turn and all reach the upstream (B-32). The old probe's outcome still counts if
// it comes first (B-30).
func (bs *Breakers) AllowPending(serviceID string, p BreakerParams, pending func() bool) (done func(Outcome), err error) {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	b := bs.m[serviceID]
	if b == nil {
		b = &breaker{}
		bs.m[serviceID] = b
	}
	switch b.state {
	case Open:
		if bs.now().Sub(b.lastFailure) < p.Cooldown { // cooldown counts from the last failure
			return nil, ErrOpen
		}
		b.to(HalfOpen)
		b.probing = true
	case HalfOpen:
		if b.probing && (pending != nil || b.pending == nil || !b.pending()) {
			return nil, ErrOpen
		}
		b.probing = true
	}
	if b.state == HalfOpen {
		b.probe++
		b.pending = pending
	}
	gen, probe := b.gen, b.probe
	return func(o Outcome) { bs.report(b, gen, probe, o, p) }, nil
}

func (bs *Breakers) report(b *breaker, gen, probe uint64, o Outcome, p BreakerParams) {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	if gen != b.gen {
		return
	}
	switch {
	case o == Abandoned:
		if probe == b.probe { // a probe taken over must not free the slot of the one that took it
			b.probing, b.pending = false, nil
		}
	case b.state == HalfOpen && o == Success:
		b.to(Closed) // CA-14.3
	case b.state == HalfOpen:
		b.lastFailure = bs.now()
		b.to(Open)
	case o == Success:
		b.failures = 0 // CA-14.4
	default:
		b.failures++
		b.lastFailure = bs.now()
		if p.MaxFailures > 0 && b.failures >= p.MaxFailures {
			b.to(Open)
		}
	}
}

// to changes state and invalidates the outcomes of requests let through before.
func (b *breaker) to(s State) {
	b.state, b.failures, b.probing, b.pending = s, 0, false, nil
	b.gen++
}

// State reports the service's state as seen now; an open circuit past its cooldown still reads Open
// until a request probes it. Unknown services are Closed.
func (bs *Breakers) State(serviceID string) State {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	if b := bs.m[serviceID]; b != nil {
		return b.state
	}
	return Closed
}
