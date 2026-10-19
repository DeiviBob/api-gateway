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
	shape    string // catalog.PatternShape: routes with the same shape split by weight
	groupEnd int    // index past the last route with the same shape (groupEnds)
	filters  []Filter
}

// segment is one "/"-separated part of a pattern: a literal, or a placeholder segment that takes any path
// segment starting with lit (the text before its first "{"), ending with suf (the text after its last "}")
// and with at least one character between them (CA-01.10, C-07). lits counts its literal characters.
type segment struct {
	lit, suf string
	ph       bool
	lits     int
}

// parsePattern returns the static prefix (everything before the first '{', RN-01) and the segments of a
// pattern, both without its trailing "/" (CA-01.13).
func parsePattern(pattern string) (prefix string, segs []segment) {
	pattern = catalog.TrimPatternSlash(pattern)
	prefix, _, _ = strings.Cut(pattern, "{")
	parts := strings.Split(pattern, "/")
	if len(parts) > 1 && parts[len(parts)-1] == "" { // only the pattern "/"
		parts = parts[:len(parts)-1]
	}
	segs = make([]segment, 0, len(parts))
	for _, part := range parts {
		s := segment{lit: part}
		if open := strings.IndexByte(part, '{'); open >= 0 {
			s = segment{lit: part[:open], ph: true, lits: len(catalog.PatternShape(part)) - 2*strings.Count(part, "{")}
			if end := strings.LastIndexByte(part, '}'); end > open {
				s.suf = part[end+1:]
			}
		}
		segs = append(segs, s)
	}
	return prefix, segs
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
		if !s.matches(seg) {
			return false
		}
	}
	return true
}

func (s *segment) matches(seg string) bool {
	if !s.ph {
		return seg == s.lit
	}
	return len(seg) > len(s.lit)+len(s.suf) && strings.HasPrefix(seg, s.lit) && strings.HasSuffix(seg, s.suf)
}

// moreSpecific orders routes for lookup: longest static prefix, then more segments, then, from left to
// right, literals before placeholders and, between placeholders, more literal characters; the shape in
// byte order makes the order total (S-37), so equal shapes end up next to each other (B-24, C-05, C-07).
func moreSpecific(a, b Route) int {
	if c := cmp.Or(cmp.Compare(len(b.prefix), len(a.prefix)), cmp.Compare(len(b.segs), len(a.segs))); c != 0 {
		return c
	}
	for i := range a.segs {
		if c := cmp.Or(cmp.Compare(boolInt(a.segs[i].ph), boolInt(b.segs[i].ph)), cmp.Compare(b.segs[i].lits, a.segs[i].lits)); c != 0 {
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
