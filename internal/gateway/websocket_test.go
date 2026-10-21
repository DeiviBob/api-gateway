package gateway

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/deivi/api-gateway/internal/auth"
	"github.com/deivi/api-gateway/internal/catalog"
	"github.com/deivi/api-gateway/internal/resilience"
	"github.com/deivi/api-gateway/internal/routing"
)

// wsUpstream answers the handshake with 101 and echoes every byte until the client closes.
func wsUpstream(t *testing.T, tlsOn bool) (*httptest.Server, chan http.Header) {
	t.Helper()
	got := make(chan http.Header, 1)
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got <- r.Header.Clone()
		conn, rw, err := http.NewResponseController(w).Hijack()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		_, _ = rw.WriteString("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n" +
			"Sec-WebSocket-Accept: s3pPLMBiTxaQ9kYGzzhZRbK+xOo=\r\n\r\n")
		_ = rw.Flush()
		_, _ = io.Copy(conn, rw)
	})
	var srv *httptest.Server
	if tlsOn {
		srv = httptest.NewTLSServer(h)
	} else {
		srv = httptest.NewServer(h)
	}
	t.Cleanup(srv.Close)
	return srv, got
}

// publicServer serves the pipeline on a real socket with a 1 s write timeout (CA-05.6).
func publicServer(t *testing.T, opts Options, routes ...catalog.Route) (string, *Hijacked) {
	t.Helper()
	opts.Hijacked = NewHijacked()
	h, _ := newHandlerOpts(t, opts, routes...)
	srv := httptest.NewUnstartedServer(h)
	srv.Config.WriteTimeout = time.Second
	srv.Start()
	t.Cleanup(srv.Close)
	return srv.Listener.Addr().String(), opts.Hijacked
}

// handshake opens a raw connection, sends a WebSocket upgrade for path and returns the answer's
// status and, unless it switched protocols, its body.
func handshake(t *testing.T, addr, path string) (net.Conn, *bufio.Reader, int, string) {
	t.Helper()
	conn, err := (&net.Dialer{}).DialContext(context.Background(), "tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	_, _ = io.WriteString(conn, "GET "+path+" HTTP/1.1\r\nHost: gw\r\nUpgrade: WebSocket\r\nConnection: keep-alive, Upgrade\r\n"+
		"Sec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\nSec-WebSocket-Version: 13\r\n"+
		"Sec-WebSocket-Extensions: permessage-deflate\r\nSec-WebSocket-Protocol: chat\r\n\r\n")
	br := bufio.NewReader(conn)
	resp, err := http.ReadResponse(br, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var body []byte
	if resp.StatusCode != http.StatusSwitchingProtocols {
		body, _ = io.ReadAll(resp.Body)
	}
	return conn, br, resp.StatusCode, string(body)
}

func echo(t *testing.T, conn net.Conn, br *bufio.Reader, msg string) {
	t.Helper()
	if _, err := io.WriteString(conn, msg); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, len(msg))
	if _, err := io.ReadFull(br, buf); err != nil || string(buf) != msg {
		t.Fatalf("echo %q: %v", buf, err)
	}
}

func wsRoute(url string) catalog.Route {
	return catalog.Route{
		ID: "ws", ServiceID: "s1", ServiceName: "chat", PathPattern: "/ws", UpstreamURL: url,
		CBMaxFailures: 1, CBCooldownSeconds: 60, TimeoutMS: 2000,
	}
}

