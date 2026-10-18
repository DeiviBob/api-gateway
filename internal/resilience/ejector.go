package resilience

import (
	"sync"
	"time"
)

// Passive ejection of fuente §6.3: consecutive errors of one instance take it out of the balancing.
const (
	ejectAfter  = 5
	ejectPeriod = 30 * time.Second
)

// Ejector tracks consecutive errors per upstream instance, local to this gateway (RN-04).
type Ejector struct {
	now func() time.Time
	mu  sync.Mutex
	m   map[string]*instanceErrors
}

type instanceErrors struct {
	consecutive int
	until       time.Time // ejected while now is before it
}

// NewEjector returns an empty ejector; now is time.Now outside tests.
func NewEjector(now func() time.Time) *Ejector {
	return &Ejector{now: now, m: map[string]*instanceErrors{}}
}

// Report records the outcome of one attempt: ok = an answer below 500. The fifth error in a row
// ejects the instance for 30 s (CA-03.2); any success resets the count.
func (e *Ejector) Report(instance string, ok bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	s := e.m[instance]
	if s == nil {
		s = &instanceErrors{}
		e.m[instance] = s
	}
	if ok {
		s.consecutive = 0
		return
	}
	s.consecutive++
	if s.consecutive >= ejectAfter {
		s.consecutive, s.until = 0, e.now().Add(ejectPeriod)
	}
}

// Ejected reports whether the instance is out of the balancing right now; it is back at exactly 30 s.
func (e *Ejector) Ejected(instance string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	s := e.m[instance]
	return s != nil && e.now().Before(s.until)
}
