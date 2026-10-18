package gateway

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/deivi/api-gateway/internal/catalog"
)

const fixedAllowHeaders = "Authorization, Content-Type, X-API-Key, X-Request-Id, Accept, Origin"

func corsHandler(t *testing.T, origins ...string) (http.Handler, *seen) {
	t.Helper()
	url, got := upstream(t)
	h, _ := newHandlerOpts(t, Options{CORSOrigins: origins, CORSAllowHeaders: []string{"X-Tenant-Id", "X-Trace"}},
		catalog.Route{ID: "a", PathPattern: "/api", UpstreamURL: url})
	return h, got
}

func withOrigin(o string) func(*http.Request) {
	return func(r *http.Request) { r.Header.Set("Origin", o) }
}

func TestCA_06_1_NoOriginNoCORSHeaders(t *testing.T) {
	h, _ := corsHandler(t, "https://app.example.com")
	w := do(h, "GET", "/api/x")
	if w.Code != http.StatusTeapot {
		t.Fatalf("status = %d", w.Code)
	}
	for k := range w.Header() {
		if strings.HasPrefix(k, "Access-Control-") || k == "Vary" {
			t.Errorf("unexpected CORS header %s", k)
		}
	}
}

func TestCA_06_2_OriginNotAllowed(t *testing.T) {
	h, got := corsHandler(t, "https://app.example.com")
	for _, m := range []string{"GET", "OPTIONS"} {
		got.URI = ""
		w := do(h, m, "/api/x", withOrigin("https://evil.example.com"))
		if w.Code != http.StatusForbidden || w.Body.String() != "origin not allowed\n" || got.URI != "" {
			t.Errorf("%s: %d %q (upstream %q)", m, w.Code, w.Body.String(), got.URI)
		}
		if w.Header().Get("Access-Control-Allow-Origin") != "" {
			t.Errorf("%s: rejected origin got Allow-Origin", m)
		}
	}
	// No CORS_ORIGINS: every cross-origin call is rejected.
	h, _ = corsHandler(t)
	if w := do(h, "GET", "/api/x", withOrigin("https://app.example.com")); w.Code != http.StatusForbidden {
		t.Errorf("empty CORS_ORIGINS: %d", w.Code)
	}
}

func TestCA_06_3_AllowedOriginHeaders(t *testing.T) {
	h, _ := corsHandler(t, "https://app.example.com")
	for _, path := range []string{"/api/x", "/missing"} { // also on the gateway's own errors
		w := do(h, "GET", path, withOrigin("https://app.example.com"))
		want := map[string]string{
			"Access-Control-Allow-Origin":  "https://app.example.com",
			"Access-Control-Allow-Headers": fixedAllowHeaders + ", X-Tenant-Id, X-Trace",
			"Access-Control-Allow-Methods": "GET, POST, PUT, PATCH, DELETE, OPTIONS",
			"Vary":                         "Origin",
		}
		for k, v := range want {
			if got := w.Header().Values(k); len(got) != 1 || got[0] != v {
				t.Errorf("%s: %s = %q, want %q", path, k, got, v)
			}
		}
	}
}

func TestCA_06_4_CredentialsOnlyForListedOrigins(t *testing.T) {
	h, _ := corsHandler(t, "https://app.example.com", "*")
	w := do(h, "GET", "/api/x", withOrigin("https://app.example.com"))
	if w.Header().Get("Access-Control-Allow-Credentials") != "true" {
		t.Errorf("listed origin: credentials = %q", w.Header().Get("Access-Control-Allow-Credentials"))
	}
	w = do(h, "GET", "/api/x", withOrigin("https://other.example.com"))
	if w.Code != http.StatusTeapot || w.Header().Get("Access-Control-Allow-Origin") != "https://other.example.com" {
		t.Errorf("wildcard origin: %d %q", w.Code, w.Header().Get("Access-Control-Allow-Origin"))
	}
	if _, ok := w.Header()["Access-Control-Allow-Credentials"]; ok {
		t.Error("wildcard origin got Access-Control-Allow-Credentials")
	}
}

