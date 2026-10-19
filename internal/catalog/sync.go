package catalog

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
)

// updateDiscovered refreshes the spec fields of an existing discovered route, except the pinned ones
// (CA-17.7). weight is not a spec field: it keeps whatever it has (CA-17.8). The path_pattern takes the
// spec's, which may only rename placeholders (C-08).
const updateDiscovered = `
UPDATE routes r SET
    path_pattern   = CASE WHEN 'path_pattern'   = ANY(r.pinned_fields) THEN r.path_pattern   ELSE $8 END,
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

// insertDiscovered creates a route of the spec with the service's initial_weight (CA-17.8); syncDiscovered
// already skipped the operations a manual route has (CA-17.9).
const insertDiscovered = `
INSERT INTO routes (service_id, source, path_pattern, upstream_url, upstream_urls, allowed_methods,
                    strip_prefix, auth_type, auth_scopes, rate_limit_rpm, timeout_ms, retry_count, filters, weight)
SELECT id, 'openapi', $2, upstream_url, ARRAY[upstream_url], $3, true, $4, $5, $6, $7, $8, $9, initial_weight
  FROM services WHERE id = $1`

// storedRoute is a route of the service as syncDiscovered compares it.
type storedRoute struct {
	id, pattern string
	source      Source
	methods     []string
}

// syncDiscovered makes the discovered routes of a service match the spec, inside the register
// transaction (CA-17.7 to CA-17.11): a route is its pattern (CA-02.1, so renaming a placeholder keeps it)
// plus method, so a new prefix means new routes (CA-17.10). Manual routes are never changed or deleted; an
// operation with the pattern of one and a method in common is skipped and reported in the returned
// warnings (CA-17.9, C-08).
func syncDiscovered(ctx context.Context, tx pgx.Tx, serviceID, prefix string, found []DiscoveredRoute) ([]string, error) {
	rows, err := tx.Query(ctx, `SELECT id, source, path_pattern, allowed_methods FROM routes WHERE service_id = $1 ORDER BY id`, serviceID)
	if err != nil {
		return nil, fmt.Errorf("catalog: load routes of the service: %w", err)
	}
	stored, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (storedRoute, error) {
		var r storedRoute
		return r, row.Scan(&r.id, &r.source, &r.pattern, &r.methods)
	})
	if err != nil {
		return nil, fmt.Errorf("catalog: load routes of the service: %w", err)
	}
	existing := map[string]string{}
	var manual []storedRoute
	var gone []string // ids to delete
	for _, r := range stored {
		key := strings.Join(r.methods, ",") + " " + PatternShape(r.pattern)
		switch _, dup := existing[key]; {
		case r.source == SourceManual:
			manual = append(manual, r)
		case dup: // two routes of one pattern, stored before C-08: the spec keeps one
			gone = append(gone, r.id)
		default:
			existing[key] = r.id
		}
	}

	// One batch, one round trip, for up to maxOperations writes (T-78).
	var batch pgx.Batch
	var warnings []string
	for _, d := range found {
		pattern := withPrefix(prefix, d.PathPattern)
		key := strings.Join(d.AllowedMethods, ",") + " " + PatternShape(pattern)
		if i := slices.IndexFunc(manual, func(m storedRoute) bool {
			return PatternShape(m.pattern) == PatternShape(pattern) && shareMethod(m.methods, d.AllowedMethods, false)
		}); i >= 0 {
			warnings = append(warnings, fmt.Sprintf("operation %s %s clashes with manual route %s %s; not created",
				d.Method, d.PathPattern, strings.Join(manual[i].methods, ","), manual[i].pattern))
			continue
		}
		if id, ok := existing[key]; ok {
			delete(existing, key)
			batch.Queue(updateDiscovered, id, d.AuthType, d.AuthScopes, d.RateLimitRPM, d.TimeoutMS, d.RetryCount, d.Filters, pattern)
			continue
		}
		batch.Queue(insertDiscovered, serviceID, pattern, d.AllowedMethods, d.AuthType, d.AuthScopes,
			d.RateLimitRPM, d.TimeoutMS, d.RetryCount, d.Filters)
	}
	if gone = append(gone, slices.Collect(maps.Values(existing))...); len(gone) > 0 { // no longer in the spec
		batch.Queue(`DELETE FROM routes WHERE id = ANY($1::uuid[])`, gone)
	}
	if err := tx.SendBatch(ctx, &batch).Close(); err != nil {
		return nil, fmt.Errorf("catalog: sync discovered routes: %w", err)
	}
	return warnings, nil
}
