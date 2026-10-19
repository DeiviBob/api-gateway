package admin

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"net/http"
	"strings"

	"github.com/deivi/api-gateway/internal/catalog"
	"github.com/deivi/api-gateway/internal/platform/httpx"
)

type role string

// The role name is also the audit actor (RN-06).
const (
	roleAdmin    role = catalog.AdminActor // the actor catalog exempts from the limits of RN-28 (H-66)
	roleReadonly role = "readonly"
	roleRegister role = "register"
)

// Tokens are the configured credentials; an empty one disables its role (CA-24.5).
type Tokens struct {
	Admin, Readonly, Register string
}

// roleOf compares the SHA-256 of the token against every configured token with
// subtle.ConstantTimeCompare and never returns early, so neither the matching role
// nor the token length shows in the timing (CA-24.6).
func (t Tokens) roleOf(token string) (role, bool) {
	got := sha256.Sum256([]byte(token))
	var found role
	for _, c := range []struct {
		r   role
		tok string
	}{{roleAdmin, t.Admin}, {roleReadonly, t.Readonly}, {roleRegister, t.Register}} {
		want := sha256.Sum256([]byte(c.tok))
		if subtle.ConstantTimeCompare(got[:], want[:]) == 1 && c.tok != "" {
			found = c.r
		}
	}
	return found, found != ""
}

// authenticate resolves the Authorization header to a role, or returns why it cannot (CA-24.1).
func (t Tokens) authenticate(header string) (role, string) {
	if header == "" {
		return "", "missing Authorization header"
	}
	scheme, token, ok := strings.Cut(header, " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") || token == "" {
		return "", "expected 'Bearer <token>'"
	}
	ro, ok := t.roleOf(token)
	if !ok {
		return "", "invalid token"
	}
	return ro, ""
}

type roleKey struct{}

// roleFrom returns the role authenticated by requireRole.
func roleFrom(r *http.Request) role {
	ro, _ := r.Context().Value(roleKey{}).(role)
	return ro
}

const registerPath = "/gateway/register"

// requireRole authenticates the bearer token and applies RN-13: admin can do everything,
// readonly only GET, register only POST /gateway/register.
func requireRole(tokens Tokens, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ro, reason := tokens.authenticate(r.Header.Get("Authorization"))
		if reason != "" {
			httpx.Error(w, r, http.StatusUnauthorized, "unauthorized: "+reason)
			return
		}
		switch {
		case ro == roleReadonly && r.Method != http.MethodGet:
			httpx.Error(w, r, http.StatusForbidden, "forbidden: read-only token")
			return
		case ro == roleRegister && (r.Method != http.MethodPost || r.URL.Path != registerPath):
			httpx.Error(w, r, http.StatusForbidden, "forbidden: register-only token")
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), roleKey{}, ro)))
	})
}
