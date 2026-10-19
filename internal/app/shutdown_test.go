package app

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/deivi/api-gateway/internal/gateway"
	"github.com/deivi/api-gateway/internal/obs"
)

func TestCA_26_7_ServerTimeouts(t *testing.T) {
	pub := publicServer(http.NotFoundHandler())
	if pub.ReadTimeout != 10*time.Second || pub.WriteTimeout != 60*time.Second || pub.IdleTimeout != 120*time.Second {
		t.Errorf("public: read %v write %v idle %v", pub.ReadTimeout, pub.WriteTimeout, pub.IdleTimeout)
	}
	if adm := adminServer(http.NotFoundHandler()); adm.ReadTimeout != 5*time.Second {
		t.Errorf("admin: read %v", adm.ReadTimeout)
	}
}

func TestCA_07_5_LargeHeadersAre431(t *testing.T) {
	// net/http reads up to ~8 KiB past MaxHeaderBytes before its 431, so the sizes keep clear of the edge.
	var called atomic.Bool
	_, addr := startPublic(t, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called.Store(true) }))
	for _, c := range []struct {
		size int
		code int
	}{{60 << 10, http.StatusOK}, {80 << 10, http.StatusRequestHeaderFieldsTooLarge}} {
		req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, "http://"+addr+"/", nil)
		req.Header.Set("X-Big", strings.Repeat("a", c.size))
		called.Store(false)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != c.code || called.Load() != (c.code == http.StatusOK) {
			t.Errorf("%d bytes of headers: %d, handler called %v", c.size, resp.StatusCode, called.Load())
		}
	}
}

// startPublic serves h on a local port the way run does.
func startPublic(t *testing.T, h http.Handler) (*http.Server, string) {
	t.Helper()
	errc := make(chan error, 1)
	srv, err := serve(context.Background(), "127.0.0.1:0", publicServer(h), errc)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = srv.Close() })
	return srv, srv.Addr
}

// getAsync sends GET url and reports the body (or the error) on the returned channel.
func getAsync(url string) <-chan string {
	out := make(chan string, 1)
	go func() {
		req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, url, nil)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			out <- "error: " + err.Error()
			return
		}
		b, err := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if err != nil {
			out <- "error: " + err.Error()
			return
		}
		out <- string(b)
	}()
	return out
}

func TestCA_26_5_DrainLetsRunningRequestsFinish(t *testing.T) {
	started := make(chan struct{})
	srv, addr := startPublic(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		close(started)
		time.Sleep(500 * time.Millisecond)
		_, _ = io.WriteString(w, "done")
	}))
	got := getAsync("http://" + addr + "/")
	<-started

	var draining atomic.Bool
	drained := make(chan struct{})
	go func() {
		drain(context.Background(), srv, gateway.NewHijacked(), &draining, 5*time.Second, obs.NewLogger(io.Discard))
		close(drained)
	}()
	for !draining.Load() {
		time.Sleep(time.Millisecond)
	}
	// The listener closes right away: a new connection is refused while the old request runs.
	for deadline := time.Now().Add(2 * time.Second); ; {
		c, err := new(net.Dialer).DialContext(context.Background(), "tcp", addr)
		if err != nil {
			break
		}
		_ = c.Close()
		if time.Now().After(deadline) {
			t.Fatal("public port still accepts connections during the drain")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if body := <-got; body != "done" {
		t.Errorf("running request = %q, want its normal answer", body)
	}
	select {
	case <-drained:
	case <-time.After(2 * time.Second):
		t.Fatal("drain did not return once the request finished")
	}
}

func TestCA_26_6_DrainCutsWhatOutlivesTheGrace(t *testing.T) {
	block := make(chan struct{})
	defer close(block)
	hijacked := gateway.NewHijacked()
	started := make(chan struct{}, 2)
	mux := http.NewServeMux()
	mux.HandleFunc("/slow", func(http.ResponseWriter, *http.Request) { started <- struct{}{}; <-block })
	mux.HandleFunc("/ws", func(w http.ResponseWriter, _ *http.Request) {
		conn, _, err := http.NewResponseController(w).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		hijacked.Track(conn)
		_, _ = io.WriteString(conn, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n\r\n")
		started <- struct{}{}
	})
	srv, addr := startPublic(t, mux)
	slow := getAsync("http://" + addr + "/slow")
	ws, err := new(net.Dialer).DialContext(context.Background(), "tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ws.Close() }()
	if _, err := io.WriteString(ws, "GET /ws HTTP/1.1\r\nHost: x\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n\r\n"); err != nil {
		t.Fatal(err)
	}
	<-started
	<-started

	const grace = 300 * time.Millisecond
	begin := time.Now()
	var draining atomic.Bool
	drain(context.Background(), srv, hijacked, &draining, grace, obs.NewLogger(io.Discard))
	if took := time.Since(begin); took < grace || took > grace+time.Second {
		t.Errorf("drain took %v, want about %v", took, grace)
	}
	if body := <-slow; body[:6] != "error:" {
		t.Errorf("request past the grace = %q, want it cut", body)
	}
	_ = ws.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, err := io.ReadAll(ws); err != nil && !errors.Is(err, io.EOF) {
		t.Errorf("hijacked connection not closed: %v", err)
	}
	if hijacked.Len() != 0 {
		t.Errorf("%d hijacked connections left", hijacked.Len())
	}
}

// A hijacked connection that ends on its own does not hold the shutdown for the whole grace.
func TestDrainReturnsWhenHijackedConnectionsEnd(t *testing.T) {
	hijacked := gateway.NewHijacked()
	srv, _ := startPublic(t, http.NotFoundHandler())
	a, b := net.Pipe()
	defer func() { _ = b.Close() }()
	tracked := hijacked.Track(a)
	time.AfterFunc(100*time.Millisecond, func() { _ = tracked.Close() })
	begin := time.Now()
	var draining atomic.Bool
	drain(context.Background(), srv, hijacked, &draining, 10*time.Second, obs.NewLogger(io.Discard))
	if took := time.Since(begin); took > 2*time.Second {
		t.Errorf("drain waited %v for a connection that had ended", took)
	}
}
