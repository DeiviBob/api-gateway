package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/deivi/api-gateway/internal/config"
	"github.com/deivi/api-gateway/internal/obs"
)

// freeAddr returns a local address nothing listens on (yet).
func freeAddr(t *testing.T) string {
	t.Helper()
	ln, err := new(net.ListenConfig).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	if err := ln.Close(); err != nil {
		t.Fatal(err)
	}
	return addr
}

// testConfig points the public server at a free local port.
func testConfig(t *testing.T, dsn string) (config.Config, string) {
	t.Helper()
	public := freeAddr(t)
	_, port, _ := net.SplitHostPort(public)
	var p int
	if _, err := fmt.Sscan(port, &p); err != nil {
		t.Fatal(err)
	}
	return config.Config{
		PostgresDSN:  dsn,
		AdminToken:   "admin-token-0123456789abcdef0123456789",
		Port:         p,
		MaxBodyBytes: 1 << 20,
		RedisAddr:    freeAddr(t), // nothing listens: Redis is down unless a test starts it there
	}, public
}

// hangingDB accepts connections and never answers, like a database that does not respond.
func hangingDB(t *testing.T) string {
	t.Helper()
	ln, err := new(net.ListenConfig).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			t.Cleanup(func() { _ = c.Close() })
		}
	}()
	// No connect_timeout: the start itself must give up (dbStartTimeout), not the driver.
	return fmt.Sprintf("postgres://u:p@%s/db?sslmode=disable", ln.Addr())
}

func get(t *testing.T, url string) (int, error) {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, err
	}
	_ = resp.Body.Close()
	return resp.StatusCode, nil
}

// assertStarting checks that run is still starting (so a closed port is not just a finished run)
// and that the public port does not accept connections yet (CA-25.1).
func assertStarting(t *testing.T, done <-chan error, public string) {
	t.Helper()
	select {
	case err := <-done:
		t.Fatalf("run() ended during start-up: %v", err)
	default:
	}
	if c, err := new(net.Dialer).DialContext(context.Background(), "tcp", public); err == nil {
		_ = c.Close()
		t.Error("public port open before the table loaded")
	}
}

// waitStatus polls url until it answers want or the deadline passes.
func waitStatus(t *testing.T, url string, want int) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		got, err := get(t, url)
		if err == nil && got == want {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("GET %s = %d, %v; want %d", url, got, err, want)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// While the database does not answer, the admin probes are up, /readyz says 503 and the public port
// stays closed; when the connection gives up, Run fails naming the database (CA-25.1, CA-26.1).
func TestCA_25_1_PublicPortClosedUntilTableLoads(t *testing.T) {
	cfg, public := testConfig(t, hangingDB(t))
	admin := freeAddr(t)
	done := make(chan error, 1)
	go func() { done <- run(context.Background(), cfg, obs.NewLogger(io.Discard), options{adminAddr: admin}) }()

	waitStatus(t, "http://"+admin+"/healthz", http.StatusOK)
	if got, err := get(t, "http://"+admin+"/readyz"); err != nil || got != http.StatusServiceUnavailable {
		t.Errorf("GET /readyz during start-up = %d, %v; want 503", got, err)
	}
	assertStarting(t, done, public)

	select {
	case err := <-done:
		if !errors.Is(err, errDatabase) {
			t.Fatalf("run() = %v, want errDatabase", err)
		}
	case <-time.After(dbStartTimeout + 5*time.Second):
		t.Fatal("run() did not give up on a database that does not answer")
	}
}

func TestCA_26_1_DatabaseDownEndsStart(t *testing.T) {
	cfg, _ := testConfig(t, "postgres://u:p@"+freeAddr(t)+"/db?sslmode=disable&connect_timeout=2")
	err := run(context.Background(), cfg, obs.NewLogger(io.Discard), options{adminAddr: freeAddr(t)})
	if !errors.Is(err, errDatabase) {
		t.Fatalf("run() = %v, want errDatabase", err)
	}
}

func TestAuthProvidersRegistersJWTAndAPIKey(t *testing.T) {
	for _, cfg := range []config.Config{
		{JWTSecret: []byte("0123456789abcdef0123456789abcdef")},
		{JWTJWKSURL: "https://idp.example.com/jwks", JWTIssuer: "https://idp.example.com/", JWTAudience: "api"},
	} {
		if reg := authProviders(cfg, nil, obs.NewLogger(io.Discard)); !reg.Has("jwt") || !reg.Has("apikey") {
			t.Errorf("jwt or apikey not registered with %v", cfg)
		}
	}
}

func TestCA_32_3_PoolSizedForQueriesAndListeners(t *testing.T) {
	// H-41: the two LISTEN connections (tables and health) never eat into the query connections.
	pc, err := poolConfig("postgres://u:p@db:5432/gw?sslmode=disable&pool_max_conns=3")
	if err != nil {
		t.Fatal(err)
	}
	if want := int32(config.PostgresQueryConns + config.PostgresListenConns); pc.MaxConns != want {
		t.Errorf("MaxConns = %d, want %d", pc.MaxConns, want)
	}
	// T-87 (H-66): a pool_min_conns over the limit is lowered to it instead of failing the start.
	if pc, err := poolConfig("postgres://u:p@db:5432/gw?pool_min_conns=50"); err != nil || pc.MinConns != pc.MaxConns {
		t.Errorf("MinConns = %d (MaxConns %d), %v", pc.MinConns, pc.MaxConns, err)
	}
	if _, err := poolConfig("postgres://%zz"); err == nil {
		t.Error("an unparsable DSN must fail")
	}
}
