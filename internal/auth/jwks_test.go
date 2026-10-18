package auth

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// idp is a fake identity provider: it serves a JWKS over TLS and counts the downloads.
type idp struct {
	srv   *httptest.Server
	hits  atomic.Int32
	mu    sync.Mutex
	keys  []map[string]string
	down  atomic.Bool
	clock time.Time
	log   bytes.Buffer
}

func newIDP(t *testing.T) *idp {
	t.Helper()
	p := &idp{clock: t0}
	p.srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		p.hits.Add(1)
		if p.down.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		p.mu.Lock()
		defer p.mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": p.keys})
	}))
	t.Cleanup(p.srv.Close)
	return p
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func (p *idp) addRSA(t *testing.T, kid string) *rsa.PrivateKey {
	t.Helper()
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.keys = append(p.keys, map[string]string{"kty": "RSA", "kid": kid, "use": "sig", "n": b64(k.N.Bytes()), "e": b64(big.NewInt(int64(k.E)).Bytes())})
	return k
}

func (p *idp) addEC(t *testing.T, kid string) *ecdsa.PrivateKey {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := k.PublicKey.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.keys = append(p.keys, map[string]string{"kty": "EC", "kid": kid, "crv": "P-256", "x": b64(raw[1:33]), "y": b64(raw[33:])})
	return k
}

func (p *idp) now() time.Time { p.mu.Lock(); defer p.mu.Unlock(); return p.clock }

func (p *idp) advance(d time.Duration) { p.mu.Lock(); defer p.mu.Unlock(); p.clock = p.clock.Add(d) }

func (p *idp) jwks(url string) *JWKS {
	return NewJWKS(JWKSConfig{URL: url, Client: p.srv.Client(), Now: p.now, Log: slog.New(slog.NewJSONHandler(&p.log, nil)), Timeout: 200 * time.Millisecond})
}

func (p *idp) provider() Provider {
	return NewJWT(JWTConfig{Keys: p.jwks(p.srv.URL), Issuer: "https://idp.example.com/", Audience: "api", Now: p.now})
}

