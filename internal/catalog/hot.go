package catalog

import (
	"context"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/deivi/api-gateway/internal/audit"
	"github.com/deivi/api-gateway/internal/platform/db"
)

// SetWeight changes the canary weight of a route (CA-19.1) and returns the id of its audit row.
func (r *Registry) SetWeight(ctx context.Context, id string, weight int, actor, requestID string) (string, error) {
	if weight < 0 || weight > 100 {
		return "", validationError("weight must be between 0 and 100")
	}
	return r.hotWrite(ctx, id, "route.update_weight", "weight", `weight = $3`, weight, actor, requestID)
}

// SetRateLimit changes the requests per minute of a route; 0 turns the limit off (CA-19.2).
func (r *Registry) SetRateLimit(ctx context.Context, id string, rpm int, actor, requestID string) (string, error) {
	if rpm < 0 {
		return "", validationError("invalid rate_limit_rpm")
	}
	return r.hotWrite(ctx, id, "route.update_rate_limit", "rate_limit_rpm", `rate_limit_rpm = $3`, rpm, actor, requestID)
}

// ReplaceUpstreams replaces the instances of a route; upstream_url becomes the first one (CA-19.3).
func (r *Registry) ReplaceUpstreams(ctx context.Context, id string, urls []string, actor, requestID string) (string, error) {
	if len(urls) == 0 {
		return "", validationError("upstream_urls cannot be empty")
	}
	if slices.ContainsFunc(urls, func(u string) bool { return !validUpstreamURL(u) }) {
		return "", validationError("invalid upstream_urls")
	}
	return r.hotWrite(ctx, id, "route.replace_upstreams", "upstream_urls",
		`upstream_urls = $3, upstream_url = ($3::text[])[1]`, urls, actor, requestID)
}

// pinField adds $2 to pinned_fields of a discovered route, so the next register keeps the change (CA-17.7).
const pinField = `pinned_fields = CASE WHEN source = 'openapi'
	THEN (SELECT array_agg(DISTINCT f ORDER BY f) FROM unnest(pinned_fields || $2::text) f) ELSE pinned_fields END`

// hotWrite sets one field of a route ($3 in set) in the usual transaction: service then route lock,
// change, version bump and audit row. The path does not change, so RN-27 cannot break.
func (r *Registry) hotWrite(ctx context.Context, id, action, field, set string, value any, actor, requestID string) (string, error) {
	var auditID string
	err := db.InTx(ctx, r.DB, func(tx pgx.Tx) error {
		_, before, err := lockRoute(ctx, tx, id)
		if err != nil {
			return err
		}
		var after []byte
		if err := tx.QueryRow(ctx, `UPDATE routes SET `+set+`, `+pinField+` WHERE id = $1 RETURNING to_jsonb(routes.*)`,
			id, field, value).Scan(&after); err != nil {
			return fmt.Errorf("catalog: %s: %w", action, err)
		}
		if _, err := bumpVersion(ctx, tx); err != nil {
			return err
		}
		auditID, err = audit.Write(ctx, tx, audit.Entry{
			Actor: actor, Action: action, Target: id, Result: audit.ResultOK, RequestID: requestID, Before: before, After: after,
		})
		return err
	})
	return auditID, err
}
