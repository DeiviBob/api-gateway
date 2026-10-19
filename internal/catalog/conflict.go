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

// ErrConflict marks a write that clashes with existing routes; the admin layer maps it to 409 (RN-27).
var ErrConflict = errors.New("conflict")

type conflictError string

func (e conflictError) Error() string        { return string(e) }
func (e conflictError) Is(target error) bool { return target == ErrConflict }

// prefixKey is what RN-27 compares of a pattern: its static prefix without the trailing "/" (CA-01.13), plus
// "{" when it ends inside a placeholder segment (/api/v{n} → "/api/v{"), which covers any path starting
// with it, not only those on a segment boundary (C-07).
func prefixKey(pattern string) string {
	pattern = TrimPatternSlash(pattern)
	prefix, _, ph := strings.Cut(pattern, "{")
	if ph && !strings.HasSuffix(prefix, "/") {
		return prefix + "{"
	}
	return prefix
}

// nested reports whether one prefix key lies inside the other; identical is not nested.
func nested(a, b string) bool {
	return a != b && (inside(a, b) || inside(b, a))
}

// inside reports whether paths under the prefix key q also fall under p: on a segment boundary or, when p
// ends inside a placeholder segment, with at least one more character in that segment (CA-01.10).
func inside(p, q string) bool {
	if base, open := strings.CutSuffix(p, "{"); open {
		return strings.HasPrefix(q, base) && len(q) > len(base) && q[len(base)] != '/'
	}
	return strings.HasPrefix(q, p) && (strings.HasSuffix(p, "/") || len(q) > len(p) && q[len(p)] == '/')
}

// conflicting returns the first service whose prefixes clash with own (RN-27): two nested prefixes clash
// unless the side with the shorter one also has the deeper one, as a canary with the same spec does; then
// both compete by weight and neither takes the other's traffic.
func conflicting(own map[string]bool, others []servicePrefixes) string {
	for _, o := range others {
		for p := range own {
			for q := range o.prefixes {
				if p != q && (inside(p, q) && !own[q] || inside(q, p) && !o.prefixes[p]) {
					return o.service
				}
			}
		}
	}
	return ""
}

// overlap is one prefix key that own shares with another service.
type overlap struct{ service, prefix string }

// overlapping returns, in order of service, the prefix keys own shares with other services: the canaries
// between services that RN-27 accepts and the register token may not open on its own, counted by pair
// (RN-28, CA-16.12). An accepted nesting needs no case of its own: its shorter side also has the deeper
// prefix, which both then share.
func overlapping(own map[string]bool, others []servicePrefixes) []overlap {
	var pairs []overlap
	for _, o := range others {
		for _, p := range slices.Sorted(maps.Keys(own)) {
			if o.prefixes[p] {
				pairs = append(pairs, overlap{o.service, p})
			}
		}
	}
	return pairs
}

type servicePrefixes struct {
	service  string
	prefixes map[string]bool
}

// checkPrefixConflicts compares the routes of the service with those of every other service, active or
// not (RN-27, S-33, S-34). Callers run it after bumpVersion: the config_state row lock serializes
// concurrent writers, so two nested writes cannot both pass (S-35).
func checkPrefixConflicts(ctx context.Context, tx pgx.Tx, serviceID string) error {
	own, others, err := loadPrefixes(ctx, tx, serviceID)
	if err != nil {
		return err
	}
	return conflictWith(own, others)
}

func conflictWith(own map[string]bool, others []servicePrefixes) error {
	if name := conflicting(own, others); name != "" {
		return conflictError(fmt.Sprintf("route conflicts with service %q", name))
	}
	return nil
}

// loadPrefixes returns the prefix keys of the service's routes and those of every other service, by
// service name.
func loadPrefixes(ctx context.Context, tx pgx.Tx, serviceID string) (map[string]bool, []servicePrefixes, error) {
	rows, err := tx.Query(ctx, `SELECT DISTINCT s.name, r.service_id = $1, r.path_pattern
		FROM routes r JOIN services s ON s.id = r.service_id ORDER BY 1`, serviceID)
	if err != nil {
		return nil, nil, fmt.Errorf("catalog: load prefixes: %w", err)
	}
	defer rows.Close()
	own := map[string]bool{}
	var others []servicePrefixes
	for rows.Next() {
		var name, pattern string
		var mine bool
		if err := rows.Scan(&name, &mine, &pattern); err != nil {
			return nil, nil, fmt.Errorf("catalog: scan prefix: %w", err)
		}
		prefix := prefixKey(pattern)
		switch {
		case mine:
			own[prefix] = true
		case len(others) == 0 || others[len(others)-1].service != name:
			others = append(others, servicePrefixes{name, map[string]bool{prefix: true}})
		default:
			others[len(others)-1].prefixes[prefix] = true
		}
	}
	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("catalog: load prefixes: %w", err)
	}
	return own, others, nil
}
