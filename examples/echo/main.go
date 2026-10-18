// Command echo is the example upstream of the compose: it serves its OpenAPI spec, /health and a
// WebSocket echo on /ws, answers every other request with the request it received, and registers
// itself in the gateway.
package main

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

//go:embed openapi.json
var spec []byte

const (
	registerEvery = 2 * time.Second
	clientTimeout = 15 * time.Second // above the gateway's 10 s spec download
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	srv := &http.Server{Addr: ":" + env("PORT", "8080"), Handler: handler(), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		_ = srv.Close()
	}()
	// The gateway downloads the spec while registering, so the server must be up first.
	go register(ctx, log, env("GATEWAY_ADMIN_URL", "http://gateway:9090"), os.Getenv("REGISTER_TOKEN"), env("ECHO_URL", "http://echo:8080"))
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		log.Error("echo stopped", "error", err)
		os.Exit(1)
	}
}

func env(name, def string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return def
}

func handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /openapi.json", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(spec)
	})
	mux.HandleFunc("GET /health", func(http.ResponseWriter, *http.Request) {})
	mux.HandleFunc("GET /ws", webSocket)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"method": r.Method, "path": r.URL.Path, "query": r.URL.RawQuery, "headers": r.Header,
		})
	})
	return mux
}

// register retries until the gateway answers 201: it may still be starting (503) or not up at all.
func register(ctx context.Context, log *slog.Logger, adminURL, token, selfURL string) {
	body, _ := json.Marshal(map[string]string{"name": "echo", "upstream_url": selfURL, "public_prefix": "/echo"})
	client := &http.Client{Timeout: clientTimeout}
	for {
		err := registerOnce(ctx, client, adminURL+"/gateway/register", token, body)
		if err == nil {
			log.Info("registered in the gateway", "public_prefix", "/echo")
			return
		}
		log.Warn("register failed, retrying", "error", err, "in", registerEvery.String())
		select {
		case <-ctx.Done():
			return
		case <-time.After(registerEvery):
		}
	}
}

func registerOnce(ctx context.Context, client *http.Client, url, token string, body []byte) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusCreated {
		return fmt.Errorf("status %d", resp.StatusCode)
	}
	return nil
}
