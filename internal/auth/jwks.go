package auth

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/big"
	"net/http"
	"net/url"
	"sync"
	"time"
)

// JWKS timings of fuente §5.3 and S-07.
const (
	jwksTimeout    = 5 * time.Second
	jwksTTL        = 10 * time.Minute
	jwksMinRefresh = time.Minute // at most one download per minute, whatever triggers it
	jwksMaxBytes   = 1 << 20
)

var errNoKey = errors.New("auth: no JWKS key for this kid")

// JWKSConfig configures the key cache; tests shorten Timeout and pass the TLS test client (S-01).
type JWKSConfig struct {
	URL     string
	Client  *http.Client // nil = a client of its own
	Now     func() time.Time
	Log     *slog.Logger
	Timeout time.Duration // 0 = 5 s
}

// JWKS caches the public keys of JWT_JWKS_URL (D-13). It downloads lazily, so start-up and /readyz never
// depend on it (S-07); a failed download keeps the previous keys (CA-08.7).
type JWKS struct {
	cfg    JWKSConfig
	client *http.Client

	refresh sync.Mutex // one download at a time; waiters reuse its result
	mu      sync.RWMutex
	keys    map[string]any // kid → *rsa.PublicKey or *ecdsa.PublicKey
	fetched time.Time      // last successful download
	tried   time.Time      // last attempt, successful or not
}

// NewJWKS builds the cache; nothing is downloaded until the first token arrives.
func NewJWKS(c JWKSConfig) *JWKS {
	if c.Now == nil {
		c.Now = time.Now
	}
	if c.Timeout == 0 {
		c.Timeout = jwksTimeout
	}
	client := &http.Client{}
	if c.Client != nil {
		*client = *c.Client
	}
	// A redirect to plain http would let anyone on the path swap the keys (CA-27.8).
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if req.URL.Scheme != "https" || len(via) >= 10 {
			return errors.New("refused redirect")
		}
		return nil
	}
	return &JWKS{cfg: c, client: client}
}

// Key returns the key for kid, downloading again when the keys are 10 min old or kid is unknown, but
// never more than once a minute (CA-08.3).
func (j *JWKS) Key(ctx context.Context, kid string) (any, error) {
	if key, ok, fresh := j.lookup(kid); ok && fresh {
		return key, nil
	}
	j.refresh.Lock()
	defer j.refresh.Unlock()
	key, ok, fresh := j.lookup(kid) // another request may have downloaded meanwhile
	j.mu.RLock()
	tried := j.tried
	j.mu.RUnlock()
	if (!ok || !fresh) && (tried.IsZero() || j.cfg.Now().Sub(tried) >= jwksMinRefresh) {
		j.download(ctx)
		key, ok, _ = j.lookup(kid)
	}
	if !ok {
		return nil, errNoKey
	}
	return key, nil
}

func (j *JWKS) lookup(kid string) (key any, ok, fresh bool) {
	j.mu.RLock()
	defer j.mu.RUnlock()
	key, ok = j.keys[kid]
	return key, ok, j.keys != nil && j.cfg.Now().Sub(j.fetched) < jwksTTL
}

// download replaces the keys, or logs ERROR and keeps the old ones.
func (j *JWKS) download(ctx context.Context) {
	now := j.cfg.Now()
	j.mu.Lock()
	j.tried = now
	j.mu.Unlock()
	keys, err := j.fetch(ctx)
	if err != nil {
		j.cfg.Log.Error("jwks download failed, keeping the previous keys", "url", redactURL(j.cfg.URL), "error", err)
		return
	}
	j.mu.Lock()
	j.keys, j.fetched = keys, now
	j.mu.Unlock()
}

func (j *JWKS) fetch(ctx context.Context) (map[string]any, error) {
	// Its own deadline: the request that triggered it may hang up, the next ones still need the keys.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), j.cfg.Timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, j.cfg.URL, nil)
	if err != nil {
		return nil, errors.New("invalid JWKS URL") // the parse error quotes the URL
	}
	resp, err := j.client.Do(req)
	if err != nil {
		// url.Error quotes the URL with its user (only the password is masked): log the cause alone.
		if ue, ok := errors.AsType[*url.Error](err); ok {
			err = ue.Err
		}
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status %d", resp.StatusCode)
	}
	var set struct {
		Keys []jwk `json:"keys"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, jwksMaxBytes)).Decode(&set); err != nil {
		return nil, fmt.Errorf("decode: %w", err)
	}
	keys := map[string]any{}
	for _, k := range set.Keys {
		if key, err := k.publicKey(); err == nil {
			keys[k.Kid] = key
		}
	}
	if len(keys) == 0 {
		return nil, errors.New("no usable RSA or P-256 signing key")
	}
	return keys, nil
}

// jwk holds the fields of RFC 7517/7518 the gateway reads.
type jwk struct {
	Kty, Kid, Use, Crv, N, E, X, Y string
}

// publicKey parses RSA and P-256 keys with the stdlib; other types and encryption keys are skipped.
func (k jwk) publicKey() (any, error) {
	if k.Use != "" && k.Use != "sig" {
		return nil, errors.New("not a signing key")
	}
	dec := base64.RawURLEncoding.DecodeString
	switch k.Kty {
	case "RSA":
		n, errN := dec(k.N)
		e, errE := dec(k.E)
		if errN != nil || errE != nil || len(n) == 0 || len(e) == 0 || len(e) > 4 {
			return nil, errors.New("bad RSA key")
		}
		return &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: int(new(big.Int).SetBytes(e).Int64())}, nil
	case "EC":
		x, errX := dec(k.X)
		y, errY := dec(k.Y)
		if k.Crv != "P-256" || errX != nil || errY != nil || len(x) != 32 || len(y) != 32 {
			return nil, errors.New("bad EC key")
		}
		// Rejects points off the curve.
		return ecdsa.ParseUncompressedPublicKey(elliptic.P256(), append(append([]byte{4}, x...), y...))
	}
	return nil, errors.New("unsupported key type")
}

// redactURL keeps scheme, host and path: user, password and query may hold credentials (RNF-07).
func redactURL(s string) string {
	u, err := url.Parse(s)
	if err != nil {
		return "[REDACTED]"
	}
	return (&url.URL{Scheme: u.Scheme, Host: u.Host, Path: u.Path}).String()
}
