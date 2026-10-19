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
// and a half-open probe that ends like that just frees its slot for the next request.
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

// maxProbes is how many half-open probes may be at the upstream at once: one (CA-14.2).
const maxProbes = 1

type breaker struct {
	state       State
	failures    int
	lastFailure time.Time
	probes      int // half-open: probes let through whose request to the upstream has not ended (B-33)
	gen         uint64
}

// NewBreakers returns an empty set; now is time.Now outside tests.
func NewBreakers(now func() time.Time) *Breakers {
	return &Breakers{now: now, m: map[string]*breaker{}}
}

// Allow lets the request through or returns ErrOpen. done must be called once with the outcome, when the
// request to the upstream has ended; an outcome that arrives after the breaker moved on (another request
// opened or closed it) is ignored. Half-open, a probe holds its slot until its own done, whatever its
// client does meanwhile: no other request takes it over (B-33).
func (bs *Breakers) Allow(serviceID string, p BreakerParams) (done func(Outcome), err error) {
	return bs.allow(serviceID, p, true)
}

// AllowStreaming is Allow for a request whose body still comes from its client: it never probes, since it
// would hold the slot for as long as its client takes to send the body, so past Closed it gets ErrOpen (B-35).
func (bs *Breakers) AllowStreaming(serviceID string, p BreakerParams) (done func(Outcome), err error) {
	return bs.allow(serviceID, p, false)
}

func (bs *Breakers) allow(serviceID string, p BreakerParams, canProbe bool) (done func(Outcome), err error) {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	b := bs.m[serviceID]
	if b == nil {
		b = &breaker{}
		bs.m[serviceID] = b
	}
	if b.state != Closed && !canProbe {
		return nil, ErrOpen
	}
	switch b.state {
	case Open:
		if bs.now().Sub(b.lastFailure) < p.Cooldown { // cooldown counts from the last failure
			return nil, ErrOpen
		}
		b.to(HalfOpen)
	case HalfOpen:
		if b.probes >= maxProbes {
			return nil, ErrOpen
		}
	}
	if b.state == HalfOpen {
		b.probes++
	}
	gen := b.gen
	return func(o Outcome) { bs.report(b, gen, o, p) }, nil
}

func (bs *Breakers) report(b *breaker, gen uint64, o Outcome, p BreakerParams) {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	if gen != b.gen { // a grant of the same generation while half-open is a probe
		return
	}
	if b.state == HalfOpen {
		b.probes--
	}
	switch {
	case o == Abandoned:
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
	b.state, b.failures, b.probes = s, 0, 0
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
