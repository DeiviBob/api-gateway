package gateway

import (
	"net/http"
	"slices"
	"strings"

	"github.com/deivi/api-gateway/internal/auth"
	"github.com/deivi/api-gateway/internal/routing"
)

// Identity headers the upstream trusts; only the gateway may set them (RN-09).
const (
	userIDHeader     = "X-User-ID"
	userScopesHeader = "X-User-Scopes"
)

// applyFilters works on the outgoing headers: it first drops the identity headers the client sent
// (CA-11.1), then runs the route's filters in order; unknown names and unusable args are ignored (CA-11.4).
func applyFilters(h http.Header, filters []routing.Filter, in *http.Request) {
	for k := range h {
		if isIdentityHeader(k) {
			delete(h, k)
		}
	}
	for _, f := range filters {
		name := f.Args["name"]
		switch f.Name {
		case "AddRequestHeader":
			if value := f.Args["value"]; validHeader(name, value) {
				h.Set(name, value)
			}
		case "RemoveRequestHeader":
			h.Del(name)
		case "InjectUserHeaders":
			if id, ok := auth.FromContext(in.Context()); ok {
				h.Set(userIDHeader, id.UserID)
				h.Set(userScopesHeader, strings.Join(id.Scopes, " "))
			}
		}
	}
}

// sendable reports whether InjectUserHeaders, if the route has it, can send id: net/http refuses a header
// value with control characters, and the failed attempt would count against the upstream (B-42).
func sendable(r *routing.Route, id auth.Identity) bool {
	if !slices.ContainsFunc(r.RequestFilters(), func(f routing.Filter) bool { return f.Name == "InjectUserHeaders" }) {
		return true
	}
	return validHeader(userIDHeader, id.UserID) && validHeader(userScopesHeader, strings.Join(id.Scopes, " "))
}

// isIdentityHeader also matches the "_" spellings (X_User_ID), which WSGI, PHP and Rack read as the
// same HTTP_X_USER_ID variable (B-25).
func isIdentityHeader(k string) bool {
	return equalFoldDash(k, userIDHeader) || equalFoldDash(k, userScopesHeader)
}

// equalFoldDash is strings.EqualFold with "_" in k standing for "-", without building a new string (H-55).
func equalFoldDash(k, name string) bool {
	if len(k) != len(name) {
		return false
	}
	for i := range len(k) {
		c := k[i]
		if c == '_' {
			c = '-'
		}
		if lowerASCII(c) != lowerASCII(name[i]) {
			return false
		}
	}
	return true
}

func lowerASCII(c byte) byte {
	if 'A' <= c && c <= 'Z' {
		return c + 'a' - 'A'
	}
	return c
}

// validHeader keeps a filter from breaking the request: a token name and a value without control
// characters, or the transport would fail the whole request (RFC 9110 §5.1, §5.5).
func validHeader(name, value string) bool {
	if name == "" || strings.ContainsFunc(name, func(c rune) bool {
		return c <= ' ' || c >= 0x7f || strings.ContainsRune(`"(),/:;<=>?@[\]{}`, c)
	}) {
		return false
	}
	return !strings.ContainsFunc(value, func(c rune) bool { return (c < ' ' && c != '\t') || c == 0x7f })
}
