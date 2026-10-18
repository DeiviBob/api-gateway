package auth

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

var (
	secret = []byte("0123456789abcdef0123456789abcdef")
	t0     = time.Date(2026, 10, 18, 12, 0, 0, 0, time.UTC)
)

func sign(t *testing.T, m jwt.SigningMethod, key any, claims jwt.MapClaims) string {
	t.Helper()
	s, err := jwt.NewWithClaims(m, claims).SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// valid are claims that pass with the clock at t0; cases change one thing.
func valid(extra jwt.MapClaims) jwt.MapClaims {
	c := jwt.MapClaims{"sub": "user-1", "exp": t0.Add(time.Hour).Unix()}
	for k, v := range extra {
		if v == nil {
			delete(c, k)
			continue
		}
		c[k] = v
	}
	return c
}

func bearer(t *testing.T, header string) *http.Request {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
	if header != "" {
		r.Header.Set("Authorization", header)
	}
	return r
}

func hmacJWT(iss, aud string) Provider {
	return NewJWT(JWTConfig{Secret: secret, Issuer: iss, Audience: aud, Now: func() time.Time { return t0 }})
}

func TestCA_08_1_ValidHMACToken(t *testing.T) {
	p := hmacJWT("", "")
	for name, c := range map[string]struct {
		claims jwt.MapClaims
		scopes []string
	}{
		"scopes list":  {valid(jwt.MapClaims{"scopes": []string{"read", "write"}}), []string{"read", "write"}},
		"scope string": {valid(jwt.MapClaims{"scope": "read  write"}), []string{"read", "write"}},
		"no scopes":    {valid(nil), nil},
	} {
		id, err := p.Authenticate(bearer(t, "Bearer "+sign(t, jwt.SigningMethodHS256, secret, c.claims)), nil)
		if err != nil || id.UserID != "user-1" || len(id.Scopes) != len(c.scopes) {
			t.Errorf("%s: %+v %v", name, id, err)
			continue
		}
		for i := range c.scopes {
			if id.Scopes[i] != c.scopes[i] {
				t.Errorf("%s: scopes %v, want %v", name, id.Scopes, c.scopes)
			}
		}
	}
}

func TestCA_08_4_AuthorizationHeaderShape(t *testing.T) {
	p := hmacJWT("", "")
	tok := sign(t, jwt.SigningMethodHS256, secret, valid(nil))
	for header, want := range map[string]string{
		"":                   "unauthorized: missing Authorization header",
		"Basic dXNlcjpwYXNz": "unauthorized: expected 'Bearer <token>'",
		"Bearer":             "unauthorized: expected 'Bearer <token>'",
		"Bearer ":            "unauthorized: expected 'Bearer <token>'",
		tok:                  "unauthorized: expected 'Bearer <token>'",
		"bEaReR " + tok:      "",
	} {
		_, err := p.Authenticate(bearer(t, header), nil)
		var ae *Error
		switch {
		case want == "" && err != nil:
			t.Errorf("%q: %v", header, err)
		case want != "" && (!errors.As(err, &ae) || ae.Status != http.StatusUnauthorized || err.Error() != want):
			t.Errorf("%q: %v, want %q", header, err, want)
		}
	}
}

func TestCA_08_5_InvalidTokens(t *testing.T) {
	p := hmacJWT("https://idp.example.com/", "api")
	ok := jwt.MapClaims{"iss": "https://idp.example.com/", "aud": "api"}
	with := func(extra jwt.MapClaims) jwt.MapClaims {
		c := valid(ok)
		for k, v := range extra {
			if v == nil {
				delete(c, k)
				continue
			}
			c[k] = v
		}
		return c
	}
	hs := func(c jwt.MapClaims) string { return sign(t, jwt.SigningMethodHS256, secret, c) }
	cases := map[string]struct {
		token string
		pass  bool
	}{
		"valid":            {hs(with(nil)), true},
		"exp 59 s ago":     {hs(with(jwt.MapClaims{"exp": t0.Add(-59 * time.Second).Unix()})), true},
		"nbf in 59 s":      {hs(with(jwt.MapClaims{"nbf": t0.Add(59 * time.Second).Unix()})), true},
		"aud in a list":    {hs(with(jwt.MapClaims{"aud": []string{"other", "api"}})), true},
		"alg none":         {sign(t, jwt.SigningMethodNone, jwt.UnsafeAllowNoneSignatureType, with(nil)), false},
		"alg HS512":        {sign(t, jwt.SigningMethodHS512, secret, with(nil)), false},
		"bad signature":    {sign(t, jwt.SigningMethodHS256, []byte("another-secret-another-secret-00"), with(nil)), false},
		"no exp":           {hs(with(jwt.MapClaims{"exp": nil})), false},
		"exp 61 s ago":     {hs(with(jwt.MapClaims{"exp": t0.Add(-61 * time.Second).Unix()})), false},
		"nbf in 61 s":      {hs(with(jwt.MapClaims{"nbf": t0.Add(61 * time.Second).Unix()})), false},
		"other iss":        {hs(with(jwt.MapClaims{"iss": "https://evil.example.com/"})), false},
		"no iss":           {hs(with(jwt.MapClaims{"iss": nil})), false},
		"other aud":        {hs(with(jwt.MapClaims{"aud": "web"})), false},
		"no aud":           {hs(with(jwt.MapClaims{"aud": nil})), false},
		"no sub":           {hs(with(jwt.MapClaims{"sub": nil})), false},
		"scopes not list":  {hs(with(jwt.MapClaims{"scopes": "read"})), false},
		"garbage":          {"not.a.jwt", false},
		"tampered payload": {hs(with(nil))[:20] + "x" + hs(with(nil))[21:], false},
	}
	for name, c := range cases {
		_, err := p.Authenticate(bearer(t, "Bearer "+c.token), nil)
		switch {
		case c.pass && err != nil:
			t.Errorf("%s: %v", name, err)
		case !c.pass && (err == nil || err.Error() != "unauthorized: invalid token"):
			t.Errorf("%s: err = %v, want invalid token", name, err)
		}
	}
}

func TestCA_08_6_IssuerAndAudienceOptionalWithHMAC(t *testing.T) {
	p := hmacJWT("", "")
	for _, c := range []jwt.MapClaims{valid(nil), valid(jwt.MapClaims{"iss": "anyone", "aud": "anything"})} {
		if _, err := p.Authenticate(bearer(t, "Bearer "+sign(t, jwt.SigningMethodHS256, secret, c)), nil); err != nil {
			t.Errorf("%v: %v", c, err)
		}
	}
}
