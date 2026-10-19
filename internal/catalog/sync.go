package catalog

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
)

// updateDiscovered refreshes the spec fields of an existing discovered route, except the pinned ones
// (CA-17.7). weight is not a spec field: it keeps whatever it has (CA-17.8).
const updateDiscovered = `
UPDATE routes r SET
    strip_prefix   = CASE WHEN 'strip_prefix'   = ANY(r.pinned_fields) THEN r.strip_prefix   ELSE true END,
    auth_type      = CASE WHEN 'auth_type'      = ANY(r.pinned_fields) THEN r.auth_type      ELSE $2 END,
    auth_scopes    = CASE WHEN 'auth_scopes'    = ANY(r.pinned_fields) THEN r.auth_scopes    ELSE $3 END,
    rate_limit_rpm = CASE WHEN 'rate_limit_rpm' = ANY(r.pinned_fields) THEN r.rate_limit_rpm ELSE $4 END,
    timeout_ms     = CASE WHEN 'timeout_ms'     = ANY(r.pinned_fields) THEN r.timeout_ms     ELSE $5 END,
    retry_count    = CASE WHEN 'retry_count'    = ANY(r.pinned_fields) THEN r.retry_count    ELSE $6 END,
    filters        = CASE WHEN 'filters'        = ANY(r.pinned_fields) THEN r.filters        ELSE $7 END,
    upstream_urls  = CASE WHEN 'upstream_urls'  = ANY(r.pinned_fields) THEN r.upstream_urls  ELSE ARRAY[s.upstream_url] END,
    upstream_url   = CASE WHEN 'upstream_urls'  = ANY(r.pinned_fields) THEN r.upstream_url   ELSE s.upstream_url END
  FROM services s
 WHERE r.id = $1 AND s.id = r.service_id`

// insertDiscovered creates a route of the spec with the service's initial_weight (CA-17.8). It does
// nothing, and returns no row, when a manual route of the service already has its path and methods.
const insertDiscovered = `
INSERT INTO routes (service_id, source, path_pattern, upstream_url, upstream_urls, allowed_methods,
                    strip_prefix, auth_type, auth_scopes, rate_limit_rpm, timeout_ms, retry_count, filters, weight)
SELECT id, 'openapi', $2, upstream_url, ARRAY[upstream_url], $3, true, $4, $5, $6, $7, $8, $9, initial_weight
  FROM services WHERE id = $1
ON CONFLICT (service_id, path_pattern, allowed_methods) DO NOTHING
RETURNING id`

// syncDiscovered makes the discovered routes of a service match the spec, inside the register
// transaction (CA-17.7 to CA-17.11): a route is its path_pattern plus method, so a new prefix means new
// routes (CA-17.10). Manual routes are never changed or deleted; an operation that clashes with one is
// skipped and reported in the returned warnings (CA-17.9).
func syncDiscovered(ctx context.Context, tx pgx.Tx, serviceID, prefix string, found []DiscoveredRoute) ([]string, error) {
	rows, err := tx.Query(ctx, `SELECT array_to_string(allowed_methods, ',') || ' ' || path_pattern, id
		FROM routes WHERE service_id = $1 AND source = 'openapi'`, serviceID)
	if err != nil {
		return nil, fmt.Errorf("catalog: load discovered routes: %w", err)
	}
	stale, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (struct{ key, id string }, error) {
		var r struct{ key, id string }
		return r, row.Scan(&r.key, &r.id)
	})
	if err != nil {
		return nil, fmt.Errorf("catalog: load discovered routes: %w", err)
	}
	existing := make(map[string]string, len(stale))
	for _, r := range stale {
		existing[r.key] = r.id
	}

	// One batch, one round trip, for up to maxOperations writes (T-78); each result is read in order.
	var batch pgx.Batch
	var warnings []string
	for _, d := range found {
		pattern := withPrefix(prefix, d.PathPattern)
		key := strings.Join(d.AllowedMethods, ",") + " " + pattern
		if id, ok := existing[key]; ok {
			delete(existing, key)
			batch.Queue(updateDiscovered, id, d.AuthType, d.AuthScopes, d.RateLimitRPM, d.TimeoutMS, d.RetryCount, d.Filters)
			continue
		}
		batch.Queue(insertDiscovered, serviceID, pattern, d.AllowedMethods, d.AuthType, d.AuthScopes,
			d.RateLimitRPM, d.TimeoutMS, d.RetryCount, d.Filters).QueryRow(func(row pgx.Row) error {
			var id string
			if err := row.Scan(&id); errors.Is(err, pgx.ErrNoRows) {
				warnings = append(warnings, fmt.Sprintf("operation %s %s clashes with manual route %s; not created",
					d.Method, d.PathPattern, key))
			} else if err != nil {
				return fmt.Errorf("insert route %s: %w", key, err)
			}
			return nil
		})
	}
	if len(existing) > 0 { // no longer in the spec
		batch.Queue(`DELETE FROM routes WHERE id = ANY($1::uuid[])`, slices.Collect(maps.Values(existing)))
	}
	if err := tx.SendBatch(ctx, &batch).Close(); err != nil {
		return nil, fmt.Errorf("catalog: sync discovered routes: %w", err)
	}
	return warnings, nil
}
