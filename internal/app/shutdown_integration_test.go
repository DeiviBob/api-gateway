//go:build integration

package app

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/deivi/api-gateway/internal/catalog"
	"github.com/deivi/api-gateway/internal/obs"
	"github.com/deivi/api-gateway/internal/platform/db/dbtest"
)

// slowGateway starts run with a route /slow to an upstream that takes hold to answer "done".
// started receives once per request the upstream gets.
func slowGateway(t *testing.T, hold time.Duration, grace time.Duration) (public, admin string, cancel func(), done <-chan error, started <-chan struct{}) {
	t.Helper()
	ctx := context.Background()
	release := make(chan struct{})
	reached := make(chan struct{}, 4)
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		reached <- struct{}{}
		select {
		case <-time.After(hold):
		case <-release:
		}
		_, _ = io.WriteString(w, "done")
	}))
	t.Cleanup(up.Close)
	t.Cleanup(func() { close(release) }) // runs before up.Close
	pool := dbtest.Start(t)
	reg := catalog.NewRegistry(pool, 1<<20)
	off := false
	if _, err := reg.Register(ctx, catalog.RegisterInput{Name: "slow", UpstreamURL: up.URL, AutoDiscover: &off}, "admin", "r"); err != nil {
		t.Fatal(err)
	}
	in := catalog.NewRouteInput()
	in.ServiceName, in.PathPattern, in.AuthType, in.TimeoutMS, in.RetryCount = "slow", "/slow", catalog.AuthNone, 60000, 0
	if _, _, err := reg.CreateRoute(ctx, in, "admin", "r"); err != nil {
		t.Fatal(err)
	}
	cfg, public := testConfig(t, pool.Config().ConnString())
	cfg.RequestDeadline = time.Minute
	admin = freeAddr(t)
	runCtx, stop := context.WithCancel(ctx)
	errc := make(chan error, 1)
	go func() { errc <- run(runCtx, cfg, obs.NewLogger(io.Discard), options{adminAddr: admin, grace: grace}) }()
	t.Cleanup(stop)
	waitStatus(t, "http://"+admin+"/readyz", http.StatusOK)
	return public, admin, stop, errc, reached
}

// getBody is GET url: status and body, or the error.
func getBody(url string) (int, string, error) {
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, url, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, "", err
	}
	defer func() { _ = resp.Body.Close() }()
	b, err := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b), err
}

func refused(addr string) bool {
	c, err := new(net.Dialer).DialContext(context.Background(), "tcp", addr)
	if err == nil {
		_ = c.Close()
	}
	return err != nil
}

// CA-26.5, RNF-06: a 10 s request survives SIGTERM; meanwhile /readyz says 503, the public port refuses
// connections and admin keeps answering; admin closes at the end.
func TestCA_26_5_ShutdownLetsA10sRequestFinish(t *testing.T) {
	public, admin, cancel, done, started := slowGateway(t, 10*time.Second, 0)
	begin := time.Now()
	got := getAsync("http://" + public + "/slow")
	<-started
	cancel() // what cmd/gateway does on SIGTERM or SIGINT

	for deadline := time.Now().Add(2 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if code, body, err := getBody("http://" + admin + "/readyz"); err == nil && code == 503 && body == "shutting down\n" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("/readyz did not turn 503 shutting down")
		}
	}
	if code, _, err := getBody("http://" + admin + "/healthz"); err != nil || code != 200 {
		t.Errorf("admin during the drain: %d %v", code, err)
	}
	// /readyz turns 503 as the drain starts, a moment before Shutdown closes the listener.
	for deadline := time.Now().Add(2 * time.Second); !refused(public); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Error("public port accepts connections during the drain")
			break
		}
	}
	if body := <-got; body != "done" {
		t.Errorf("running request = %q", body)
	}
	if took := time.Since(begin); took < 10*time.Second {
		t.Errorf("request answered after %v, before the upstream", took)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("run = %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("run did not end after the drain")
	}
	if !refused(admin) {
		t.Error("admin still open after the shutdown")
	}
}

// CA-26.6 with a shorter grace (S-01): what still runs when it ends is cut and the process ends.
func TestCA_26_6_ShutdownCutsAtTheGrace(t *testing.T) {
	const grace = time.Second
	public, _, cancel, done, started := slowGateway(t, time.Hour, grace)
	got := getAsync("http://" + public + "/slow")
	<-started
	begin := time.Now()
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("run = %v", err)
		}
	case <-time.After(grace + 10*time.Second):
		t.Fatal("run did not end after the grace")
	}
	if took := time.Since(begin); took < grace {
		t.Errorf("run ended after %v, before the grace", took)
	}
	if body := <-got; !strings.HasPrefix(body, "error:") {
		t.Errorf("request past the grace = %q, want it cut", body)
	}
}
