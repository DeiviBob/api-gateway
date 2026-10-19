package catalog

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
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

// Limits of the route fields stored in int4 columns (T-79); past them Postgres answered 500.
const (
	maxTimeoutMS  = 300_000 // 5 min, far over REQUEST_DEADLINE_MS
	maxRetryCount = 10
)

// unsupportedRouteFields are fields of CA-18.1 whose features come with T-49 and later (HU-34 to HU-39):
// refused instead of silently dropped.
var unsupportedRouteFields = []string{"host", "canary_match", "ip_allow", "ip_deny", "cache_enabled"}

// DecodeRoute applies the fields of a JSON body over in, one at a time, so a wrong type names its field
// (CA-18.2); the fields of later features are refused and unknown ones ignored.
func DecodeRoute(raw map[string]json.RawMessage, in *RouteInput) error {
	for _, f := range slices.Sorted(maps.Keys(raw)) {
		if slices.Contains(unsupportedRouteFields, f) {
			return validationError(fmt.Sprintf("field %q is not supported yet", f))
		}
	}
	for _, f := range slices.Sorted(maps.Keys(raw)) {
		field, _ := json.Marshal(map[string]json.RawMessage{f: raw[f]})
		if err := json.Unmarshal(field, in); err != nil {
			return validationError("invalid " + f)
		}
	}
	return nil
}