func TestCA_06_5_PreflightAnswered(t *testing.T) {
	h, got := corsHandler(t, "https://app.example.com")
	// /missing would be a 404 and the route needs a JWT: the preflight gets neither.
	for _, path := range []string{"/api/x", "/missing"} {
		got.URI = ""
		w := do(h, "OPTIONS", path, withOrigin("https://app.example.com"))
		if w.Code != http.StatusNoContent || got.URI != "" || w.Body.Len() != 0 {
			t.Errorf("%s: %d %q (upstream %q)", path, w.Code, w.Body.String(), got.URI)
		}
		if w.Header().Get("Access-Control-Max-Age") != "3600" || w.Header().Get("Access-Control-Allow-Origin") != "https://app.example.com" {
			t.Errorf("%s: headers %v", path, w.Header())
		}
	}
	// An OPTIONS without Origin is not a preflight: it is routed as usual.
	if w := do(h, "OPTIONS", "/api/x"); w.Code != http.StatusTeapot || got.URI != "/api/x" {
		t.Errorf("plain OPTIONS: %d (upstream %q)", w.Code, got.URI)
	}
}

func TestCA_06_6_UpstreamCORSHeadersDropped(t *testing.T) {
	h, _ := corsHandler(t, "https://app.example.com")
	w := do(h, "GET", "/api/x", withOrigin("https://app.example.com"))
	// The fake upstream sends Access-Control-Allow-Origin: *; only the gateway's value survives.
	if got := w.Header().Values("Access-Control-Allow-Origin"); len(got) != 1 || got[0] != "https://app.example.com" {
		t.Errorf("Access-Control-Allow-Origin = %q", got)
	}
}

func sizeHandler(t *testing.T, limit int64) (http.Handler, *[]byte) {
	t.Helper()
	var body []byte
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, err := io.ReadAll(r.Body)
		if err != nil {
			return // a truncated body never counts as received
		}
		body = b
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(up.Close)
	h, _ := newHandlerOpts(t, Options{MaxBodyBytes: limit}, catalog.Route{ID: "a", PathPattern: "/", UpstreamURL: up.URL})
	return h, &body
}

func TestCA_07_1_DeclaredLengthTooLarge(t *testing.T) {
	h, body := sizeHandler(t, 10)
	w := doBody(t, h, strings.Repeat("x", 11), 11)
	if w.Code != http.StatusRequestEntityTooLarge || w.Body.String() != "request body too large\n" || *body != nil {
		t.Errorf("%d %q (upstream got %q)", w.Code, w.Body.String(), *body)
	}
}

func TestCA_07_2_ChunkedBodyOverLimitNeverArrivesWhole(t *testing.T) {
	h, body := sizeHandler(t, 10)
	w := doBody(t, h, strings.Repeat("x", 4096), -1)
	if w.Code != http.StatusRequestEntityTooLarge || w.Body.String() != "request body too large\n" {
		t.Errorf("%d %q", w.Code, w.Body.String())
	}
	if *body != nil {
		t.Errorf("upstream read a complete body of %d bytes", len(*body))
	}
}

func TestCA_07_3_BodyAtTheLimitPasses(t *testing.T) {
	for _, cl := range []int64{10, -1} {
		h, body := sizeHandler(t, 10)
		w := doBody(t, h, strings.Repeat("x", 10), cl)
		if w.Code != http.StatusOK || string(*body) != strings.Repeat("x", 10) {
			t.Errorf("content-length %d: %d, upstream got %q", cl, w.Code, *body)
		}
	}
}

// doBody posts body; contentLength -1 sends it chunked (unknown length).
func doBody(t *testing.T, h http.Handler, body string, contentLength int64) *httptest.ResponseRecorder {
	t.Helper()
	gw := httptest.NewServer(h)
	defer gw.Close()
	var r io.Reader = strings.NewReader(body)
	if contentLength < 0 {
		r = io.MultiReader(bytes.NewReader([]byte(body))) // hides the length from NewRequest
	}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, gw.URL+"/x", r)
	if err != nil {
		t.Fatal(err)
	}
	req.ContentLength = contentLength
	w := httptest.NewRecorder()
	resp, err := gw.Client().Do(req)
	if err != nil {
		w.Code = 0
		return w
	}
	defer func() { _ = resp.Body.Close() }()
	w.Code = resp.StatusCode
	_, _ = io.Copy(w.Body, resp.Body)
	return w
}
