package auth

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/deivi/api-gateway/internal/routing"
)

// clockLeeway is the tolerance on exp and nbf (fuente §5.3).
const clockLeeway = 60 * time.Second

// JWTConfig selects how tokens are verified.
type JWTConfig struct {
	Secret   []byte // HMAC-SHA256 (JWT_SECRET); ignored when Keys is set
	Keys     *JWKS  // RS256/ES256 keys of JWT_JWKS_URL
	Issuer   string // empty = iss not checked (only allowed with HMAC: config requires both with JWKS, CA-27.9)
	Audience string // empty = aud not checked (idem)
	Now      func() time.Time
}

type jwtProvider struct {
	parser *jwt.Parser
	secret []byte
	keys   *JWKS
}

// NewJWT is the jwt provider: the algorithm is pinned, exp is required and both exp and nbf get 60 s of
// leeway (CA-08.5); iss and aud are checked when configured.
func NewJWT(c JWTConfig) Provider {
	now := c.Now
	if now == nil {
		now = time.Now
	}
	methods := []string{jwt.SigningMethodHS256.Alg()} // never none, never another HMAC size
	if c.Keys != nil {
		methods = []string{jwt.SigningMethodRS256.Alg(), jwt.SigningMethodES256.Alg()}
	}
	opts := []jwt.ParserOption{
		jwt.WithValidMethods(methods),
		jwt.WithExpirationRequired(),
		jwt.WithLeeway(clockLeeway),
		jwt.WithTimeFunc(now),
	}
	if c.Issuer != "" {
		opts = append(opts, jwt.WithIssuer(c.Issuer))
	}
	if c.Audience != "" {
		opts = append(opts, jwt.WithAudience(c.Audience))
	}
	return &jwtProvider{parser: jwt.NewParser(opts...), secret: c.Secret, keys: c.Keys}
}

// keyFunc gives the HMAC secret, or the JWKS key named by the token's kid. The library checks that the
// key type matches the pinned algorithm, so an RSA key never verifies an HS256 token.
func (p *jwtProvider) keyFunc(ctx context.Context) jwt.Keyfunc {
	if p.keys == nil {
		return func(*jwt.Token) (any, error) { return p.secret, nil }
	}
	return func(t *jwt.Token) (any, error) {
		kid, _ := t.Header["kid"].(string)
		return p.keys.Key(ctx, kid)
	}
}

// claims are the registered claims plus the two scope forms of fuente §5.3.
type claims struct {
	jwt.RegisteredClaims
	Scopes []string `json:"scopes"`
	Scope  string   `json:"scope"`
}

func (p *jwtProvider) Authenticate(r *http.Request, _ *routing.Route) (Identity, error) {
	token, err := bearerToken(r)
	if err != nil {
		return Identity{}, err
	}
	var c claims
	if _, err := p.parser.ParseWithClaims(token, &c, p.keyFunc(r.Context())); err != nil || c.Subject == "" {
		// The cause stays out of the response; a token without sub has no user to rate limit or log.
		return Identity{}, Unauthorized("invalid token")
	}
	scopes := c.Scopes
	if len(scopes) == 0 {
		scopes = strings.Fields(c.Scope)
	}
	return Identity{UserID: c.Subject, Scopes: scopes}, nil
}

// bearerToken reads Authorization: Bearer <token>, with the scheme case-insensitive (CA-08.4).
func bearerToken(r *http.Request) (string, error) {
	header := r.Header.Get("Authorization")
	if header == "" {
		return "", Unauthorized("missing Authorization header")
	}
	scheme, token, ok := strings.Cut(header, " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") || token == "" {
		return "", Unauthorized("expected 'Bearer <token>'")
	}
	return token, nil
}
