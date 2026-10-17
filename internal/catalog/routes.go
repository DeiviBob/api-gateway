package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/deivi/api-gateway/internal/audit"
	"github.com/deivi/api-gateway/internal/platform/db"
)

// ErrNotFound marks a missing service or route; the admin layer maps it to 404 (CA-18.8).
var ErrNotFound = errors.New("not found")

type notFoundError string

func (e notFoundError) Error() string        { return string(e) }
func (e notFoundError) Is(target error) bool { return target == ErrNotFound }

// uniqueViolation is the SQLSTATE of the UNIQUE (service_id, path_pattern, allowed_methods) index.
const uniqueViolation = "23505"

// Filter is one entry of routes.filters; unknown names are ignored by the pipeline (CA-11.4).
type Filter struct {
	Name string          `json:"name"`
	Args json.RawMessage `json:"args,omitempty"`
}

// RouteInput is the body of POST /gateway/routes. NewRouteInput fills the defaults, so the JSON
// decode only overwrites what was sent.
type RouteInput struct {
	ServiceName    string   `json:"service_name"`
	PathPattern    string   `json:"path_pattern"`
	AllowedMethods []string `json:"allowed_methods"`
	StripPrefix    bool     `json:"strip_prefix"`
	AuthType       AuthType `json:"auth_type"`
	AuthScopes     []string `json:"auth_scopes"`
	RateLimitRPM   int      `json:"rate_limit_rpm"`
	TimeoutMS      int      `json:"timeout_ms"`
	RetryCount     int      `json:"retry_count"`
	Filters        []Filter `json:"filters"`
	Weight         int      `json:"weight"`
}

// NewRouteInput returns the defaults of fuente §3, which mirror the column defaults of 00001_init.
func NewRouteInput() RouteInput {
	return RouteInput{StripPrefix: true, AuthType: AuthJWT, TimeoutMS: 5000, RetryCount: 2, Weight: 100}
}

// validate checks the fields of CA-18.2 and stores the methods uppercase, without repeats and sorted,
// so the unique index sees a set (CA-18.3).
func (in *RouteInput) validate() error {
	in.ServiceName, in.PathPattern = strings.TrimSpace(in.ServiceName), strings.TrimSpace(in.PathPattern)
	if in.ServiceName == "" || in.PathPattern == "" {
		return validationError("invalid request body") // CA-18.8
	}
	if !strings.HasPrefix(in.PathPattern, "/") {
		return validationError("invalid path_pattern")
	}
	// shortcut: fixed core set; check against the auth provider registry once it exists (T-25).
	if !slices.Contains([]AuthType{AuthJWT, AuthAPIKey, AuthNone}, in.AuthType) {
		return validationError("invalid auth_type")
	}
	if in.Weight < 0 || in.Weight > 100 {
		return validationError("invalid weight")
	}
	for _, f := range []struct {
		name  string
		value int
	}{{"rate_limit_rpm", in.RateLimitRPM}, {"timeout_ms", in.TimeoutMS}, {"retry_count", in.RetryCount}} {
		if f.value < 0 {
			return validationError("invalid " + f.name)
		}
	}
	methods := make([]string, 0, len(in.AllowedMethods))
	for _, m := range in.AllowedMethods {
		m = strings.ToUpper(strings.TrimSpace(m))
		if m == "" || strings.ContainsFunc(m, func(c rune) bool { return c < 'A' || c > 'Z' }) {
			return validationError("invalid allowed_methods")
		}
		methods = append(methods, m)
	}
	slices.Sort(methods)
	in.AllowedMethods = slices.Compact(methods)
	if slices.ContainsFunc(in.Filters, func(f Filter) bool { return strings.TrimSpace(f.Name) == "" }) {
		return validationError("invalid filters")
	}
	// A JSON null must not reach the NOT NULL columns.
	if in.AuthScopes == nil {
		in.AuthScopes = []string{}
	}
	if in.Filters == nil {
		in.Filters = []Filter{}
	}
	return nil
}

const insertRoute = `
INSERT INTO routes (service_id, source, path_pattern, upstream_url, upstream_urls, allowed_methods, strip_prefix,
                    auth_type, auth_scopes, rate_limit_rpm, timeout_ms, retry_count, filters, weight)
SELECT id, 'manual', $2, upstream_url, ARRAY[upstream_url], $3, $4, $5, $6, $7, $8, $9, $10, $11
  FROM services WHERE id = $1
RETURNING id, to_jsonb(routes.*)`

