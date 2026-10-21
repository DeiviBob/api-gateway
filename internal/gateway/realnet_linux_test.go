//go:build linux

package gateway

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// droppingListener is a socket with backlog 0 whose accept queue is already full: Linux drops the SYNs
// that come after, so a dial to it takes until something cuts it. It skips if the kernel answers anyway.
// release frees the queue: the next SYN a dial retransmits gets in, and nothing ever answers on it.
func droppingListener(t *testing.T) (inst string, release func()) {
	t.Helper()
	fd, err := syscall.Socket(syscall.AF_INET, syscall.SOCK_STREAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = syscall.Close(fd) })
	if err := syscall.Bind(fd, &syscall.SockaddrInet4{Addr: [4]byte{127, 0, 0, 1}}); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Listen(fd, 0); err != nil {
		t.Fatal(err)
	}
	sa, err := syscall.Getsockname(fd)
	if err != nil {
		t.Fatal(err)
	}
	addr := "127.0.0.1:" + strconv.Itoa(sa.(*syscall.SockaddrInet4).Port)
	d := net.Dialer{Timeout: 300 * time.Millisecond}
	for range 4 { // fill the queue; the first dial that times out shows the SYNs are dropped
		c, err := d.DialContext(t.Context(), "tcp", addr)
		if err != nil {
			return "http://" + addr, func() {
				if nfd, _, err := syscall.Accept(fd); err == nil {
					t.Cleanup(func() { _ = syscall.Close(nfd) })
				}
			}
		}
		t.Cleanup(func() { _ = c.Close() })
	}
	t.Skip("the kernel does not drop the SYNs past the backlog")
	return "", nil
}

// B-49 (H-150): connecting is part of timeout_ms (CA-13.7), so the pool's own dial limit cannot be
// shorter than any timeout_ms: a dial that takes gets all of it, as a connection error (CA-29.4).
func TestCA_13_7_DialGetsAllOfTimeoutMS(t *testing.T) {
	t.Parallel()
	inst, _ := droppingListener(t)
	e := newRealNet(t, 5*time.Second, realRoute(0, 1500, inst))
	code, took := timed(func() int { return do(e.h, "GET", "/a").Code })
	if code != http.StatusBadGateway || took < 1400*time.Millisecond || took > 3*time.Second {
		t.Fatalf("%d after %v; want 502 at timeout_ms (1.5 s)", code, took)
	}
	if out := scrape(t, e.metrics); !strings.Contains(out, `gateway_upstream_errors_total{reason="connection",service="svc"} 1`) {
		t.Fatalf("a dial that takes is a connection error:\n%s", grep(out, "gateway_upstream_errors_total"))
	}
}

// B-49 (H-141, H-150): the pool's dial ends at the request deadline even with no context to cut it, as
// net/http dials (context.WithoutCancel).
func TestRNF_10_PoolDialIsCappedAtTheDeadline(t *testing.T) {
	t.Parallel()
	inst, _ := droppingListener(t)
	addr := strings.TrimPrefix(inst, "http://")
	start := time.Now()
	c, err := newTransport(500*time.Millisecond).DialContext(context.WithoutCancel(t.Context()), "tcp", addr)
	if err == nil {
		_ = c.Close()
	}
	if took := time.Since(start); err == nil || took < 400*time.Millisecond || took > 2*time.Second {
		t.Fatalf("dial ended after %v (err %v); want an error at the 500 ms deadline", took, err)
	}
}

// B-51 (H-154): the dial and the TLS handshake share one limit. A connection that comes late, at the
// retransmitted SYN (~1 s), and then hangs in the handshake ends at the limit, not a limit after the dial.
func TestRNF_10_LateConnectAndHangingHandshakeShareTheLimit(t *testing.T) {
	t.Parallel()
	inst, release := droppingListener(t)
	time.AfterFunc(300*time.Millisecond, release)
	tr := newTransport(2 * time.Second)
	tr.TLSClientConfig = &tls.Config{InsecureSkipVerify: true, MinVersion: tls.VersionTLS12} //nolint:gosec // nothing answers the handshake
	req, err := http.NewRequestWithContext(context.WithoutCancel(t.Context()), "GET", "https://"+strings.TrimPrefix(inst, "http://"), nil)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	resp, err := tr.RoundTrip(req)
	if err == nil {
		_ = resp.Body.Close()
	}
	if took := time.Since(start); err == nil || took < 1800*time.Millisecond || took > 2500*time.Millisecond {
		t.Fatalf("connecting ended after %v (err %v); want an error at the 2 s limit", took, err)
	}
}
