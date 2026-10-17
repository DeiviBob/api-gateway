// Command gateway runs the API gateway.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/deivi/api-gateway/internal/app"
	"github.com/deivi/api-gateway/internal/config"
	"github.com/deivi/api-gateway/internal/obs"
)

// healthcheckTimeout keeps the compose healthcheck well under its own interval.
const healthcheckTimeout = 3 * time.Second

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, os.Args[1:], fmt.Sprintf("http://localhost:%d/healthz", config.AdminPort), os.Stdout)
	stop()
	if err != nil {
		os.Exit(1)
	}
}

// run takes the healthcheck URL so tests can point the flag at a fake server, and the log
// output so they can read the ERROR line that explains a failed start (CA-26.1).
func run(ctx context.Context, args []string, healthURL string, logOut io.Writer) error {
	fs := flag.NewFlagSet("gateway", flag.ContinueOnError)
	check := fs.Bool("healthcheck", false, "GET the local /healthz and exit non-zero unless it returns 200")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *check {
		// The scratch image has no shell or curl, so the binary checks itself.
		err := healthcheck(ctx, healthURL)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		return err
	}
	log := obs.NewLogger(logOut)
	cfg, err := config.Load(".env")
	if err == nil {
		err = app.Run(ctx, cfg, log)
	}
	if err != nil {
		log.Error("gateway stopped", "error", err)
	}
	return err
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
