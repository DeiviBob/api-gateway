package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/deivi/api-gateway/internal/audit"
	"github.com/deivi/api-gateway/internal/platform/db"
)

// HealthTarget is a service the health poller checks: active, or inactive because of health
// (fuente §7.4; one deactivated by hand is left alone, RN-07).
type HealthTarget struct {
	ServiceID  string   `json:"id"`
	Name       string   `json:"name"`
	HealthPath string   `json:"health_path"`
	Threshold  int      `json:"health_fail_threshold"`
	Active     bool     `json:"is_active"`
	Instances  []string `json:"instances"` // union of its routes' upstream_urls, or its upstream_url (D-02)
}

const healthTargets = `SELECT coalesce(json_agg(x ORDER BY x.name), '[]') FROM (
  SELECT s.id, s.name, s.health_path, s.health_fail_threshold, s.is_active,
         coalesce((SELECT array_agg(DISTINCT u ORDER BY u) FROM routes r, unnest(r.upstream_urls) u WHERE r.service_id = s.id),
                  ARRAY[s.upstream_url]) AS instances
    FROM services s WHERE s.is_active OR s.deactivated_by = 'health') x`

// HealthTargets lists what the poller checks.
func HealthTargets(ctx context.Context, q Querier) ([]HealthTarget, error) {
	var raw []byte
	if err := q.QueryRow(ctx, healthTargets).Scan(&raw); err != nil {
		return nil, fmt.Errorf("catalog: health targets: %w", err)
	}
	var out []HealthTarget
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("catalog: decode health targets: %w", err)
	}
	return out, nil
}

// HealthActor is the audit actor of the poller's writes (RN-06).
const HealthActor = "health-poller"

// HealthDeactivate takes an active service out of the table because all its instances are past the
// threshold (CA-15.3). It reports false, changing nothing, if the service is no longer active.
func (r *Registry) HealthDeactivate(ctx context.Context, serviceID, requestID string) (bool, error) {
	return r.healthWrite(ctx, serviceID, "service.health_deactivate", `is_active`,
		`is_active = false, deactivated_by = 'health'`, requestID)
}

// HealthActivate brings back a service the poller took out, once an instance passes a check; one
// deactivated by hand stays out (CA-15.4, RN-07). It reports false if there was nothing to do.
func (r *Registry) HealthActivate(ctx context.Context, serviceID, requestID string) (bool, error) {
	return r.healthWrite(ctx, serviceID, "service.health_activate", `NOT is_active AND deactivated_by = 'health'`,
		`is_active = true, deactivated_by = NULL`, requestID)
}

// healthWrite changes the service if it still matches when, in the usual transaction (lock, change,
// version bump with its notice, audit row): an admin write in between wins over the poller's view.
func (r *Registry) healthWrite(ctx context.Context, serviceID, action, when, set, requestID string) (bool, error) {
	changed := false
	err := db.InTx(ctx, r.DB, func(tx pgx.Tx) error {
		var name string
		var before, after []byte
		err := tx.QueryRow(ctx, `SELECT name, to_jsonb(s.*) FROM services s WHERE id = $1 AND (`+when+`) FOR UPDATE`,
			serviceID).Scan(&name, &before)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err == nil {
			err = tx.QueryRow(ctx, `UPDATE services SET `+set+` WHERE id = $1 RETURNING to_jsonb(services.*)`, serviceID).Scan(&after)
		}
		if err != nil {
			return fmt.Errorf("catalog: %s %s: %w", action, serviceID, err)
		}
		if _, err := bumpVersion(ctx, tx); err != nil {
			return err
		}
		if _, err := audit.Write(ctx, tx, audit.Entry{
			Actor: HealthActor, Action: action, Target: name, Result: audit.ResultOK, RequestID: requestID, Before: before, After: after,
		}); err != nil {
			return err
		}
		changed = true
		return nil
	})
	return changed, err
}
