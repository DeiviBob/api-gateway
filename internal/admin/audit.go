package admin

import (
	"cmp"
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/deivi/api-gateway/internal/audit"
	"github.com/deivi/api-gateway/internal/platform/httpx"
)

// Auditor is satisfied by *audit.Store.
type Auditor interface {
	Write(ctx context.Context, e audit.Entry) error
	Query(ctx context.Context, f audit.Filter) (audit.Page, error)
}

// anonymous is the actor of a write rejected without a valid token (RN-06).
const anonymous = "anonymous"

// write is one write endpoint and the audit action it records (§7.3).
type write struct {
	pattern, action string
	handle          func(*server, http.ResponseWriter, *http.Request)
}

var writes = []write{
	{"POST " + registerPath, "service.register", (*server).register},
	{"POST /gateway/routes", "route.create", (*server).createRoute},
	{"PATCH /gateway/routes/{id}", "route.update", (*server).updateRoute},
	{"DELETE /gateway/routes/{id}", "route.delete", (*server).deleteRoute},
	{"PATCH /gateway/routes/{id}/weight", "route.update_weight", (*server).setWeight},
	{"PATCH /gateway/routes/{id}/rate-limit", "route.update_rate_limit", (*server).setRateLimit},
	{"PUT /gateway/routes/{id}/upstreams", "route.replace_upstreams", (*server).replaceUpstreams},
	{"DELETE /gateway/services/{name}", "service.delete", (*server).deleteService},
	{"POST /gateway/services/{name}/deactivate", "service.deactivate", (*server).deactivateService},
	{"POST /gateway/apikeys", "apikey.create", (*server).createAPIKey},
	{"DELETE /gateway/apikeys/{id}", "apikey.revoke", (*server).revokeAPIKey},
	{"POST /gateway/apikeys/{id}/rotate", "apikey.rotate", (*server).rotateAPIKey},
}

// statusRecorder remembers the status a handler answered.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	if s.status == 0 {
		s.status = code
	}
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusRecorder) Write(b []byte) (int, error) {
	if s.status == 0 {
		s.status = http.StatusOK
	}
	return s.ResponseWriter.Write(b)
}

type targetKey struct{}

// auditedKey flags a failed write whose own transaction already left its row (S-04), so that
// trackWrite does not write a second one (B-45).
type auditedKey struct{}

func setAudited(r *http.Request) {
	if p, ok := r.Context().Value(auditedKey{}).(*bool); ok {
		*p = true
	}
}

// setTarget names the resource of a write whose path does not (register, creations), for its log line
// and its audit row if it is rejected.
func setTarget(r *http.Request, target string) {
	if p, ok := r.Context().Value(targetKey{}).(*string); ok {
		*p = target
	}
}

// trackWrite logs every write of an endpoint (CA-28.6): INFO when accepted, WARN when turned down with
// 401, 403 or 400. Every write that ends in 400 or above is audited under the endpoint's action, 4xx as
// denied and 5xx as error (CA-23.1, CA-23.2, D-15, B-45). Accepted writes audit themselves inside their
// transaction. The row is written before the handler returns, so it exists by the time the client reads
// the answer.
func (s *server) trackWrite(action string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		target := cmp.Or(r.PathValue("id"), r.PathValue("name"))
		var audited bool
		rec := &statusRecorder{ResponseWriter: w}
		ctx := context.WithValue(context.WithValue(r.Context(), targetKey{}, &target), auditedKey{}, &audited)
		next.ServeHTTP(rec, r.WithContext(ctx))

		reqID := httpx.RequestID(r.Context())
		actor := anonymous
		if ro, reason := s.Tokens.authenticate(r.Header.Get("Authorization")); reason == "" {
			actor = string(ro)
		}
		attrs := []any{"action", action, "target", target, "actor", actor, "status", rec.status, "request_id", reqID}
		switch rec.status {
		case http.StatusUnauthorized, http.StatusForbidden, http.StatusBadRequest:
			s.Log.Warn("admin write rejected", attrs...)
		default:
			if rec.status < http.StatusMultipleChoices {
				s.Log.Info("admin write", attrs...)
			}
			// other errors already logged their cause
		}
		if rec.status < http.StatusBadRequest || audited || s.Audit == nil {
			return
		}
		result := audit.ResultDenied
		if rec.status >= http.StatusInternalServerError {
			result = audit.ResultError
		}
		ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), reloadTimeout)
		defer cancel()
		err := s.Audit.Write(ctx, audit.Entry{Actor: actor, Action: action, Target: target, Result: result, RequestID: reqID})
		if err != nil {
			s.Log.Error("audit of a failed write failed", "request_id", reqID, "action", action, "error", err)
		}
	})
}

// listAudit handles GET /gateway/audit (CA-23.3, CA-23.4).
func (s *server) listAudit(w http.ResponseWriter, r *http.Request) {
	f, msg := auditFilter(r)
	if msg != "" {
		httpx.Error(w, r, http.StatusBadRequest, msg)
		return
	}
	page, err := s.Audit.Query(r.Context(), f)
	if err != nil {
		s.internalError(w, r, "audit query", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, page)
}

// auditFilter reads the query string; msg is the 400 text when something is malformed.
func auditFilter(r *http.Request) (audit.Filter, string) {
	q := r.URL.Query()
	f := audit.Filter{Actor: q.Get("actor"), Action: q.Get("action"), Target: q.Get("target"), Limit: audit.DefaultLimit}
	for _, t := range []struct {
		name string
		dst  *time.Time
	}{{"from", &f.From}, {"to", &f.To}} {
		if v := q.Get(t.name); v != "" {
			parsed, err := time.Parse(time.RFC3339Nano, v)
			if err != nil {
				return f, "invalid " + t.name
			}
			*t.dst = parsed
		}
	}
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			return f, "invalid limit"
		}
		f.Limit = min(n, audit.MaxLimit) // S-17: above the cap is trimmed, not an error
	}
	if v := q.Get("cursor"); v != "" {
		c, err := audit.ParseCursor(v)
		if err != nil {
			return f, "invalid cursor"
		}
		f.After = &c
	}
	return f, ""
}
