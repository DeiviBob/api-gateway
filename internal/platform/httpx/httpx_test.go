package httpx

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"regexp"
	"strings"
	"testing"
)

var hex16 = regexp.MustCompile(`^[0-9a-f]{16,}$`)

func echoID(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Seen", RequestID(r.Context()))
	Error(w, r, http.StatusTeapot, "short and stout")
}

func TestRequestID_ReusesIncoming(t *testing.T) {
	rec := httptest.NewRecorder()
	req := newReq(t)
	req.Header.Set("X-Request-ID", "abc-123")
	WithRequestID(http.HandlerFunc(echoID)).ServeHTTP(rec, req)

	if got := rec.Header().Get("X-Request-ID"); got != "abc-123" {
		t.Fatalf("response id = %q", got)
	}
	if got := rec.Header().Get("X-Seen"); got != "abc-123" {
		t.Fatalf("context id = %q", got)
	}
	if got := req.Header.Get("X-Request-ID"); got != "abc-123" {
		t.Fatalf("upstream id = %q", got)
	}
}

func TestRequestID_GeneratesWhenMissingOrUnsafe(t *testing.T) {
	for _, in := range []string{"", "has space", "bad\x01char", strings.Repeat("a", 129)} {
		rec := httptest.NewRecorder()
		req := newReq(t)
		if in != "" {
			req.Header["X-Request-Id"] = []string{in}
		}
		WithRequestID(http.HandlerFunc(echoID)).ServeHTTP(rec, req)

		got := rec.Header().Get("X-Request-ID")
		if !hex16.MatchString(got) {
			t.Fatalf("input %q: generated id = %q", in, got)
		}
		if req.Header.Get("X-Request-ID") != got {
			t.Fatalf("input %q: upstream id differs", in)
		}
	}
}

func TestRequestID_GeneratedAreDistinct(t *testing.T) {
	if a, b := newRequestID(), newRequestID(); a == b {
		t.Fatal("two generated ids collide")
	}
}

func TestError_PlainTextWithRequestID(t *testing.T) {
	rec := httptest.NewRecorder()
	req := newReq(t)
	req.Header.Set("X-Request-ID", "rid-1")
	WithRequestID(http.HandlerFunc(echoID)).ServeHTTP(rec, req)

	if rec.Code != http.StatusTeapot {
		t.Fatalf("status = %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/plain") {
		t.Fatalf("content-type = %q", ct)
	}
	if got := strings.TrimSpace(rec.Body.String()); got != "short and stout" {
		t.Fatalf("body = %q", got)
	}
	if rec.Header().Get("X-Request-ID") != "rid-1" {
		t.Fatalf("X-Request-ID = %q", rec.Header().Get("X-Request-ID"))
	}
}

func TestError_WithoutMiddlewareStillWorks(t *testing.T) {
	rec := httptest.NewRecorder()
	Error(rec, newReq(t), http.StatusBadRequest, "nope")
	if rec.Code != http.StatusBadRequest || rec.Header().Get("X-Request-ID") != "" {
		t.Fatalf("code=%d id=%q", rec.Code, rec.Header().Get("X-Request-ID"))
	}
}

func prefixes(s ...string) []netip.Prefix {
	var out []netip.Prefix
	for _, p := range s {
		out = append(out, netip.MustParsePrefix(p))
	}
	return out
}

func TestClientIP(t *testing.T) {
	trusted := prefixes("10.0.0.0/8", "fd00::/8")
	tests := []struct {
		name    string
		remote  string
		xff     []string
		trusted []netip.Prefix
		want    string
	}{
		{"no proxies ignores XFF", "203.0.113.9:5000", []string{"1.2.3.4"}, nil, "203.0.113.9"},
		{"untrusted peer ignores XFF", "203.0.113.9:5000", []string{"1.2.3.4"}, trusted, "203.0.113.9"},
		{"trusted peer uses XFF", "10.0.0.1:5000", []string{"1.2.3.4"}, trusted, "1.2.3.4"},
		{"spoofed left entry is skipped", "10.0.0.1:5000", []string{"9.9.9.9, 1.2.3.4"}, trusted, "1.2.3.4"},
		{"chain of trusted proxies", "10.0.0.1:5000", []string{"1.2.3.4, 10.0.0.7"}, trusted, "1.2.3.4"},
		{"several XFF headers", "10.0.0.1:5000", []string{"9.9.9.9", "1.2.3.4, 10.0.0.7"}, trusted, "1.2.3.4"},
		{"all trusted gives leftmost", "10.0.0.1:5000", []string{"10.0.0.3, 10.0.0.7"}, trusted, "10.0.0.3"},
		{"trusted peer without XFF", "10.0.0.1:5000", nil, trusted, "10.0.0.1"},
		{"garbage XFF falls back to peer", "10.0.0.1:5000", []string{"not-an-ip"}, trusted, "10.0.0.1"},
		{"ipv6 peer without port brackets", "[fd00::1]:80", []string{"2001:db8::5"}, trusted, "2001:db8::5"},
		{"ipv4-mapped peer", "[::ffff:10.0.0.1]:80", []string{"1.2.3.4"}, trusted, "1.2.3.4"},
		{"unparsable remote", "bogus", nil, trusted, "invalid IP"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newReq(t)
			r.RemoteAddr = tt.remote
			r.Header["X-Forwarded-For"] = tt.xff
			if got := ClientIP(r, tt.trusted).String(); got != tt.want {
				t.Fatalf("got %s, want %s", got, tt.want)
			}
		})
	}
}

func TestWriteJSON(t *testing.T) {
	rec := httptest.NewRecorder()
	WriteJSON(rec, http.StatusCreated, map[string]int{"a": 1})
	if rec.Code != http.StatusCreated || rec.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("code=%d ct=%q", rec.Code, rec.Header().Get("Content-Type"))
	}
	if got := strings.TrimSpace(rec.Body.String()); got != `{"a":1}` {
		t.Fatalf("body = %q", got)
	}
}

func TestDecodeJSON(t *testing.T) {
	type in struct{ A int }
	for _, tt := range []struct {
		name, body string
		ok         bool
	}{
		{"valid", `{"A":1}`, true},
		{"trailing data", `{"A":1}{"A":2}`, false},
		{"malformed", `{"A":`, false},
		{"empty", ``, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var v in
			err := DecodeJSON(strings.NewReader(tt.body), &v)
			if (err == nil) != tt.ok {
				t.Fatalf("err = %v", err)
			}
		})
	}
}

func newReq(t *testing.T) *http.Request {
	t.Helper()
	return httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
}
