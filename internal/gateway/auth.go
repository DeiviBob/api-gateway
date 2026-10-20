package gateway

import (
	"errors"
	"log/slog"
	"net/http"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"github.com/deivi/api-gateway/internal/auth"
	"github.com/deivi/api-gateway/internal/platform/httpx"
)

// authenticate runs the route's provider: a rejection is answered with its status and reason (RN-23),
// any other failure is a 500 that logs the cause; on success the identity goes into the context.
func authenticate(reg *auth.Registry, log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m := r.Context().Value(matchKey{}).(match)
		id, ok, err := authenticateTraced(reg, r, m)
		if ok && err == nil && !sendable(m.route, id) { // checked here, since the proxy cannot refuse it (B-42)
			err = auth.Unauthorized("invalid token")
		}
		var rejected *auth.Error
		switch {
		case errors.As(err, &rejected):
			httpx.Error(w, r, rejected.Status, rejected.Error())
			return
		case err != nil:
			log.Error("auth failed", "request_id", httpx.RequestID(r.Context()), "route_id", m.route.ID, "error", err)
			httpx.Error(w, r, http.StatusInternalServerError, "internal error")
			return
		}
		if ok {
			stateOf(r.Context()).userID = id.UserID
			r = r.WithContext(auth.WithIdentity(r.Context(), id))
		}
		next.ServeHTTP(w, r)
	})
}

// authenticateTraced runs the provider inside the Auth span (CA-31.3); "none" has no work and no span.
func authenticateTraced(reg *auth.Registry, r *http.Request, m match) (auth.Identity, bool, error) {
	if string(m.route.AuthType) == auth.None {
		return reg.Authenticate(r, m.route)
	}
	ctx, span := startSpan(r.Context(), "auth", trace.WithAttributes(attribute.String("gateway.auth_type", string(m.route.AuthType))))
	id, ok, err := reg.Authenticate(r.WithContext(ctx), m.route)
	endSpan(span, err)
	return id, ok, err
}