func TestCA_05_1_And_05_2_And_05_6_BidirectionalPastWriteTimeout(t *testing.T) {
	up, got := wsUpstream(t, false)
	addr, hijacked := publicServer(t, Options{}, wsRoute(up.URL))
	conn, br, code, _ := handshake(t, addr, "/ws")
	if code != http.StatusSwitchingProtocols {
		t.Fatalf("handshake: %d", code)
	}
	h := <-got
	for _, k := range []string{"Sec-Websocket-Key", "Sec-Websocket-Version", "Sec-Websocket-Extensions", "Sec-Websocket-Protocol"} {
		if h.Get(k) == "" {
			t.Errorf("upstream did not get %s", k)
		}
	}
	echo(t, conn, br, "hello")
	time.Sleep(1500 * time.Millisecond) // past the server's 1 s write timeout
	echo(t, conn, br, "still open")
	if hijacked.Len() != 1 {
		t.Fatalf("%d tracked connections", hijacked.Len())
	}
	_ = conn.Close()
	for deadline := time.Now().Add(2 * time.Second); hijacked.Len() != 0 && time.Now().Before(deadline); {
		time.Sleep(10 * time.Millisecond)
	}
	if hijacked.Len() != 0 {
		t.Fatal("closed connection still tracked")
	}
}

func TestCA_05_3_BreakerAppliesToUpgrades(t *testing.T) {
	up, _ := wsUpstream(t, false)
	b := resilience.NewBreakers(time.Now)
	_, done, _ := b.Allow("s1", resilience.BreakerParams{MaxFailures: 1, Cooldown: time.Hour})
	done(resilience.Failure)
	addr, _ := publicServer(t, Options{Breakers: b}, wsRoute(up.URL))
	if _, _, code, _ := handshake(t, addr, "/ws"); code != http.StatusServiceUnavailable {
		t.Fatalf("open circuit: %d", code)
	}
}

func TestCA_05_4_FailedHandshakeIs502AndBreakerFailure(t *testing.T) {
	dead := httptest.NewServer(http.NotFoundHandler())
	dead.Close() // connection refused
	b := resilience.NewBreakers(time.Now)
	addr, _ := publicServer(t, Options{Breakers: b}, wsRoute(dead.URL))
	if _, _, code, body := handshake(t, addr, "/ws"); code != http.StatusBadGateway || !strings.HasPrefix(body, "websocket proxy failed") {
		t.Fatalf("%d %q", code, body)
	}
	if b.State("s1") != resilience.Open { // cb_max_failures = 1
		t.Fatal("the failed handshake did not count for the breaker")
	}
}

func TestCA_05_5_HTTPSUpstreamUsesTLS(t *testing.T) {
	up, got := wsUpstream(t, true)
	tr := newTransport(defaultRequestDeadline)
	tr.TLSClientConfig = &tls.Config{RootCAs: up.Client().Transport.(*http.Transport).TLSClientConfig.RootCAs, MinVersion: tls.VersionTLS12}
	addr, _ := publicServer(t, Options{Upstream: tr}, wsRoute(up.URL))
	conn, br, code, _ := handshake(t, addr, "/ws")
	if code != http.StatusSwitchingProtocols || !strings.HasPrefix(up.URL, "https://") {
		t.Fatalf("handshake over TLS: %d", code)
	}
	<-got
	echo(t, conn, br, "over wss")
}

func TestCA_28_5_LogRecords101(t *testing.T) {
	up, _ := wsUpstream(t, false)
	logs := &syncBuffer{}
	route := wsRoute(up.URL)
	route.ServiceActive, route.AuthType = true, catalog.AuthNone
	h := NewHandler(fixedTables{routing.NewTable(1, []catalog.Route{route})},
		Options{MaxBodyBytes: 1 << 20, Auth: auth.NewRegistry()}, slog.New(slog.NewJSONHandler(logs, nil)))
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	conn, _, code, _ := handshake(t, srv.Listener.Addr().String(), "/ws")
	if code != http.StatusSwitchingProtocols {
		t.Fatalf("%d", code)
	}
	_ = conn.Close()
	for deadline := time.Now().Add(2 * time.Second); !strings.Contains(logs.String(), `"status":101`) && time.Now().Before(deadline); {
		time.Sleep(10 * time.Millisecond)
	}
	if !strings.Contains(logs.String(), `"status":101`) {
		t.Fatalf("log: %s", logs.String())
	}
}

