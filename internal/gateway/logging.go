package gateway

import (
	"bufio"
	"context"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/deivi/api-gateway/internal/obs"
	"github.com/deivi/api-gateway/internal/platform/httpx"
)

// stateKey holds the *reqState that later stages fill for the logging stage.
type stateKey struct{}

// reqState is what the inner stages report back to logging once the request is done.
type reqState struct {
	service  string // set by RouteMatch; "" = no route
	upstream string // instance of the last attempt; "" = none was called
	userID   string // set by Auth; "" = not authenticated
}

// stateOf returns the request's *reqState, or a throwaway one outside the pipeline (stages tested alone).
func stateOf(ctx context.Context) *reqState {
	if st, ok := ctx.Value(stateKey{}).(*reqState); ok {
		return st
	}
	return &reqState{}
}

// logging sets the request id, writes exactly one `request` line per request with the fields of CA-28.1
// at the level of its status (CA-28.3), and counts it once in gateway_requests_total (RNF-12).
func logging(log *slog.Logger, metrics *obs.Metrics, hijacked *Hijacked, next http.Handler) http.Handler {
	return httpx.WithRequestID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK, hijacked: hijacked}
		st := &reqState{}
		next.ServeHTTP(sw, r.WithContext(context.WithValue(r.Context(), stateKey{}, st)))
		latency := time.Since(start)
		metrics.ObserveRequest(st.service, r.Method, sw.status, latency)
		attrs := []slog.Attr{
			slog.String("request_id", httpx.RequestID(r.Context())),
			slog.String("method", r.Method),
			slog.String("path", r.URL.Path), // never the query: it may carry an api_key (CA-28.2)
			slog.Int("status", sw.status),
			slog.Int64("latency_ms", latency.Milliseconds()),
		}
		for _, f := range [...]struct{ key, v string }{{"service", st.service}, {"upstream", st.upstream}, {"user_id", st.userID}} {
			if f.v != "" {
				attrs = append(attrs, slog.String(f.key, f.v))
			}
		}
		log.LogAttrs(r.Context(), levelOf(sw.status), "request", attrs...)
	}))
}

// levelOf maps a status to its log level: 5xx ERROR, 4xx WARN, the rest INFO (CA-28.3).
func levelOf(status int) slog.Level {
	switch {
	case status >= http.StatusInternalServerError:
		return slog.LevelError
	case status >= http.StatusBadRequest:
		return slog.LevelWarn
	default:
		return slog.LevelInfo
	}
}

// statusWriter records the status and keeps Flush and Hijack reachable, both as methods
// (for type assertions) and through Unwrap (for http.ResponseController), so streaming
// and WebSocket keep working behind it.
type statusWriter struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
	hijacked    *Hijacked // nil = not tracked
}

func (w *statusWriter) WriteHeader(code int) {
	if !w.wroteHeader && code >= http.StatusOK { // 1xx are informational, the final status comes later
		w.status, w.wroteHeader = code, true
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	w.wroteHeader = true
	return w.ResponseWriter.Write(b)
}

func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *statusWriter) Flush() {
	w.wroteHeader = true
	_ = http.NewResponseController(w.ResponseWriter).Flush()
}

func (w *statusWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	w.status = http.StatusSwitchingProtocols
	conn, rw, err := http.NewResponseController(w.ResponseWriter).Hijack()
	if err == nil && w.hijacked != nil {
		conn = w.hijacked.track(conn)
	}
	return conn, rw, err
}
