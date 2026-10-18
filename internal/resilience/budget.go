package resilience

import (
	"sync"
	"time"
)

// Retry budget of fuente §7.2: retries may not pass 20 % of the requests of the last 10 s, per service.
const (
	budgetBuckets = 10 // one per second of the window
	budgetRatio   = 0.2
	// budgetMinRetries is allowed whatever the traffic: with the ratio alone a quiet service (one request
	// in 10 s) could never retry and CA-13.1 would fail. It stays ≤ 20 so CA-13.8 (100 requests, 20 retries) holds.
	budgetMinRetries = 10
)

// Budgets keeps the retry budget per service, local to this gateway (RN-04).
type Budgets struct {
	now func() time.Time
	mu  sync.Mutex
	m   map[string]*[budgetBuckets]bucket
}

type bucket struct {
	second            int64 // unix second it counts; older contents are stale
	requests, retries int
}

// NewBudgets returns empty budgets; now is time.Now outside tests.
func NewBudgets(now func() time.Time) *Budgets {
	return &Budgets{now: now, m: map[string]*[budgetBuckets]bucket{}}
}

// Request counts one client request towards the service (once, whatever its attempts).
func (bu *Budgets) Request(serviceID string) {
	bu.mu.Lock()
	defer bu.mu.Unlock()
	bu.current(serviceID).requests++
}

// TryRetry spends one retry if the retries of the window stay within 20 % of its requests (CA-13.8),
// or within budgetMinRetries.
func (bu *Budgets) TryRetry(serviceID string) bool {
	bu.mu.Lock()
	defer bu.mu.Unlock()
	cur := bu.current(serviceID)
	var requests, retries int
	for _, b := range bu.m[serviceID] {
		if bu.now().Unix()-b.second < budgetBuckets {
			requests, retries = requests+b.requests, retries+b.retries
		}
	}
	if float64(retries+1) > max(budgetRatio*float64(requests), budgetMinRetries) {
		return false
	}
	cur.retries++
	return true
}

// current returns the bucket of this second, emptied if it held an older one.
// ponytail: 1 s buckets, so the 10 s window moves in whole seconds; exact timestamps would cost memory per request.
func (bu *Budgets) current(serviceID string) *bucket {
	ring := bu.m[serviceID]
	if ring == nil {
		ring = &[budgetBuckets]bucket{}
		bu.m[serviceID] = ring
	}
	sec := bu.now().Unix()
	b := &ring[sec%budgetBuckets]
	if b.second != sec {
		*b = bucket{second: sec}
	}
	return b
}
