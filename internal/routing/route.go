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

// segment is one part of a pattern (catalog.Segment, CA-01.10); lits counts the characters it requires,
// the text before its first "{" and after its last "}", which decide the tie between placeholders (C-08):
// the text between placeholders takes anything, so counting it would put a pattern ahead of one inside it.
type segment struct {
	catalog.Segment
	lits int
}

// parsePattern returns the static prefix (everything before the first '{', RN-01) and the segments of a
// pattern, both without its trailing "/" (CA-01.13).
func parsePattern(pattern string) (prefix string, segs []segment) {
	prefix, _, _ = strings.Cut(catalog.TrimPatternSlash(pattern), "{")
	for _, s := range catalog.Segments(pattern) {
		segs = append(segs, segment{s, len(s.Lit) + len(s.Suf)})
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
		if !s.Matches(seg) {
			return false
		}
	}
	return true
}

// moreSpecific orders routes for lookup: longest static prefix, then more segments, then, from left to
// right, literals before placeholders and, between placeholders, more literal characters; the shape in
// byte order makes the order total (S-37), so equal shapes end up next to each other (B-24, C-05, C-07).
func moreSpecific(a, b Route) int {
	if c := cmp.Or(cmp.Compare(len(b.prefix), len(a.prefix)), cmp.Compare(len(b.segs), len(a.segs))); c != 0 {
		return c
	}
	for i := range a.segs {
		if c := cmp.Or(cmp.Compare(boolInt(a.segs[i].Placeholder), boolInt(b.segs[i].Placeholder)), cmp.Compare(b.segs[i].lits, a.segs[i].lits)); c != 0 {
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
