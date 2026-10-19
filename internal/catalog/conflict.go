package catalog

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
)

// ErrConflict marks a write that clashes with existing routes; the admin layer maps it to 409 (RN-27).
var ErrConflict = errors.New("conflict")

type conflictError string

func (e conflictError) Error() string        { return string(e) }
func (e conflictError) Is(target error) bool { return target == ErrConflict }

// nested reports whether one static prefix lies inside the other on a segment boundary; identical is not nested.
func nested(a, b string) bool {
	if len(a) > len(b) {
		a, b = b, a
	}
	return a != b && strings.HasPrefix(b, a) && (strings.HasSuffix(a, "/") || b[len(a)] == '/')
}

// conflicting returns the first service whose prefixes clash with own (RN-27): two prefixes nested on a
// segment boundary clash unless the side with the shorter one also has the deeper one, as a canary with
// the same spec does; then both compete by weight and neither takes the other's traffic.
func conflicting(own map[string]bool, others []servicePrefixes) string {
	for _, o := range others {
		for p := range own {
			for q := range o.prefixes {
				deeper, shorterSide := p, o.prefixes
				if len(q) > len(p) {
					deeper, shorterSide = q, own
				}
				if nested(p, q) && !shorterSide[deeper] {
					return o.service
				}
			}
		}
	}
	return ""
}

// overlapping returns, in order, the services that share a static prefix with own: the canaries between
// services that RN-27 accepts and the register token may not open on its own (RN-28). An accepted nesting
// needs no case of its own: its shorter side also has the deeper prefix, which both then share.
func overlapping(own map[string]bool, others []servicePrefixes) []string {
	var names []string
	for _, o := range others {
		for p := range own {
			if o.prefixes[p] {
				names = append(names, o.service)
				break
			}
		}
	}
	return names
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

// loadPrefixes returns the static prefixes of the service's routes and those of every other service,
// by service name.
func loadPrefixes(ctx context.Context, tx pgx.Tx, serviceID string) (map[string]bool, []servicePrefixes, error) {
	rows, err := tx.Query(ctx, `SELECT DISTINCT s.name, r.service_id = $1, split_part(r.path_pattern, '{', 1)
		FROM routes r JOIN services s ON s.id = r.service_id ORDER BY 1`, serviceID)
	if err != nil {
		return nil, nil, fmt.Errorf("catalog: load prefixes: %w", err)
	}
	defer rows.Close()
	own := map[string]bool{}
	var others []servicePrefixes
	for rows.Next() {
		var name, prefix string
		var mine bool
		if err := rows.Scan(&name, &mine, &prefix); err != nil {
			return nil, nil, fmt.Errorf("catalog: scan prefix: %w", err)
		}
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
