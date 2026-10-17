package admin

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/deivi/api-gateway/internal/catalog"
	"github.com/deivi/api-gateway/internal/platform/httpx"
	"github.com/deivi/api-gateway/internal/routing"
)

// Registrar is satisfied by *catalog.Registry.
type Registrar interface {
	Register(ctx context.Context, in catalog.RegisterInput, actor, requestID string) (catalog.RegisterResult, error)
}

// Tables is satisfied by *routing.Reloader.
type Tables interface {
	Current() *routing.Table
	Reload(ctx context.Context) error
}

// Pinger is satisfied by *pgxpool.Pool.
type Pinger interface {
	Ping(ctx context.Context) error
}

// Deps are what the admin server needs.
type Deps struct {
	Tokens       Tokens
	Registry     Registrar
	Tables       Tables
	DB           Pinger
	MaxBodyBytes int64
	Log          *slog.Logger
}

type server struct{ Deps }

// NewHandler builds the 9090 handler. /healthz and /readyz need no token; everything else
// goes through the role check. Until the first table is loaded only the probes and /metrics
// answer (D-16).
func NewHandler(d Deps) http.Handler {
	s := &server{d}
	api := http.NewServeMux()
	api.HandleFunc("POST "+registerPath, s.register)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", healthz)
	mux.HandleFunc("GET /readyz", s.readyz)
	mux.Handle("/", requireRole(d.Tokens, s.untilLoaded(api)))
	return httpx.WithRequestID(mux)
}

// untilLoaded answers 503 to everything but /metrics while there is no table yet.
func (s *server) untilLoaded(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.Tables.Current() == nil && r.URL.Path != "/metrics" {
			httpx.Error(w, r, http.StatusServiceUnavailable, "routes not loaded")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// decode reads a JSON body capped at MAX_BODY_BYTES: 413 above it (CA-24.7), 400 if unreadable.
func (s *server) decode(w http.ResponseWriter, r *http.Request, v any) bool {
	err := httpx.DecodeJSON(http.MaxBytesReader(w, r.Body, s.MaxBodyBytes), v)
	var tooBig *http.MaxBytesError
	switch {
	case errors.As(err, &tooBig):
		httpx.Error(w, r, http.StatusRequestEntityTooLarge, "request body too large")
	case err != nil:
		httpx.Error(w, r, http.StatusBadRequest, "invalid request body")
	default:
		return true
	}
	return false
}

// internalError logs the cause and answers a generic 500 (no internals to the client).
func (s *server) internalError(w http.ResponseWriter, r *http.Request, op string, err error) {
	s.Log.Error(op+" failed", "request_id", httpx.RequestID(r.Context()), "error", err)
	httpx.Error(w, r, http.StatusInternalServerError, "internal error")
}
