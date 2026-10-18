package routing

import (
	"strings"

	"github.com/deivi/api-gateway/internal/catalog"
)

// Route is one entry of the table: the stored route plus what lookup precomputes.
type Route struct {
	catalog.Route

	prefix   string // static prefix of PathPattern, set by NewTable
	groupEnd int    // index past the last route with the same prefix (groupEnds)
	filters  []Filter
}

// staticPrefix is everything before the first '{' (RN-01).
func staticPrefix(pattern string) string {
	prefix, _, _ := strings.Cut(pattern, "{")
	return prefix
}

func (r *Route) matches(method, path string) bool {
	if !strings.HasPrefix(path, r.prefix) {
		return false
	}
	// The prefix must end on a segment boundary (CA-01.2).
	if rest := path[len(r.prefix):]; rest != "" && !strings.HasSuffix(r.prefix, "/") && rest[0] != '/' {
		return false
	}
	return r.acceptsMethod(method)
}
