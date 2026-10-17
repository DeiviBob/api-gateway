package catalog

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// Route is a route as stored; routing embeds it in its table. Later tasks add the proxy, auth and limit fields.
type Route struct {
	ID             string
	ServiceID      string
	ServiceActive  bool
	PathPattern    string
	AllowedMethods []string // empty = any method (CA-01.4)
	Weight         int
	CreatedAt      time.Time
}

// Querier is satisfied by *pgxpool.Pool and pgx.Tx.
type Querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// One statement, so the version and the routes come from the same snapshot.
const loadActive = `
SELECT c.version, x.id, x.service_id, x.path_pattern, x.allowed_methods, x.weight, x.created_at
  FROM config_state c
  LEFT JOIN (SELECT r.id::text, r.service_id::text, r.path_pattern, r.allowed_methods, r.weight, r.created_at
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
		var id, serviceID, pattern *string
		var methods []string
		var weight *int
		var created *time.Time
		if err := rows.Scan(&version, &id, &serviceID, &pattern, &methods, &weight, &created); err != nil {
			return 0, nil, fmt.Errorf("catalog: scan route: %w", err)
		}
		if id == nil { // no active routes: only the version row
			continue
		}
		routes = append(routes, Route{
			ID: *id, ServiceID: *serviceID, ServiceActive: true, PathPattern: *pattern,
			AllowedMethods: methods, Weight: *weight, CreatedAt: *created,
		})
	}
	if err := rows.Err(); err != nil {
		return 0, nil, fmt.Errorf("catalog: load routes: %w", err)
	}
	return version, routes, nil
}
