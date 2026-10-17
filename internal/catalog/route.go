package catalog

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// Route is a route as stored, plus the service fields the proxy needs; routing embeds it in its table.
// Later tasks add the auth, limit and resilience fields.
type Route struct {
	ID             string
	ServiceID      string
	ServiceName    string
	ServiceActive  bool
	PublicPrefix   string // of the service; "" = none
	PathPattern    string
	AllowedMethods []string // empty = any method (CA-01.4)
	UpstreamURL    string
	StripPrefix    bool
	Weight         int
	CreatedAt      time.Time
}

// Querier is satisfied by *pgxpool.Pool and pgx.Tx.
type Querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// One statement, so the version and the routes come from the same snapshot.
const loadActive = `
SELECT c.version, x.id, x.service_id, x.name, x.public_prefix, x.path_pattern, x.allowed_methods,
       x.upstream_url, x.strip_prefix, x.weight, x.created_at
  FROM config_state c
  LEFT JOIN (SELECT r.id::text, r.service_id::text, s.name, coalesce(s.public_prefix, '') AS public_prefix,
                    r.path_pattern, r.allowed_methods, r.upstream_url, r.strip_prefix, r.weight, r.created_at
               FROM routes r JOIN services s ON s.id = r.service_id
              WHERE s.is_active) x ON true
 WHERE c.id = 1`

// LoadActive returns the global config version and the routes of active services (CA-01.6, CA-25.6).
func LoadActive(ctx context.Context, q Querier) (int64, []Route, error) {
	rows, err := q.Query(ctx, loadActive)
	if err != nil {
		return 0, nil, fmt.Errorf("catalog: load routes: %w", err)
	}
	defer rows.Close()
	var version int64
	var routes []Route
	for rows.Next() {
		var id, serviceID, name, prefix, pattern, upstream *string
		var methods []string
		var strip *bool
		var weight *int
		var created *time.Time
		if err := rows.Scan(&version, &id, &serviceID, &name, &prefix, &pattern, &methods, &upstream, &strip, &weight, &created); err != nil {
			return 0, nil, fmt.Errorf("catalog: scan route: %w", err)
		}
		if id == nil { // no active routes: only the version row
			continue
		}
		routes = append(routes, Route{
			ID: *id, ServiceID: *serviceID, ServiceName: *name, ServiceActive: true, PublicPrefix: *prefix,
			PathPattern: *pattern, AllowedMethods: methods, UpstreamURL: *upstream, StripPrefix: *strip,
			Weight: *weight, CreatedAt: *created,
		})
	}
	if err := rows.Err(); err != nil {
		return 0, nil, fmt.Errorf("catalog: load routes: %w", err)
	}
	return version, routes, nil
}
