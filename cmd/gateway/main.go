// Command gateway runs the API gateway.
package main

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/deivi/api-gateway/internal/config"
)

// healthcheckTimeout keeps the compose healthcheck well under its own interval.
const healthcheckTimeout = 3 * time.Second

func main() {
	if err := run(os.Args[1:], fmt.Sprintf("http://localhost:%d/healthz", config.AdminPort)); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// run takes the healthcheck URL so tests can point the flag at a fake server.
func run(args []string, healthURL string) error {
	fs := flag.NewFlagSet("gateway", flag.ContinueOnError)
	check := fs.Bool("healthcheck", false, "GET the local /healthz and exit non-zero unless it returns 200")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *check {
		// The scratch image has no shell or curl, so the binary checks itself.
		return healthcheck(context.Background(), healthURL)
	}
	return nil
}

func healthcheck(ctx context.Context, url string) error {
	ctx, cancel := context.WithTimeout(ctx, healthcheckTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("healthcheck: %w", err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("healthcheck: %w", err)
	}
	defer func() { _ = resp.Body.Close() }() // read-only check: nothing to recover from a close error
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("healthcheck: status %d", resp.StatusCode)
	}
	return nil
}