func (p *idp) token(t *testing.T, m jwt.SigningMethod, key any, kid string, extra jwt.MapClaims) string {
	t.Helper()
	c := jwt.MapClaims{"sub": "user-1", "iss": "https://idp.example.com/", "aud": "api", "exp": p.now().Add(time.Hour).Unix()}
	for k, v := range extra {
		if v == nil {
			delete(c, k)
			continue
		}
		c[k] = v
	}
	tok := jwt.NewWithClaims(m, c)
	tok.Header["kid"] = kid
	s, err := tok.SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func authErr(t *testing.T, p Provider, token string) error {
	t.Helper()
	_, err := p.Authenticate(bearer(t, "Bearer "+token), nil)
	return err
}

func TestCA_08_2_RS256AndES256ByKid(t *testing.T) {
	p := newIDP(t)
	rk, ek := p.addRSA(t, "rsa-1"), p.addEC(t, "ec-1")
	prov := p.provider()
	if err := authErr(t, prov, p.token(t, jwt.SigningMethodRS256, rk, "rsa-1", nil)); err != nil {
		t.Errorf("RS256: %v", err)
	}
	if err := authErr(t, prov, p.token(t, jwt.SigningMethodES256, ek, "ec-1", nil)); err != nil {
		t.Errorf("ES256: %v", err)
	}
	other, _ := rsa.GenerateKey(rand.Reader, 2048)
	for name, tok := range map[string]string{
		"key of another kid": p.token(t, jwt.SigningMethodRS256, rk, "ec-1", nil),
		"unknown signer":     p.token(t, jwt.SigningMethodRS256, other, "rsa-1", nil),
		"HS256 with the n":   p.token(t, jwt.SigningMethodHS256, []byte(p.keys[0]["n"]), "rsa-1", nil),
		"no kid":             p.token(t, jwt.SigningMethodRS256, rk, "", nil),
	} {
		if err := authErr(t, prov, tok); err == nil || err.Error() != "unauthorized: invalid token" {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestCA_08_3_RefreshEveryTenMinutesAndOnUnknownKidOncePerMinute(t *testing.T) {
	p := newIDP(t)
	rk := p.addRSA(t, "rsa-1")
	prov := p.provider()
	use := func(kid string, key any) error {
		return authErr(t, prov, p.token(t, jwt.SigningMethodRS256, key, kid, nil))
	}
	if err := use("rsa-1", rk); err != nil || p.hits.Load() != 1 {
		t.Fatalf("first use: %v, %d downloads", err, p.hits.Load())
	}
	p.advance(10*time.Minute - time.Second)
	if _ = use("rsa-1", rk); p.hits.Load() != 1 {
		t.Errorf("before 10 min: %d downloads", p.hits.Load())
	}
	p.advance(time.Second)
	if err := use("rsa-1", rk); err != nil || p.hits.Load() != 2 {
		t.Errorf("at 10 min: %v, %d downloads", err, p.hits.Load())
	}

	nk := p.addRSA(t, "rsa-2") // the IdP rotates in a new key
	p.advance(30 * time.Second)
	if err := use("rsa-2", nk); err == nil || p.hits.Load() != 2 {
		t.Errorf("unknown kid 30 s after a download: %v, %d downloads", err, p.hits.Load())
	}
	p.advance(30 * time.Second)
	if err := use("rsa-2", nk); err != nil || p.hits.Load() != 3 {
		t.Errorf("unknown kid 1 min after a download: %v, %d downloads", err, p.hits.Load())
	}
	p.advance(10 * time.Second)
	if _ = use("rsa-9", nk); p.hits.Load() != 3 {
		t.Errorf("second unknown kid within the minute: %d downloads", p.hits.Load())
	}
}

func TestCA_08_7_JWKSDownKeepsOldKeys(t *testing.T) {
	p := newIDP(t)
	rk := p.addRSA(t, "rsa-1")
	prov := p.provider()
	tok := func() string { return p.token(t, jwt.SigningMethodRS256, rk, "rsa-1", nil) }
	if err := authErr(t, prov, tok()); err != nil {
		t.Fatal(err)
	}
	p.down.Store(true)
	p.advance(11 * time.Minute)
	if err := authErr(t, prov, tok()); err != nil {
		t.Errorf("refresh failed: old keys not used: %v", err)
	}
	if p.hits.Load() != 2 || !strings.Contains(p.log.String(), `"level":"ERROR"`) {
		t.Errorf("%d downloads, log %s", p.hits.Load(), p.log.String())
	}
	// A JWKS that never answers in time counts as down too.
	slow := httptest.NewTLSServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
	defer slow.Close()
	never := NewJWT(JWTConfig{Keys: p.jwks(slow.URL), Issuer: "https://idp.example.com/", Audience: "api", Now: p.now})
	start := time.Now()
	if err := authErr(t, never, tok()); err == nil || err.Error() != "unauthorized: invalid token" {
		t.Errorf("never downloaded: %v", err)
	}
	if time.Since(start) > 2*time.Second {
		t.Errorf("download not bounded by the timeout: %v", time.Since(start))
	}
}

func TestCA_08_5_JWKSAlwaysRequiresIssuerAndAudience(t *testing.T) {
	p := newIDP(t)
	rk := p.addRSA(t, "rsa-1")
	prov := p.provider()
	for name, extra := range map[string]jwt.MapClaims{
		"no iss": {"iss": nil}, "no aud": {"aud": nil}, "other iss": {"iss": "https://evil/"}, "other aud": {"aud": "web"},
	} {
		if err := authErr(t, prov, p.token(t, jwt.SigningMethodRS256, rk, "rsa-1", extra)); err == nil {
			t.Errorf("%s passed", name)
		}
	}
}

func TestJWKSDefaultTimeoutAndHTTPSRedirectsOnly(t *testing.T) {
	if jwksTimeout != 5*time.Second || jwksTTL != 10*time.Minute || jwksMinRefresh != time.Minute {
		t.Errorf("constants changed: %v %v %v", jwksTimeout, jwksTTL, jwksMinRefresh)
	}
	plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"keys":[]}`))
	}))
	defer plain.Close()
	p := newIDP(t)
	redirect := httptest.NewTLSServer(http.RedirectHandler(plain.URL, http.StatusFound))
	defer redirect.Close()
	j := NewJWKS(JWKSConfig{URL: redirect.URL, Client: redirect.Client(), Now: p.now, Log: slog.New(slog.NewJSONHandler(&p.log, nil))})
	if _, err := j.Key(t.Context(), "x"); err == nil {
		t.Error("followed a redirect to http")
	}
	if !strings.Contains(p.log.String(), "redirect") {
		t.Errorf("log = %s", p.log.String())
	}
}

// RNF-07: neither the user nor the password of JWT_JWKS_URL reaches the logs, even through url.Error.
func TestJWKSLogsHideURLCredentials(t *testing.T) {
	ln, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close() // nothing listens there now
	p := newIDP(t)
	j := p.jwks("https://jwksuser:jwkspass@" + addr + "/keys?token=jwksquery")
	if _, err := j.Key(t.Context(), "x"); err == nil {
		t.Fatal("no error from a closed port")
	}
	logs := p.log.String()
	for _, secret := range []string{"jwksuser", "jwkspass", "jwksquery"} {
		if strings.Contains(logs, secret) {
			t.Errorf("log contains %q: %s", secret, logs)
		}
	}
	if !strings.Contains(logs, addr) {
		t.Errorf("log lost the host: %s", logs)
	}
}
