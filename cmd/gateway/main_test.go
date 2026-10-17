package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRun(t *testing.T) {
	if err := run(nil, downURL(t)); err != nil {
		t.Fatalf("run() = %v, want nil without -healthcheck", err)
	}
}

// H-06: the flag must reach the check; a dropped branch would exit 0.
func TestRunHealthcheckFlag(t *testing.T) {
	healthy := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer healthy.Close()

	if err := run([]string{"-healthcheck"}, healthy.URL+"/healthz"); err != nil {
		t.Errorf("run(-healthcheck) with a healthy server = %v, want nil", err)
	}
	if err := run([]string{"-healthcheck"}, downURL(t)); err == nil {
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