// hasNUL reports whether any of ss holds a NUL byte, which text and jsonb columns refuse.
func hasNUL(ss ...string) bool {
	return slices.ContainsFunc(ss, func(s string) bool { return strings.ContainsRune(s, 0) })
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
	if hasNUL(in.ServiceName) {
		return validationError("invalid service_name")
	}
	if !strings.HasPrefix(in.PathPattern, "/") || !validBraces(in.PathPattern) || !cleanSegments(in.PathPattern) || hasNUL(in.PathPattern) {
		return validationError("invalid path_pattern")
	}
	// ponytail: the core set mirrors what app registers in auth.Registry (catalog cannot import auth, which
	// imports routing → catalog); a new provider type adds its name here too.
	if !slices.Contains([]AuthType{AuthJWT, AuthAPIKey, AuthNone}, in.AuthType) {
		return validationError("invalid auth_type")
	}
	if in.Weight < 0 || in.Weight > 100 {
		return validationError("invalid weight")
	}
	for _, f := range []struct {
		name       string
		value, max int
	}{{"rate_limit_rpm", in.RateLimitRPM, math.MaxInt32}, {"timeout_ms", in.TimeoutMS, maxTimeoutMS}, {"retry_count", in.RetryCount, maxRetryCount}} {
		if f.value < 0 || f.value > f.max {
			return validationError("invalid " + f.name)
		}
	}
	if hasNUL(in.AuthScopes...) {
		return validationError("invalid auth_scopes")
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
	if slices.ContainsFunc(in.Filters, func(f Filter) bool {
		return strings.TrimSpace(f.Name) == "" || hasNUL(f.Name) || bytes.Contains(f.Args, []byte(`\u0000`))
	}) {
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
		if err := checkSamePattern(ctx, tx, serviceID, id, in); err != nil {
			return err
		}
		if err := checkPrefixConflicts(ctx, tx, serviceID); err != nil {
			return err
		}
		if err := checkAmbiguity(ctx, tx, serviceID, id); err != nil {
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

// checkSamePattern refuses a route of the service with the same methods whose pattern differs from in's only in
// the trailing "/" or the names of its placeholders (CA-18.3, C-07); the unique index already sees the rest.
// It runs after bumpVersion, so concurrent writers are serialized (S-35).
func checkSamePattern(ctx context.Context, tx pgx.Tx, serviceID, id string, in RouteInput) error {
	rows, err := tx.Query(ctx, `SELECT path_pattern FROM routes WHERE service_id = $1 AND id <> $2 AND allowed_methods = $3`,
		serviceID, id, in.AllowedMethods)
	if err != nil {
		return fmt.Errorf("catalog: load patterns of service %s: %w", serviceID, err)
	}
	patterns, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return fmt.Errorf("catalog: load patterns of service %s: %w", serviceID, err)
	}
	shape := PatternShape(in.PathPattern)
	if slices.ContainsFunc(patterns, func(p string) bool { return PatternShape(p) == shape }) {
		return conflictError("route already exists")
	}
	return nil
}

// editableRouteFields are the columns PATCH /gateway/routes/{id} may change (CA-18.4); anything else is
// refused (CA-18.5), including the upstream fields, which have their own endpoints (HU-19).
var editableRouteFields = []string{
	"path_pattern", "allowed_methods", "strip_prefix", "auth_type", "auth_scopes", "rate_limit_rpm", "timeout_ms",
	"retry_count", "filters", "weight",
}

const updateRoute = `
UPDATE routes SET path_pattern = $2, allowed_methods = $3, strip_prefix = $4, auth_type = $5, auth_scopes = $6,
       rate_limit_rpm = $7, timeout_ms = $8, retry_count = $9, filters = $10, weight = $11,
       pinned_fields = CASE WHEN source = 'openapi'
                            THEN (SELECT coalesce(array_agg(DISTINCT f ORDER BY f), '{}') FROM unnest(pinned_fields || $12::text[]) f)
                            ELSE pinned_fields END
 WHERE id = $1
RETURNING to_jsonb(routes.*)`

// UpdateRoute applies the sent fields over the stored route, validates the result like a create and, for a
// discovered route, pins the sent fields so the next register keeps them (CA-18.4, CA-17.7). It returns the
// route and the id of its audit row.
func (r *Registry) UpdateRoute(ctx context.Context, id string, patch map[string]json.RawMessage, actor, requestID string) (Route, string, error) {
	for field := range patch {
		if slices.Contains(unsupportedRouteFields, field) {
			return Route{}, "", validationError(fmt.Sprintf("field %q is not supported yet", field))
		}
	}
	for field := range patch {
		if !slices.Contains(editableRouteFields, field) {
			return Route{}, "", validationError(fmt.Sprintf("field %q is not editable", field)) // CA-18.5
		}
	}
	var route Route
	var auditID string
	err := db.InTx(ctx, r.DB, func(tx pgx.Tx) error {
		serviceID, before, err := lockRoute(ctx, tx, id)
		if err != nil {
			return err
		}
		cur, err := routeByID(ctx, tx, id)
		if err != nil {
			return err
		}
		in := RouteInput{
			ServiceName: cur.ServiceName, PathPattern: cur.PathPattern, AllowedMethods: cur.AllowedMethods,
			StripPrefix: cur.StripPrefix, AuthType: cur.AuthType, AuthScopes: cur.AuthScopes, RateLimitRPM: cur.RateLimitRPM,
			TimeoutMS: cur.TimeoutMS, RetryCount: cur.RetryCount, Weight: cur.Weight,
		}
		if err := json.Unmarshal(cur.Filters, &in.Filters); err != nil {
			return fmt.Errorf("catalog: decode filters of route %s: %w", id, err)
		}
		if err := DecodeRoute(patch, &in); err != nil {
			return err
		}
		if err := in.validate(); err != nil {
			return err
		}
		pinned := make([]string, 0, len(patch))
		for field := range patch {
			pinned = append(pinned, field)
		}
		var after []byte
		err = tx.QueryRow(ctx, updateRoute, id, in.PathPattern, in.AllowedMethods, in.StripPrefix, in.AuthType, in.AuthScopes,
			in.RateLimitRPM, in.TimeoutMS, in.RetryCount, in.Filters, in.Weight, pinned).Scan(&after)
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
			return conflictError("route already exists")
		}
		if err != nil {
			return fmt.Errorf("catalog: update route: %w", err)
		}
		if _, err := bumpVersion(ctx, tx); err != nil {
			return err
		}
		if err := checkSamePattern(ctx, tx, serviceID, id, in); err != nil {
			return err
		}
		if err := checkPrefixConflicts(ctx, tx, serviceID); err != nil {
			return err
		}
		if err := checkAmbiguity(ctx, tx, serviceID, id); err != nil {
			return err
		}
		if route, err = routeByID(ctx, tx, id); err != nil {
			return err
		}
		auditID, err = audit.Write(ctx, tx, audit.Entry{
			Actor: actor, Action: "route.update", Target: id, Result: audit.ResultOK, RequestID: requestID, Before: before, After: after,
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
// Removing a deep route can leave another service's prefix nested in this one, so RN-27 runs too (B-19).
func (r *Registry) DeleteRoute(ctx context.Context, id, actor, requestID string) (string, error) {
	var auditID string
	err := db.InTx(ctx, r.DB, func(tx pgx.Tx) error {
		// Same lock order as UpdateRoute (service, then route).
		var serviceID string
		err := tx.QueryRow(ctx, `SELECT service_id FROM routes WHERE id = $1`, id).Scan(&serviceID)
		if err == nil {
			_, err = tx.Exec(ctx, `SELECT 1 FROM services WHERE id = $1 FOR UPDATE`, serviceID)
		}
		var before []byte
		if err == nil {
			err = tx.QueryRow(ctx, `DELETE FROM routes WHERE id = $1 RETURNING to_jsonb(routes.*)`, id).Scan(&before)
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return notFoundError("route not found")
		}
		if err != nil {
			return fmt.Errorf("catalog: delete route: %w", err)
		}
		if _, err := bumpVersion(ctx, tx); err != nil {
			return err
		}
		if err := checkPrefixConflicts(ctx, tx, serviceID); err != nil {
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

// lockRoute locks the service of a route and then the route, the same order as CreateRoute, so the
// RN-27 check sees a stable catalog; it returns the service id and the row before the change.
func lockRoute(ctx context.Context, tx pgx.Tx, id string) (string, []byte, error) {
	var serviceID string
	var before []byte
	err := tx.QueryRow(ctx, `SELECT service_id FROM routes WHERE id = $1`, id).Scan(&serviceID)
	if err == nil {
		_, err = tx.Exec(ctx, `SELECT 1 FROM services WHERE id = $1 FOR UPDATE`, serviceID)
	}
	if err == nil {
		err = tx.QueryRow(ctx, `SELECT to_jsonb(routes.*) FROM routes WHERE id = $1 FOR UPDATE`, id).Scan(&before)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil, notFoundError("route not found")
	}
	if err != nil {
		return "", nil, fmt.Errorf("catalog: lock route: %w", err)
	}
	return serviceID, before, nil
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
