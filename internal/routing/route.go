package routing

import (
	"cmp"
	"strings"

	"github.com/deivi/api-gateway/internal/catalog"
)

// Route is one entry of the table: the stored route plus what lookup precomputes.
type Route struct {
	catalog.Route

	prefix   string // static prefix of PathPattern, set by NewTable
	segs     []segment
	trailing bool   // the pattern ends with "/": the path needs that slash
	shape    string // the pattern without the names of its placeholders: routes with the same shape split by weight
	groupEnd int    // index past the last route with the same shape (groupEnds)
	filters  []Filter
}

// segment is one "/"-separated part of a pattern: a literal, or a placeholder that takes any non-empty
// path segment starting with lit, the text before its "{" (CA-01.10).
type segment struct {
	lit string
	ph  bool
}

// staticPrefix is everything before the first '{' (RN-01).
func staticPrefix(pattern string) string {
	prefix, _, _ := strings.Cut(pattern, "{")
	return prefix
}

// parsePattern splits a pattern into segments. What follows a "{" in its segment is ignored, as is its name.
func parsePattern(pattern string) (segs []segment, trailing bool, shape string) {
	parts := strings.Split(pattern, "/")
	if len(parts) > 1 && parts[len(parts)-1] == "" {
		parts, trailing = parts[:len(parts)-1], true
	}
	var b strings.Builder
	for i, part := range parts {
		s := segment{lit: part}
		if lit, _, ph := strings.Cut(part, "{"); ph {
			s = segment{lit: lit, ph: true}
		}
		segs = append(segs, s)
		if i > 0 {
			b.WriteByte('/')
		}
		b.WriteString(s.lit)
		if s.ph {
			b.WriteString("{}")
		}
	}
	if trailing {
		b.WriteByte('/')
	}
	return segs, trailing, b.String()
}

// matches reports whether path falls under the route's pattern, whatever its method (CA-01.10): each
// pattern segment matches the path's, which may have more.
func (r *Route) matches(path string) bool {
	if !strings.HasPrefix(path, r.prefix) {
		return false
	}
	rest, more := path, true
	for _, s := range r.segs {
		if !more {
			return false
		}
		var seg string
		seg, rest, more = strings.Cut(rest, "/")
		if s.ph && (seg == "" || !strings.HasPrefix(seg, s.lit)) || !s.ph && seg != s.lit {
			return false
		}
	}
	return more || !r.trailing
}

// moreSpecific orders routes for lookup: longest static prefix, then more segments, then a trailing
// slash, then literals before placeholders (and longer literals in placeholders) from left to right;
// the shape makes the order total, so equal shapes end up next to each other (B-24, C-05).
func moreSpecific(a, b Route) int {
	if c := cmp.Or(cmp.Compare(len(b.prefix), len(a.prefix)), cmp.Compare(len(b.segs), len(a.segs))); c != 0 {
		return c
	}
	if a.trailing != b.trailing {
		if a.trailing {
			return -1
		}
		return 1
	}
	for i := range a.segs {
		if c := cmp.Or(cmp.Compare(boolInt(a.segs[i].ph), boolInt(b.segs[i].ph)), cmp.Compare(len(b.segs[i].lit), len(a.segs[i].lit))); c != 0 {
			return c
		}
	}
	return strings.Compare(a.shape, b.shape)
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
