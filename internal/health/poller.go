package health

import (
	"context"
	"crypto/rand"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/deivi/api-gateway/internal/catalog"
	"github.com/deivi/api-gateway/internal/config"
)

// lockTTL outlives one interval, so the holder renews it before it expires and another poller takes
// it only after the holder stopped (CA-15.5).
const lockTTL = 45 * time.Second

// States is where the poller keeps the shared health; *Store satisfies it.
type States interface {
	Lock(ctx context.Context, token string, ttl time.Duration) (bool, error)
	Load(ctx context.Context) (map[string]Instance, error)
	Save(ctx context.Context, states map[string]Instance) error
}

// Poller checks every instance of every service on an interval, in one gateway at a time (HU-15).
type Poller struct {
	Targets func(ctx context.Context) ([]catalog.HealthTarget, error) // catalog.HealthTargets
	States  States
	Notify  func(ctx context.Context) error // pg_notify('gateway_health'): instances reload their snapshot
	// Apply acts on the services once the cycle's states are saved (T-42); nil does nothing.
	Apply  func(ctx context.Context, targets []catalog.HealthTarget, states map[string]Instance)
	Client *http.Client // nil = a client with the 5 s check timeout
	Log    *slog.Logger
	Now    func() time.Time

	// Tests shorten these (S-01); zero = the fixed values of fuente §10.
	Interval, LockTTL time.Duration

	token string
}

// Run checks once now and then every interval until ctx ends; it returns only after the cycle in
// progress has stopped, without saving it (CA-15.7).
func (p *Poller) Run(ctx context.Context) {
	p.defaults()
	tick := time.NewTicker(p.Interval)
	defer tick.Stop()
	for {
		if err := p.Cycle(ctx); err != nil && ctx.Err() == nil {
			p.Log.Error("health cycle failed", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func (p *Poller) defaults() {
	if p.Interval == 0 {
		p.Interval = config.HealthPollInterval
	}
	if p.LockTTL == 0 {
		p.LockTTL = lockTTL
	}
	if p.Client == nil {
		p.Client = &http.Client{
			Timeout:       config.HealthCheckTimeout,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }, // a 3xx is healthy
		}
	}
	if p.Now == nil {
		p.Now = time.Now
	}
	if p.token == "" {
		p.token = rand.Text()
	}
}

// errNotHolder is not a failure: another gateway runs the poller this cycle.
var errNotHolder = errors.New("health: lock held by another gateway")

// Cycle runs one round if this gateway holds the lock. Without Redis there is no lock, so it does
// not run and the balancing keeps the last state it read (CA-15.8).
func (p *Poller) Cycle(ctx context.Context) error {
	p.defaults()
	ok, err := p.States.Lock(ctx, p.token, p.LockTTL)
	if err != nil {
		return err
	}
	if !ok {
		return nil
	}
	targets, err := p.Targets(ctx)
	if err != nil {
		return err
	}
	prev, err := p.States.Load(ctx)
	if err != nil {
		return err
	}
	results := p.checkAll(ctx, targets)
	if ctx.Err() != nil { // shutting down: drop the half-done round
		return ctx.Err()
	}
	states := p.count(targets, prev, results)
	if err := p.States.Save(ctx, states); err != nil {
		return err
	}
	if err := p.Notify(ctx); err != nil {
		p.Log.Error("health notice failed", "error", err)
	}
	if p.Apply != nil {
		p.Apply(ctx, targets, states)
	}
	return nil
}

// check is the outcome of one GET: status 0 = unreachable.
type check struct{ status int }

func (c check) healthy() bool { return c.status > 0 && c.status < http.StatusInternalServerError }

// checkAll GETs <instance><health_path> of every instance once, all in parallel (CA-15.1).
func (p *Poller) checkAll(ctx context.Context, targets []catalog.HealthTarget) map[string]check {
	urls := map[string]bool{}
	for _, t := range targets {
		for _, inst := range t.Instances {
			urls[healthURL(inst, t.HealthPath)] = true
		}
	}
	var mu sync.Mutex
	out := make(map[string]check, len(urls))
	var wg sync.WaitGroup
	for u := range urls {
		wg.Go(func() {
			c := p.get(ctx, u)
			mu.Lock()
			out[u] = c
			mu.Unlock()
		})
	}
	wg.Wait()
	return out
}

// healthURL joins instance and health_path as a path, so a health_path stored before B-26's validation
// (e.g. "@host/x") cannot change the host; "" (unreachable) if the instance does not parse.
func healthURL(inst, healthPath string) string {
	u, err := url.JoinPath(inst, healthPath)
	if err != nil {
		return ""
	}
	return u
}

func (p *Poller) get(ctx context.Context, target string) check {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return check{}
	}
	resp, err := p.Client.Do(req)
	if err != nil {
		return check{}
	}
	_ = resp.Body.Close()
	return check{resp.StatusCode}
}

// count updates the consecutive failures of each instance: a healthy check resets them and logs the
// recovery, a failed one logs WARN with status, count and threshold (CA-15.2, CA-15.6). An instance is
// out of the balancing once it reaches its service's threshold; a threshold ≤ 0 never takes it out.
func (p *Poller) count(targets []catalog.HealthTarget, prev map[string]Instance, results map[string]check) map[string]Instance {
	now := p.Now().UTC()
	states := map[string]Instance{}
	for _, t := range targets {
		for _, inst := range t.Instances {
			if _, done := states[inst]; done {
				continue
			}
			c := results[healthURL(inst, t.HealthPath)]
			s := Instance{CheckedAt: now}
			if c.healthy() {
				if prev[inst].Fails > 0 {
					p.Log.Info("health check recovered", "service", t.Name, "instance", inst)
				}
			} else {
				s.Fails = prev[inst].Fails + 1
				var status any = c.status
				if c.status == 0 {
					status = "unreachable"
				}
				p.Log.Warn("health check failed", "service", t.Name, "instance", inst, "status", status,
					"fails", s.Fails, "threshold", t.Threshold)
			}
			s.Healthy = t.Threshold <= 0 || s.Fails < t.Threshold
			states[inst] = s
		}
	}
	return states
}
