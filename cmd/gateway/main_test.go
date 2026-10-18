package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// An invalid config ends the start with an error and an ERROR log line naming the variable
// (CA-26.1; CA-27.1 at the process level).
func TestCA_26_1_InvalidConfigExitsNamingVariable(t *testing.T) {
	t.Setenv("POSTGRES_DSN", "postgres://u:p@localhost:5432/db")
	t.Setenv("JWT_SECRET", strings.Repeat("s", 32))
	t.Setenv("ADMIN_TOKEN", "")

	var logs bytes.Buffer
	err := run(context.Background(), nil, downURL(t), &logs)
	if err == nil || !strings.Contains(err.Error(), "ADMIN_TOKEN") {
		t.Fatalf("run() = %v, want an error naming ADMIN_TOKEN", err)
	}
	var line struct{ Level, Error string }
	if err := json.Unmarshal(logs.Bytes(), &line); err != nil {
		t.Fatalf("log = %q, want one JSON line: %v", logs.String(), err)
	}
	if line.Level != "ERROR" || !strings.Contains(line.Error, "ADMIN_TOKEN") {
		t.Errorf("log = %+v, want level ERROR naming ADMIN_TOKEN", line)
	}
}

// A database that does not answer ends the start with an ERROR line that names it (CA-26.1).
func TestCA_26_1_DatabaseDownLogsError(t *testing.T) {
	down := httptest.NewServer(http.NotFoundHandler())
	down.Close()
	t.Setenv("POSTGRES_DSN", "postgres://u:p@"+down.Listener.Addr().String()+"/db?sslmode=disable&connect_timeout=2")
	t.Setenv("JWT_SECRET", strings.Repeat("s", 32))
	t.Setenv("ADMIN_TOKEN", strings.Repeat("a", 32))

	var logs bytes.Buffer
	if err := run(context.Background(), nil, downURL(t), &logs); err == nil {
		t.Fatal("run() = nil with the database down")
	}
	var line struct{ Level, Error string }
	if err := json.Unmarshal(logs.Bytes(), &line); err != nil {
		t.Fatalf("log = %q, want one JSON line: %v", logs.String(), err)
	}
	if line.Level != "ERROR" || !strings.HasPrefix(line.Error, "database unavailable") {
		t.Errorf("log = %+v, want level ERROR starting with database unavailable", line)
	}
}

// H-06: the flag must reach the check; a dropped branch would exit 0.
func TestRunHealthcheckFlag(t *testing.T) {
	healthy := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer healthy.Close()

	if err := run(context.Background(), []string{"-healthcheck"}, healthy.URL+"/healthz", io.Discard); err != nil {
		t.Errorf("run(-healthcheck) with a healthy server = %v, want nil", err)
	}
	if err := run(context.Background(), []string{"-healthcheck"}, downURL(t), io.Discard); err == nil {
		t.Error("run(-healthcheck) with no server = nil, want an error")
	}
}

// downURL returns a /healthz URL where nothing listens.
func downURL(t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(http.NotFoundHandler())
	srv.Close()
	return srv.URL + "/healthz"
}

func TestHealthcheck(t *testing.T) {
	tests := []struct {
		name    string
		status  int
		wantErr bool
	}{
		{"healthy", http.StatusOK, false},
		{"unhealthy", http.StatusServiceUnavailable, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/healthz" {
					http.NotFound(w, r)
					return
				}
				w.WriteHeader(tt.status)
			}))
			defer srv.Close()

			err := healthcheck(context.Background(), srv.URL+"/healthz")
			if (err != nil) != tt.wantErr {
				t.Fatalf("healthcheck() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestHealthcheckWithoutServer(t *testing.T) {
	if err := healthcheck(context.Background(), downURL(t)); err == nil {
		t.Fatal("healthcheck() error = nil, want an error when nothing listens")
	}
}
