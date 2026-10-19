package auth

import (
	"context"
	"net/http"
	"time"

	"github.com/deivi/api-gateway/internal/apikeys"
	"github.com/deivi/api-gateway/internal/routing"
)

// APIKeyParam is the query parameter of fuente §5.4; the proxy strips it before forwarding (CA-09.6).
const APIKeyParam = "api_key"

// KeyLookup is satisfied by *apikeys.Store.
type KeyLookup interface {
	Lookup(ctx context.Context, hash string) (apikeys.Record, error)
	Touch(ctx context.Context, id string)
}

type apiKeyProvider struct {
	keys KeyLookup
	now  func() time.Time
}

// NewAPIKey is the apikey provider of fuente §5.4; now decides expiry (CA-22.4).
func NewAPIKey(keys KeyLookup, now func() time.Time) Provider {
	return &apiKeyProvider{keys: keys, now: now}
}

// Authenticate checks, in order: presence, existence, revocation, expiry, the key's service (403 before
// scopes, S-12) and scopes; only then is the use recorded.
func (p *apiKeyProvider) Authenticate(r *http.Request, rt *routing.Route) (Identity, error) {
	key := r.Header.Get("X-API-Key")
	if key == "" {
		key = r.URL.Query().Get(APIKeyParam)
	}
	if key == "" {
		return Identity{}, Unauthorized("missing API key")
	}
	if !apikeys.WellFormed(key) { // the same answer as an unknown key, without a lookup (H-41)
		return Identity{}, Unauthorized("invalid API key")
	}
	rec, err := p.keys.Lookup(r.Context(), apikeys.Hash(key))
	switch {
	case err != nil:
		return Identity{}, err
	case !rec.Found:
		return Identity{}, Unauthorized("invalid API key")
	case !rec.IsActive:
		return Identity{}, Unauthorized("API key is revoked")
	case rec.ExpiresAt != nil && !p.now().Before(*rec.ExpiresAt):
		return Identity{}, Unauthorized("API key is expired")
	case rec.ServiceID != "" && rec.ServiceID != rt.ServiceID:
		return Identity{}, Forbidden("API key not allowed for this service")
	case !HasScopes(rec.Scopes, rt.AuthScopes):
		// Checked here too, so a call refused for scopes does not count as a use.
		return Identity{}, Forbidden("insufficient scopes")
	}
	p.keys.Touch(r.Context(), rec.ID)
	return Identity{UserID: "apikey:" + rec.Name, Scopes: rec.Scopes, APIKeyID: rec.ID, KeyRPM: rec.RateLimitRPM}, nil
}