// syncBuffer is written by the server's goroutine while the test reads it.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string { s.mu.Lock(); defer s.mu.Unlock(); return s.b.String() }

func TestCA_05_3_CORSAuthAndRateLimitApplyToUpgrades(t *testing.T) {
	// T-82 (H-40): an upgrade is refused by each stage like any request, before reaching the upstream.
	upgrade := func(r *http.Request) {
		r.Header.Set("Connection", "Upgrade")
		r.Header.Set("Upgrade", "websocket")
		r.Header.Set("Sec-WebSocket-Version", "13")
		r.Header.Set("Sec-WebSocket-Key", "dGhlIHNhbXBsZSBub25jZQ==")
	}
	e := rlHandler(t, nil, catalog.Route{ID: "ws", PathPattern: "/ws", AuthType: "key", RateLimitRPM: 1})
	if w := do(e.h, "GET", "/ws", upgrade); w.Code != http.StatusUnauthorized {
		t.Errorf("anonymous upgrade: %d", w.Code)
	}
	do(e.h, "GET", "/ws", upgrade, withKey("k1"))
	if w := do(e.h, "GET", "/ws", upgrade, withKey("k1")); w.Code != http.StatusTooManyRequests {
		t.Errorf("second upgrade over a 1 rpm route: %d", w.Code)
	}
	up, got := wsUpstream(t, false)
	h, _ := newHandlerOpts(t, Options{CORSOrigins: []string{"https://app.example.com"}}, wsRoute(up.URL))
	if w := do(h, "GET", "/ws", upgrade, func(r *http.Request) { r.Header.Set("Origin", "https://evil.example.com") }); w.Code != http.StatusForbidden {
		t.Errorf("upgrade from a foreign origin: %d", w.Code)
	}
	select {
	case <-got:
		t.Error("a refused upgrade reached the upstream")
	default:
	}
}

// B-52 (H-163): the pool's own TLS dial keeps h2 off only when the attempt asks for HTTP/1.1. End to end,
// against an upstream that speaks h2: a WebSocket handshake gets its 101 over HTTP/1.1, and a plain request
// to the same upstream still goes over h2 (CA-05.5).
func TestCA_05_5_WebSocketToAnH2UpstreamStaysOnHTTP1(t *testing.T) {
	protos := make(chan int, 1)
	up := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Upgrade") == "" {
			protos <- r.ProtoMajor
			return
		}
		conn, rw, err := http.NewResponseController(w).Hijack()
		if err != nil {
			http.Error(w, "no hijack on "+r.Proto, http.StatusInternalServerError)
			return
		}
		defer func() { _ = conn.Close() }()
		_, _ = rw.WriteString("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n" +
			"Sec-WebSocket-Accept: s3pPLMBiTxaQ9kYGzzhZRbK+xOo=\r\n\r\n")
		_ = rw.Flush()
	}))
	up.EnableHTTP2 = true
	up.StartTLS()
	t.Cleanup(up.Close)
	tr := newTransport(defaultRequestDeadline)
	tr.TLSClientConfig = &tls.Config{RootCAs: up.Client().Transport.(*http.Transport).TLSClientConfig.RootCAs, MinVersion: tls.VersionTLS12}
	plain := wsRoute(up.URL)
	plain.ID, plain.PathPattern = "plain", "/plain"
	addr, _ := publicServer(t, Options{Upstream: tr}, wsRoute(up.URL), plain)
	if _, _, code, body := handshake(t, addr, "/ws"); code != http.StatusSwitchingProtocols {
		t.Fatalf("handshake to an h2 upstream: %d %q; want 101 over HTTP/1.1", code, body)
	}
	req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+addr+"/plain", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if p := <-protos; p != 2 {
		t.Fatalf("a plain request went over HTTP/%d; want h2", p)
	}
}
