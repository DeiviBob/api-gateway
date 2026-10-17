package routing

import (
	"slices"
	"strings"
	"time"
)

// Route is one entry of the table. Later tasks add the proxy, auth and limit fields.
type Route struct {
	ID             string
	ServiceID      string
	ServiceActive  bool
	PathPattern    string
	AllowedMethods []string // empty = any method (CA-01.4)
	Weight         int
	CreatedAt      time.Time

	prefix string // static prefix of PathPattern, set by NewTable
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
	return len(r.AllowedMethods) == 0 ||
		slices.ContainsFunc(r.AllowedMethods, func(m string) bool { return strings.EqualFold(m, method) })
}
