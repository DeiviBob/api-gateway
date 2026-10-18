package auth

import (
	"context"
	"net/http"

	"github.com/deivi/api-gateway/internal/routing"
)

// Identity is the authenticated caller; RateLimit, Filters and logs read it from the context (CA-10.5).
type Identity struct {
	UserID   string // sub, or "apikey:<name>"
	Scopes   []string
	APIKeyID string // empty unless an API key authenticated
	KeyRPM   int    // the consumer's own limit (API keys)
}

// Provider is the contract of fuente §5.1: request + route → identity or error. A *Error is answered
// as is; any other error is an internal failure.
type Provider interface {
	Authenticate(r *http.Request, rt *routing.Route) (Identity, error)
}

// Error is a rejected request: the pipeline answers Status with Error() as the body (RN-23).
type Error struct {
	Status int
	Reason string
}

func (e *Error) Error() string { return "unauthorized: " + e.Reason }

// Unauthorized is a 401 with its reason, e.g. "invalid token".
func Unauthorized(reason string) error {
	return &Error{Status: http.StatusUnauthorized, Reason: reason}
}

// Forbidden is a 403: the caller is known but may not use the route.
func Forbidden(reason string) error { return &Error{Status: http.StatusForbidden, Reason: reason} }

type identityKey struct{}

// WithIdentity stores the caller for the later stages.
func WithIdentity(ctx context.Context, id Identity) context.Context {
	return context.WithValue(ctx, identityKey{}, id)
}

// FromContext returns the caller; false when the route needs no auth or nobody authenticated.
func FromContext(ctx context.Context) (Identity, bool) {
	id, ok := ctx.Value(identityKey{}).(Identity)
	return id, ok
}
