//go:build e2e

// Package e2e runs the compose stack and checks it from outside, as a client would.
package e2e

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"testing"
	"time"
)

const (
	project  = "api-gateway-e2e"
	public   = "http://localhost:8080"
	adminAPI = "http://localhost:9090"
	// The second instance of the multi profile (CA-33.4).
	public2    = "http://localhost:8081"
	adminAPI2  = "http://localhost:9092"
	prometheus = "http://localhost:9091"
)

var adminToken = secret()

// env holds fresh secrets, so the run does not depend on a local .env.
var env = []string{
	"POSTGRES_PASSWORD=" + secret()[:32],
	"ADMIN_TOKEN=" + adminToken,
	"ADMIN_READONLY_TOKEN=" + secret(),
	"REGISTER_TOKEN=" + secret(),
	"JWT_SECRET=" + secret(),
}

// TestMain starts the stack once for every test and always takes it down, volumes included.
func TestMain(m *testing.M) {
	err := compose("up", "-d", "--build", "--wait")
	code := 1
	if err == nil {
		code = m.Run()
	} else {
		fmt.Fprintln(os.Stderr, err)
	}
	if code != 0 {
		_ = compose("logs", "--no-color")
	}
	if err := compose("down", "-v"); err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
	os.Exit(code)
}

// compose runs docker compose on the repository's compose.yaml, with both gateway instances.
func compose(args ...string) error {
	args = append([]string{"compose", "-p", project, "-f", "../../compose.yaml", "--profile", "multi"}, args...)
	cmd := exec.CommandContext(context.Background(), "docker", args...) //nolint:gosec // G204: args are fixed in this file
	cmd.Env = append(os.Environ(), env...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("docker compose %v: %w", args, err)
	}
	return nil
}

func secret() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

// The stack starts, echo registers itself from its OpenAPI spec and a request through :8080
// reaches it with the prefix stripped (CA-33.2, CA-26.1, CA-25.1).
func TestCA_33_2_RequestThroughComposeReachesEcho(t *testing.T) {
	deadline := time.Now().Add(60 * time.Second)
	for {
		status, body, err := do(http.MethodGet, public+"/echo/hello", "", nil)
		if err == nil && status == http.StatusOK {
			var got struct{ Path string }
			if err := json.Unmarshal(body, &got); err != nil || got.Path != "/hello" {
				t.Fatalf("echo saw path %q (%v), want /hello", got.Path, err)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("GET /echo/hello = %d %s, %v; want 200 within 60 s", status, body, err)
		}
		time.Sleep(time.Second)
	}
}

// The scratch image carries the CA certificates: the gateway proxies to a public HTTPS upstream (CA-33.1).
func TestCA_33_1_ProxiesToPublicHTTPSUpstream(t *testing.T) {
	for _, step := range []struct{ path, body string }{
		{"/gateway/register", `{"name":"tls-check","upstream_url":"https://example.com","public_prefix":"/tls-check","auto_discover":false}`},
		{"/gateway/routes", `{"service_name":"tls-check","path_pattern":"/tls-check/","allowed_methods":["GET"],"auth_type":"none"}`},
	} {
		status, body, err := do(http.MethodPost, adminAPI+step.path, adminToken, []byte(step.body))
		if err != nil || status != http.StatusCreated {
			t.Fatalf("POST %s = %d %s, %v; want 201", step.path, status, body, err)
		}
	}
	status, body, err := do(http.MethodGet, public+"/tls-check/", "", nil)
	if err != nil || status != http.StatusOK {
		t.Fatalf("GET /tls-check/ = %d %.200s, %v; want 200 from https://example.com", status, body, err)
	}
}

// do sends one request and returns its status and body.
func do(method, url, token string, body []byte) (int, []byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, url, bytes.NewReader(body))
	if err != nil {
		return 0, nil, err
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	out, err := io.ReadAll(resp.Body)
	return resp.StatusCode, out, err
}
