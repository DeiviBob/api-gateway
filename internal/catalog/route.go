package catalog

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// AuthType names the provider that authenticates a route (fuente §5.1).
type AuthType string

// The core auth types; unknown ones fail closed at request time (CA-10.2).
const (
	AuthJWT    AuthType = "jwt"
	AuthAPIKey AuthType = "apikey"
	AuthNone   AuthType = "none"
)

// Source tells how a route was born (RN-08).
type Source string

// Route sources.
const (
	SourceOpenAPI Source = "openapi"
	SourceManual  Source = "manual"
)

// Route is a route as stored, plus the service fields the gateway needs; routing embeds it in its table
// and GET /gateway/routes serves it as is (CA-18.7). The JSON names are the columns of routeView.
type Route struct {
	ID                  string          `json:"id"`
	ServiceID           string          `json:"service_id"`
	ServiceName         string          `json:"service_name"`
	ServiceActive       bool            `json:"-"`
	PublicPrefix        string          `json:"public_prefix"` // of the service; "" = none
	Source              Source          `json:"source"`
	PathPattern         string          `json:"path_pattern"`
	UpstreamURL         string          `json:"upstream_url"`
	UpstreamURLs        []string        `json:"upstream_urls"`
	AllowedMethods      []string        `json:"allowed_methods"` // empty = any method (CA-01.4)
	StripPrefix         bool            `json:"strip_prefix"`
	AuthType            AuthType        `json:"auth_type"`
	AuthScopes          []string        `json:"auth_scopes"`
	RateLimitRPM        int             `json:"rate_limit_rpm"`
	TimeoutMS           int             `json:"timeout_ms"`
	RetryCount          int             `json:"retry_count"`
	Filters             json.RawMessage `json:"filters"`
	Weight              int             `json:"weight"`
	PinnedFields        []string        `json:"pinned_fields"`
	CreatedAt           time.Time       `json:"created_at"`
	CBMaxFailures       int             `json:"cb_max_failures"`
	CBCooldownSeconds   int             `json:"cb_cooldown_seconds"`
	HealthFailThreshold int             `json:"health_fail_threshold"`
	APIVersion          string          `json:"api_version"`
}

// Querier is satisfied by *pgxpool.Pool and pgx.Tx.
type Querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// routeView is the one mapping from columns to Route; callers append their WHERE.
const routeView = `
SELECT r.id, r.service_id, s.name AS service_name, coalesce(s.public_prefix, '') AS public_prefix, r.source,
       r.path_pattern, r.upstream_url, r.upstream_urls, r.allowed_methods, r.strip_prefix, r.auth_type,
       r.auth_scopes, r.rate_limit_rpm, r.timeout_ms, r.retry_count, r.filters, r.weight, r.pinned_fields,
       r.created_at, s.cb_max_failures, s.cb_cooldown_seconds, s.health_fail_threshold, s.api_version
  FROM routes r JOIN services s ON s.id = r.service_id`

// One statement, so the version and the routes come from the same snapshot.
const loadActive = `SELECT c.version, coalesce((SELECT json_agg(x) FROM (` + routeView + ` WHERE s.is_active) x), '[]')
  FROM config_state c WHERE c.id = 1`

// LoadActive returns the global config version and the routes of active services (CA-01.6, CA-25.6).
func LoadActive(ctx context.Context, q Querier) (int64, []Route, error) {
	var version int64
	var raw []byte
	if err := q.QueryRow(ctx, loadActive).Scan(&version, &raw); err != nil {
		return 0, nil, fmt.Errorf("catalog: load routes: %w", err)
	}
	routes, err := decodeRoutes(raw)
	if err != nil {
		return 0, nil, err
	}
	for i := range routes {
		routes[i].ServiceActive = true
	}
	return version, routes, nil
}

// decodeRoutes reads a json_agg of routeView.
func decodeRoutes(raw []byte) ([]Route, error) {
	var routes []Route
	if err := json.Unmarshal(raw, &routes); err != nil {
		return nil, fmt.Errorf("catalog: decode routes: %w", err)
	}
	for i := range routes {
		routes[i].CreatedAt = routes[i].CreatedAt.UTC() // RN-21, whatever the session time zone
	}
	return routes, nil
}

// ConfigVersion reads the global config version alone: the cheap check before a backup reload (D-06).
func ConfigVersion(ctx context.Context, q Querier) (int64, error) {
	var v int64
	if err := q.QueryRow(ctx, `SELECT version FROM config_state WHERE id = 1`).Scan(&v); err != nil {
		return 0, fmt.Errorf("catalog: read config version: %w", err)
	}
	return v, nil
}
