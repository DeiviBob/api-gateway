package auth

import (
	"net/http"

	"github.com/deivi/api-gateway/internal/routing"
)

// Core auth types; they match catalog's AuthType values.
const (
	None   = "none" // public routes: no credential, no identity (CA-10.1)
	JWT    = "jwt"
	APIKey = "apikey"
)

// Registry maps auth types to providers. It is filled at start-up and only read afterwards.
type Registry struct {
	providers map[string]Provider
}

// NewRegistry knows only "none"; app registers jwt and apikey.
func NewRegistry() *Registry {
	return &Registry{providers: map[string]Provider{}}
}

// Register adds or replaces the provider of authType; call it before serving.
func (reg *Registry) Register(authType string, p Provider) { reg.providers[authType] = p }

// Has reports whether routes may use authType.
func (reg *Registry) Has(authType string) bool {
	_, ok := reg.providers[authType]
	return authType == None || ok
}

// Authenticate runs the route's provider and the scope check (fuente §5.2). ok is false for "none", which
// skips the stage entirely; an unknown type fails closed (CA-10.2, RN-03).
func (reg *Registry) Authenticate(r *http.Request, rt *routing.Route) (id Identity, ok bool, err error) {
	authType := string(rt.AuthType)
	if authType == None {
		return Identity{}, false, nil
	}
	p, found := reg.providers[authType]
	if !found {
		return Identity{}, false, Unauthorized("unsupported auth type")
	}
	if id, err = p.Authenticate(r, rt); err != nil {
		return Identity{}, false, err
	}
	if !HasScopes(id.Scopes, rt.AuthScopes) {
		return Identity{}, false, Forbidden("insufficient scopes")
	}
	return id, true, nil
}
