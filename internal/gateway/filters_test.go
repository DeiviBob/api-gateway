package gateway

import (
	"bufio"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/deivi/api-gateway/internal/auth"
	"github.com/deivi/api-gateway/internal/catalog"
)

func filterRoute(id, path, authType, filters string) catalog.Route {
	return catalog.Route{ID: id, PathPattern: path, AuthType: catalog.AuthType(authType), Filters: json.RawMessage(filters)}
}

func filtersHandler(t *testing.T, routes ...catalog.Route) (http.Handler, *seen) {
	t.Helper()
	url, got := upstream(t)
	reg := auth.NewRegistry()
	reg.Register("test", userHeader{})
	for i := range routes {
		routes[i].UpstreamURL = url
	}
	h, _ := newHandlerOpts(t, Options{Auth: reg}, routes...)
	return h, got
}

func spoof(user string) func(*http.Request) {
	return func(r *http.Request) {
		r.Header.Set("X-User-ID", "admin")
		r.Header.Set("X-User-Scopes", "everything")
		if user != "" {
			r.Header.Set("X-Test-User", user)
		}
	}
}

func TestCA_11_1_ClientIdentityHeadersRemoved(t *testing.T) {
	h, got := filtersHandler(t,
		filterRoute("a", "/plain", "none", `[]`),
		filterRoute("b", "/authed", "test", `[]`))
	for _, path := range []string{"/plain", "/authed"} {
		*got = seen{}
		do(h, "GET", path, spoof("ana"))
		if got.Header.Get("X-User-ID") != "" || got.Header.Get("X-User-Scopes") != "" {
			t.Errorf("%s: upstream got X-User-ID %q, X-User-Scopes %q", path, got.Header.Get("X-User-ID"), got.Header.Get("X-User-Scopes"))
		}
	}
}

func TestCA_11_1_UnderscoreIdentityVariantsRemoved(t *testing.T) {
	// B-25: WSGI, PHP and Rack read X_User_ID as HTTP_X_USER_ID, the same as X-User-ID.
	h, got := filtersHandler(t,
		filterRoute("a", "/plain", "none", `[]`),
		filterRoute("b", "/authed", "test", `[{"name":"InjectUserHeaders"}]`))
	for _, path := range []string{"/plain", "/authed"} {
		*got = seen{}
		do(h, "GET", path, func(r *http.Request) {
			r.Header["X_User_ID"] = []string{"admin"}
			r.Header["x_user_scopes"] = []string{"everything"}
			r.Header["X-User_ID"] = []string{"admin"}
			r.Header.Set("X-Test-User", "ana")
			r.Header.Set("X-User-Name", "Ana") // T-82 (H-53): only the identity headers go, not every X-User-*
		})
		if got.URI == "" {
			t.Fatalf("%s: the request did not reach the upstream", path)
		}
		if got.Header.Get("X-User-Name") != "Ana" {
			t.Errorf("%s: X-User-Name was removed", path)
		}
		for k, v := range got.Header {
			if n := strings.ReplaceAll(strings.ToLower(k), "_", "-"); (n == "x-user-id" || n == "x-user-scopes") && k != "X-User-Id" && k != "X-User-Scopes" {
				t.Errorf("%s: upstream got %s: %q", path, k, v)
			}
		}
	}
}

func TestCA_11_2_InjectUserHeaders(t *testing.T) {
	inject := `[{"name":"InjectUserHeaders"}]`
	h, got := filtersHandler(t,
		filterRoute("a", "/authed", "test", inject),
		filterRoute("b", "/public", "none", inject))
	do(h, "GET", "/authed", spoof("ana"))
	if got.Header.Get("X-User-ID") != "ana" || got.Header.Get("X-User-Scopes") != "read" {
		t.Errorf("authenticated: X-User-ID %q, X-User-Scopes %q", got.Header.Get("X-User-ID"), got.Header.Get("X-User-Scopes"))
	}
	*got = seen{}
	do(h, "GET", "/public", spoof(""))
	if _, ok := got.Header["X-User-Id"]; ok {
		t.Errorf("no user: X-User-ID %q reached the upstream", got.Header.Get("X-User-ID"))
	}
	if _, ok := got.Header["X-User-Scopes"]; ok {
		t.Error("no user: X-User-Scopes reached the upstream")
	}
}

