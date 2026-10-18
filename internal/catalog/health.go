package catalog

import (
	"context"
	"encoding/json"
	"fmt"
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
