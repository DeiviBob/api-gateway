package gateway

import (
	"log/slog"
	"net/http"
	"net/netip"

	"github.com/deivi/api-gateway/internal/routing"
)

// Tables gives the current route table; *routing.Reloader satisfies it.
type Tables interface {
	Current() *routing.Table
}

// NewHandler builds the public pipeline: Logging → RouteMatch → Proxy. The stages of
// later tasks (CORS, SizeLimit, Auth, RateLimit, Filters) slot in between, in that order.
func NewHandler(tables Tables, trusted []netip.Prefix, log *slog.Logger) http.Handler {
	return logging(log, routeMatch(tables, newProxy(trusted, log)))
}