func TestCA_11_3_AddAndRemoveInOrder(t *testing.T) {
	h, got := filtersHandler(t, filterRoute("a", "/", "none", `[
		{"name":"AddRequestHeader","args":{"name":"X-Env","value":"prod"}},
		{"name":"RemoveRequestHeader","args":{"name":"X-Debug"}},
		{"name":"AddRequestHeader","args":{"name":"X-Tenant","value":"one"}},
		{"name":"AddRequestHeader","args":{"name":"X-Tenant","value":"two"}},
		{"name":"RemoveRequestHeader","args":{"name":"X-Env"}},
		{"name":"AddRequestHeader","args":{"name":"X-Bad","value":"a\r\nInjected: 1"}},
		{"name":"AddRequestHeader","args":{"name":"Bad Name","value":"x"}}
	]`))
	w := do(h, "GET", "/x", func(r *http.Request) {
		r.Header.Set("X-Debug", "1")
		r.Header.Set("X-Tenant", "client")
	})
	if w.Code != http.StatusTeapot {
		t.Fatalf("status = %d", w.Code)
	}
	if got.Header.Get("X-Debug") != "" || got.Header.Get("X-Env") != "" {
		t.Errorf("removed headers reached the upstream: %v", got.Header)
	}
	if v := got.Header.Values("X-Tenant"); len(v) != 1 || v[0] != "two" {
		t.Errorf("X-Tenant = %q, want the last value set", v)
	}
	if got.Header.Get("X-Bad") != "" || got.Header.Get("Injected") != "" {
		t.Error("an invalid header value was forwarded")
	}
}

func TestCA_11_4_UnknownFilterIgnored(t *testing.T) {
	h, got := filtersHandler(t, filterRoute("a", "/", "none",
		`[{"name":"Rewrite","args":{"to":"/x"}},{"name":"AddRequestHeader","args":{"name":"X-After","value":"1"}},{"name":"AddRequestHeader"}]`))
	if w := do(h, "GET", "/x"); w.Code != http.StatusTeapot || got.Header.Get("X-After") != "1" {
		t.Errorf("%d, X-After %q", w.Code, got.Header.Get("X-After"))
	}
}

func TestCA_11_1_IdentityTrailersRemoved(t *testing.T) {
	// B-28: a chunked body can carry X-User-ID as a trailer, which some servers merge into the headers.
	trailers := make(chan http.Header, 1)
	up := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		trailers <- r.Trailer
	}))
	t.Cleanup(up.Close)
	h, _ := newHandlerOpts(t, Options{}, catalog.Route{ID: "a", PathPattern: "/a", UpstreamURL: up.URL})
	gw := httptest.NewServer(h)
	t.Cleanup(gw.Close)

	conn, err := (&net.Dialer{}).DialContext(t.Context(), "tcp", gw.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	_, _ = io.WriteString(conn, "POST /a HTTP/1.1\r\nHost: x\r\nTransfer-Encoding: chunked\r\nContent-Type: application/grpc\r\n"+
		"Trailer: X-User-ID, X_User_Scopes, X-Other\r\n\r\n1\r\na\r\n0\r\n"+
		"X-User-ID: admin\r\nX_User_Scopes: everything\r\nX-Other: kept\r\n\r\n")
	resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d", resp.StatusCode)
	}
	var got http.Header
	select { // T-82 (H-63): a request that never reaches the upstream fails here, not at the global timeout
	case got = <-trailers:
	case <-time.After(5 * time.Second):
		t.Fatal("the request did not reach the upstream")
	}
	for k, v := range got {
		if isIdentityHeader(k) {
			t.Errorf("upstream got trailer %s: %q", k, v)
		}
	}
	if _, ok := got["X-Other"]; !ok {
		t.Errorf("other trailers dropped: %v", got)
	}
}

func TestRN_09_IsIdentityHeader(t *testing.T) {
	for k, want := range map[string]bool{
		"X-User-ID": true, "x-user-id": true, "X_User_ID": true, "X-USER_SCOPES": true, "x_user_scopes": true,
		"X-User-IDs": false, "X-User-I": false, "X-Usar-ID": false, "X=User-ID": false, "X-User-Name": false,
		"X-User-Scope": false, "Y-User-ID": false, "": false,
	} {
		if got := isIdentityHeader(k); got != want {
			t.Errorf("isIdentityHeader(%q) = %v, want %v", k, got, want)
		}
	}
}

func TestCA_11_1_RequestTrailersDroppedOutsideGRPC(t *testing.T) {
	// T-87 (H-66): outside gRPC no request trailer reaches the upstream (X-Forwarded-For, traceparent…).
	trailers := make(chan http.Header, 1)
	up := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		trailers <- r.Trailer
	}))
	t.Cleanup(up.Close)
	h, _ := newHandlerOpts(t, Options{}, catalog.Route{ID: "a", PathPattern: "/a", UpstreamURL: up.URL})
	gw := httptest.NewServer(h)
	t.Cleanup(gw.Close)
	conn, err := (&net.Dialer{}).DialContext(t.Context(), "tcp", gw.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	_, _ = io.WriteString(conn, "POST /a HTTP/1.1\r\nHost: x\r\nTransfer-Encoding: chunked\r\n"+
		"Trailer: X-Forwarded-For, Traceparent\r\n\r\n1\r\na\r\n0\r\nX-Forwarded-For: 10.0.0.1\r\nTraceparent: x\r\n\r\n")
	resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	select {
	case got := <-trailers:
		if len(got) != 0 {
			t.Errorf("upstream got trailers %v", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the request did not reach the upstream")
	}
}
