package admin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/deivi/api-gateway/internal/apikeys"
	"github.com/deivi/api-gateway/internal/catalog"
	"github.com/deivi/api-gateway/internal/platform/httpx"
	"github.com/deivi/api-gateway/internal/routing"
)

// Registrar is satisfied by *catalog.Registry.
type Registrar interface {
	Register(ctx context.Context, in catalog.RegisterInput, actor, requestID string) (catalog.RegisterResult, error)
	CreateRoute(ctx context.Context, in catalog.RouteInput, actor, requestID string) (catalog.Route, string, error)
	UpdateRoute(ctx context.Context, id string, patch map[string]json.RawMessage, actor, requestID string) (catalog.Route, string, error)
	DeleteRoute(ctx context.Context, id, actor, requestID string) (string, error)
	SetWeight(ctx context.Context, id string, weight int, actor, requestID string) (string, error)
	SetRateLimit(ctx context.Context, id string, rpm int, actor, requestID string) (string, error)
	ReplaceUpstreams(ctx context.Context, id string, urls []string, actor, requestID string) (string, error)
	DeleteService(ctx context.Context, name, actor, requestID string) (string, error)
	DeactivateService(ctx context.Context, name, actor, requestID string) (string, error)
	MarkAuditError(ctx context.Context, auditID string) error
}

// APIKeys is satisfied by *apikeys.Store.
type APIKeys interface {
	Create(ctx context.Context, in apikeys.CreateInput, actor, requestID string) (apikeys.Created, error)
	List(ctx context.Context) ([]apikeys.Key, error)
	Revoke(ctx context.Context, id, actor, requestID string) error
	Rotate(ctx context.Context, id string, graceSeconds *int, actor, requestID string) (apikeys.Created, error)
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
	APIKeys      APIKeys
	Tables       Tables
	DB           Pinger
	Metrics      http.Handler // GET /metrics, for every role but register (RN-13)
	Audit        Auditor      // rejected writes and GET /gateway/audit; nil turns both off (the logs stay)
	ShuttingDown *atomic.Bool // true once the shutdown starts: /readyz answers 503 (CA-32.3); nil = never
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
	for _, wr := range writes {
		api.HandleFunc(wr.pattern, func(w http.ResponseWriter, r *http.Request) { wr.handle(s, w, r) })
	}
	api.HandleFunc("GET /gateway/routes", s.listRoutes)
	api.HandleFunc("GET /gateway/apikeys", s.listAPIKeys)
	if d.Audit != nil {
		api.HandleFunc("GET /gateway/audit", s.listAudit)
	}
	if d.Metrics != nil {
		api.Handle("GET /metrics", d.Metrics)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", healthz)
	mux.HandleFunc("GET /readyz", s.readyz)
	guarded := requireRole(d.Tokens, s.untilLoaded(api))
	mux.Handle("/", guarded)
	// The write patterns are matched here, before the role check, so a 401 or 403 still knows its action.
	for _, wr := range writes {
		mux.Handle(wr.pattern, s.trackWrite(wr.action, guarded))
	}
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
	var wrongType *json.UnmarshalTypeError
	switch {
	case errors.As(err, &tooBig):
		httpx.Error(w, r, http.StatusRequestEntityTooLarge, "request body too large")
	case errors.As(err, &wrongType) && wrongType.Field != "": // CA-16.4, CA-18.2: name the field
		httpx.Error(w, r, http.StatusBadRequest, "invalid "+wrongType.Field)
	case err != nil:
		httpx.Error(w, r, http.StatusBadRequest, "invalid request body")
	default:
		return true
	}
	return false
}

// decodeOptional is decode for bodies that may be empty: no body leaves v as it is.
func (s *server) decodeOptional(w http.ResponseWriter, r *http.Request, v any) bool {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, s.MaxBodyBytes))
	switch {
	case errors.As(err, new(*http.MaxBytesError)):
		httpx.Error(w, r, http.StatusRequestEntityTooLarge, "request body too large")
		return false
	case err != nil:
		httpx.Error(w, r, http.StatusBadRequest, "invalid request body")
		return false
	case len(bytes.TrimSpace(body)) == 0:
		return true
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	return s.decode(w, r, v)
}

// decodeRequired is decode plus a check that the required field arrived: 400 `invalid request body` if not (CA-18.8).
func (s *server) decodeRequired(w http.ResponseWriter, r *http.Request, v any, present func() bool) bool {
	if !s.decode(w, r, v) {
		return false
	}
	if !present() {
		httpx.Error(w, r, http.StatusBadRequest, "invalid request body")
		return false
	}
	return true
}

// reloadTimeout bounds the table rebuild that follows a write, and the audit update if that fails.
const reloadTimeout = 5 * time.Second

// written answers the outcome of a catalog write and reports whether the caller may send its success
// response. Errors map to their status; once committed, the table is rebuilt before answering (CA-16.8,
// CA-25.2). If that fails the change stays saved and notified, the backup reload retries, and the audit
// row turns to error (CA-18.9, S-04).
func (s *server) written(w http.ResponseWriter, r *http.Request, op, auditID string, err error) bool {
	switch {
	case errors.Is(err, catalog.ErrInvalid):
		httpx.Error(w, r, http.StatusBadRequest, err.Error())
	case errors.Is(err, catalog.ErrNotFound):
		httpx.Error(w, r, http.StatusNotFound, err.Error())
	case errors.Is(err, catalog.ErrForbidden): // RN-28: audited as denied by the wrapper (D-15)
		httpx.Error(w, r, http.StatusForbidden, err.Error())
	case errors.Is(err, catalog.ErrConflict):
		httpx.Error(w, r, http.StatusConflict, err.Error())
	case errors.Is(err, catalog.ErrDiscovery):
		httpx.Error(w, r, http.StatusBadGateway, err.Error())
	case err != nil:
		s.internalError(w, r, op, err)
	}
	if err != nil {
		return false
	}
	// The change is committed: a client that hangs up must not leave the table stale (CA-25.2).
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), reloadTimeout)
	defer cancel()
	if err := s.Tables.Reload(ctx); err != nil {
		reqID := httpx.RequestID(r.Context())
		s.Log.Error(op+": table rebuild failed", "request_id", reqID, "error", err)
		// Its own deadline: the reload may have failed by using up ctx (B-18).
		markCtx, cancelMark := context.WithTimeout(context.WithoutCancel(r.Context()), reloadTimeout)
		defer cancelMark()
		if err := s.Registry.MarkAuditError(markCtx, auditID); err != nil {
			s.Log.Error(op+": audit result not updated", "request_id", reqID, "audit_id", auditID, "error", err)
		}
		setAudited(r) // its row is the one MarkError turned to error
		httpx.Error(w, r, http.StatusInternalServerError, "table rebuild failed")
		return false
	}
	return true
}

// internalError logs the cause and answers a generic 500 (no internals to the client).
func (s *server) internalError(w http.ResponseWriter, r *http.Request, op string, err error) {
	s.Log.Error(op+" failed", "request_id", httpx.RequestID(r.Context()), "error", err)
	httpx.Error(w, r, http.StatusInternalServerError, "internal error")
}
