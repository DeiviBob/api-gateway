package health

import (
	"context"
	"crypto/rand"
	"log/slog"

	"github.com/deivi/api-gateway/internal/catalog"
)

// Services is satisfied by *catalog.Registry.
type Services interface {
	HealthDeactivate(ctx context.Context, serviceID, requestID string) (bool, error)
	HealthActivate(ctx context.Context, serviceID, requestID string) (bool, error)
}

// Apply returns the poller's Apply: a service whose instances are all past the threshold leaves the
// table (CA-15.3), and one the poller took out comes back when any instance passes a check (CA-15.4).
// Each change is an audited catalog write, so every gateway reloads its table.
func Apply(svc Services, log *slog.Logger) func(context.Context, []catalog.HealthTarget, map[string]Instance) {
	return func(ctx context.Context, targets []catalog.HealthTarget, states map[string]Instance) {
		for _, t := range targets {
			allOut, anyPassed := true, false
			for _, inst := range t.Instances {
				s := states[inst]
				allOut = allOut && !s.Healthy
				anyPassed = anyPassed || s.Fails == 0
			}
			reqID := rand.Text() // the audit row needs one; there is no request behind it
			switch {
			case t.Active && allOut:
				if ok, err := svc.HealthDeactivate(ctx, t.ServiceID, reqID); err != nil {
					log.Error("health deactivate failed", "service", t.Name, "error", err)
				} else if ok {
					log.Warn("service deactivated by health", "service", t.Name, "instances", len(t.Instances))
				}
			case !t.Active && anyPassed:
				if ok, err := svc.HealthActivate(ctx, t.ServiceID, reqID); err != nil {
					log.Error("health activate failed", "service", t.Name, "error", err)
				} else if ok {
					log.Info("service reactivated by health", "service", t.Name)
				}
			}
		}
	}
}