// CreateRoute adds a manual route whose upstream is the service's (CA-18.1). Like Register, it runs
// in one transaction with the version bump, the RN-27 check and the audit row, and returns that row's id.
func (r *Registry) CreateRoute(ctx context.Context, in RouteInput, actor, requestID string) (Route, string, error) {
	if err := in.validate(); err != nil {
		return Route{}, "", err
	}
	var route Route
	var auditID string
	err := db.InTx(ctx, r.DB, func(tx pgx.Tx) error {
		var serviceID string
		err := tx.QueryRow(ctx, `SELECT id FROM services WHERE name = $1 FOR UPDATE`, in.ServiceName).Scan(&serviceID)
		if errors.Is(err, pgx.ErrNoRows) {
			return notFoundError(fmt.Sprintf("service %q not found", in.ServiceName))
		}
		if err != nil {
			return fmt.Errorf("catalog: lock service %q: %w", in.ServiceName, err)
		}
		var id string
		var after []byte
		err = tx.QueryRow(ctx, insertRoute, serviceID, in.PathPattern, in.AllowedMethods, in.StripPrefix, in.AuthType,
			in.AuthScopes, in.RateLimitRPM, in.TimeoutMS, in.RetryCount, in.Filters, in.Weight).Scan(&id, &after)
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
			return conflictError("route already exists")
		}
		if err != nil {
			return fmt.Errorf("catalog: insert route: %w", err)
		}
		if _, err := bumpVersion(ctx, tx); err != nil {
			return err
		}
		if err := checkPrefixConflicts(ctx, tx, serviceID); err != nil {
			return err
		}
		if route, err = routeByID(ctx, tx, id); err != nil {
			return err
		}
		auditID, err = audit.Write(ctx, tx, audit.Entry{
			Actor: actor, Action: "route.create", Target: id, Result: audit.ResultOK, RequestID: requestID, After: after,
		})
		return err
	})
	if err != nil {
		return Route{}, "", err
	}
	return route, auditID, nil
}

// DeleteRoute removes a route of any source and returns the id of its audit row (CA-18.6).
// A discovered one comes back on the next register while the spec still declares it.
func (r *Registry) DeleteRoute(ctx context.Context, id, actor, requestID string) (string, error) {
	var auditID string
	err := db.InTx(ctx, r.DB, func(tx pgx.Tx) error {
		var before []byte
		err := tx.QueryRow(ctx, `DELETE FROM routes WHERE id = $1 RETURNING to_jsonb(routes.*)`, id).Scan(&before)
		if errors.Is(err, pgx.ErrNoRows) {
			return notFoundError("route not found")
		}
		if err != nil {
			return fmt.Errorf("catalog: delete route: %w", err)
		}
		if _, err := bumpVersion(ctx, tx); err != nil {
			return err
		}
		auditID, err = audit.Write(ctx, tx, audit.Entry{
			Actor: actor, Action: "route.delete", Target: id, Result: audit.ResultOK, RequestID: requestID, Before: before,
		})
		return err
	})
	return auditID, err
}

// MarkAuditError records that a saved change did not reach this instance's table (S-04).
func (r *Registry) MarkAuditError(ctx context.Context, auditID string) error {
	return db.InTx(ctx, r.DB, func(tx pgx.Tx) error { return audit.MarkError(ctx, tx, auditID) })
}

// routeByID reads one route through routeView, the same mapping the table is built from.
func routeByID(ctx context.Context, q Querier, id string) (Route, error) {
	var raw []byte
	if err := q.QueryRow(ctx, `SELECT json_agg(x) FROM (`+routeView+` WHERE r.id = $1) x`, id).Scan(&raw); err != nil {
		return Route{}, fmt.Errorf("catalog: read route: %w", err)
	}
	routes, err := decodeRoutes(raw)
	if err != nil {
		return Route{}, err
	}
	if len(routes) != 1 {
		return Route{}, fmt.Errorf("catalog: read route %s: %d rows", id, len(routes))
	}
	return routes[0], nil
}
